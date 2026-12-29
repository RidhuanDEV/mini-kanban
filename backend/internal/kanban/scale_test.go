package kanban

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestFase3CustomColumnsMappingAndDisabledGuardQ27(t *testing.T) {
	ctx := context.Background()
	svc := NewService(NewMemoryRepository(), []byte("pepper-fase3-cols"))
	owner := uuid.NewString()

	proj, err := svc.CreateProject(ctx, owner, CreateProjectInput{Code: "MK-F3-C", Name: "Custom Columns"})
	if err != nil {
		t.Fatal(err)
	}
	tk, err := svc.CreateTask(ctx, owner, proj.ID, CreateTaskInput{
		Title:                "Blocked task inside BLOCKED column",
		AcceptanceCriteriaMd: "AC",
		Status:               "READY",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.TransitionTask(ctx, owner, proj.ID, tk.Code, TransitionTaskInput{
		Status:        "BLOCKED",
		BlockedReason: "Waiting vendor key",
	}); err != nil {
		t.Fatal(err)
	}

	cols := DefaultColumnConfig()
	for i := range cols {
		if cols[i].Status == "BLOCKED" {
			cols[i].Enabled = false
		}
		if cols[i].Status == "READY" {
			cols[i].Label = "Siap Eksekusi"
		}
	}

	// Q27 Precision 1: disabling BLOCKED while it holds a card WITHOUT mapping MUST fail!
	if _, err = svc.UpdateColumnConfig(ctx, owner, proj.ID, UpdateColumnConfigInput{
		Columns: cols,
	}); err == nil || !strings.Contains(err.Error(), "COLUMN_MAPPING_REQUIRED") {
		t.Fatalf("Q27 expected COLUMN_MAPPING_REQUIRED, got %v", err)
	}

	// Q27 Recall: supply valid mapping BLOCKED -> READY; card migrates, status events preserved!
	res, err := svc.UpdateColumnConfig(ctx, owner, proj.ID, UpdateColumnConfigInput{
		Columns:       cols,
		StatusMapping: map[string]string{"BLOCKED": "READY"},
		ActorLabel:    "owner@example.com",
	})
	if err != nil || res.MigratedTasks != 1 {
		t.Fatalf("Q27 column migration failed: %+v err=%v", res, err)
	}

	// Q27 Precision 2: attempting to move a card into disabled BLOCKED column MUST fail!
	if _, err = svc.TransitionTask(ctx, owner, proj.ID, tk.Code, TransitionTaskInput{
		Status:        "BLOCKED",
		BlockedReason: "Should be blocked by disabled column",
	}); err == nil || !strings.Contains(err.Error(), "COLUMN_DISABLED") {
		t.Fatalf("Q27 expected COLUMN_DISABLED when moving into disabled column, got %v", err)
	}

	// Verify flow history events still retain full trace (CREATED -> READY -> BLOCKED -> READY migration).
	wb, err := svc.GetWorkbench(ctx, owner, proj.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(wb.StatusEvents) < 3 {
		t.Fatalf("Q27 expected preserved status event history, got %d events", len(wb.StatusEvents))
	}
}

func TestFase3AutomationLoopBreakerAndHumanGateQ28(t *testing.T) {
	ctx := context.Background()
	svc := NewService(NewMemoryRepository(), []byte("pepper-fase3-auto"))
	owner := uuid.NewString()

	proj, err := svc.CreateProject(ctx, owner, CreateProjectInput{Code: "MK-F3-A", Name: "Automation Engine"})
	if err != nil {
		t.Fatal(err)
	}
	tk, err := svc.CreateTask(ctx, owner, proj.ID, CreateTaskInput{Title: "Loop probe task"})
	if err != nil {
		t.Fatal(err)
	}

	// Q28 Precision 1: human decision actions (ADR_ACCEPT, ARTIFACT_APPROVE, MOVE_STATUS->DONE) MUST be blocked!
	for _, bad := range []AutomationAction{
		{Type: "ADR_ACCEPT", Value: "ADR-001"},
		{Type: "ARTIFACT_APPROVE", Value: "MOCK-001"},
		{Type: AutomationActionMoveStatus, Value: "DONE"},
		{Type: AutomationActionMoveStatus, Value: "IN_REVIEW"},
	} {
		if _, err = svc.UpsertAutomationRule(ctx, owner, proj.ID, UpsertAutomationRuleInput{
			Name: "Illegal human bypass", Enabled: true, TriggerEvent: AutomationTriggerTaskMoved, Action: bad,
		}); err == nil || !strings.Contains(err.Error(), "BLOCKED_HUMAN_GATE") {
			t.Fatalf("Q28 expected BLOCKED_HUMAN_GATE for action %+v, got %v", bad, err)
		}
	}

	// Q28 Recall: two mutually triggering rules (A adds label 'ping' -> triggers B which adds 'pong' -> triggers A!).
	if _, err = svc.UpsertAutomationRule(ctx, owner, proj.ID, UpsertAutomationRuleInput{
		Name:         "Rule A: pong triggers ping",
		Enabled:      true,
		TriggerEvent: AutomationTriggerLabelAdded,
		Condition:    AutomationCondition{Label: "pong"},
		Action:       AutomationAction{Type: AutomationActionAddLabel, Value: "ping"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.UpsertAutomationRule(ctx, owner, proj.ID, UpsertAutomationRuleInput{
		Name:         "Rule B: ping triggers pong",
		Enabled:      true,
		TriggerEvent: AutomationTriggerLabelAdded,
		Condition:    AutomationCondition{Label: "ping"},
		Action:       AutomationAction{Type: AutomationActionAddLabel, Value: "pong"},
	}); err != nil {
		t.Fatal(err)
	}

	sim, err := svc.SimulateAutomation(ctx, owner, proj.ID, SimulateAutomationInput{
		TriggerEvent: AutomationTriggerLabelAdded,
		TaskCode:     tk.Code,
		AddedLabel:   "pong",
		RecordLog:    true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !sim.LoopStopped {
		t.Fatalf("Q28 expected LoopStopped=true for mutual-trigger rules, got %+v", sim)
	}
	if sim.ExecutedActions != 2 {
		t.Fatalf("Q28 expected exactly 2 executed steps before cycle halt, got %d steps=%+v", sim.ExecutedActions, sim.Steps)
	}
	ov, err := svc.ListAutomations(ctx, owner, proj.ID)
	if err != nil || len(ov.Runs) == 0 {
		t.Fatalf("expected recorded simulation runs, got %+v err=%v", ov, err)
	}
}

func TestFase3PortfolioIsolationQ29AndPagedBoardQ30(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	svc := NewService(repo, []byte("pepper-fase3-port"))
	userA := uuid.NewString()
	userB := uuid.NewString()
	repo.RegisterUser(userA, "alice@example.com")
	repo.RegisterUser(userB, "bob@example.com")

	projA, _ := svc.CreateProject(ctx, userA, CreateProjectInput{Code: "PRJ-A", Name: "Alpha Project"})
	projB, _ := svc.CreateProject(ctx, userB, CreateProjectInput{Code: "PRJ-B", Name: "Secret Beta Project"})

	// Both projects have TASK-1 (exact Q29 scenario!).
	if _, err := svc.CreateTask(ctx, userA, projA.ID, CreateTaskInput{Title: "Alpha TASK-1 public"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateTask(ctx, userB, projB.ID, CreateTaskInput{Title: "Beta TASK-1 confidential"}); err != nil {
		t.Fatal(err)
	}

	// Q29: User A searches "TASK-1" in portfolio -> MUST see ONLY Alpha, ZERO count/task/link from Secret Beta!
	portA, err := svc.GetPortfolio(ctx, userA, "TASK-1", "")
	if err != nil {
		t.Fatal(err)
	}
	if portA.TotalProjects != 1 || portA.TotalTasks != 1 || len(portA.MatchingTasks) != 1 {
		t.Fatalf("Q29 isolation leak detected for userA: %+v", portA)
	}
	if portA.MatchingTasks[0].ProjectCode != "PRJ-A" || strings.Contains(portA.MatchingTasks[0].Title, "confidential") {
		t.Fatalf("Q29 leaked unauthorized project task: %+v", portA.MatchingTasks[0])
	}

	// Q30: Large-board progressive column paging distinguishes page end from column end!
	for i := 0; i < 12; i++ {
		if _, err = svc.CreateTask(ctx, userA, projA.ID, CreateTaskInput{Title: fmt.Sprintf("Backlog card %d", i+2)}); err != nil {
			t.Fatal(err)
		}
	}
	page1, err := svc.ListTasksPaged(ctx, userA, projA.ID, ListTasksPagedInput{Status: "BACKLOG", Limit: 5, Offset: 0})
	if err != nil {
		t.Fatal(err)
	}
	if len(page1.Tasks) != 5 || page1.TotalPerStatus["BACKLOG"] != 13 || !page1.HasMore || !page1.HasMorePerStatus["BACKLOG"] {
		t.Fatalf("Q30 page1 unexpected: len=%d total=%v hasMore=%v", len(page1.Tasks), page1.TotalPerStatus, page1.HasMore)
	}
	page3, err := svc.ListTasksPaged(ctx, userA, projA.ID, ListTasksPagedInput{Status: "BACKLOG", Limit: 5, Offset: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(page3.Tasks) != 3 || page3.HasMore || page3.HasMorePerStatus["BACKLOG"] {
		t.Fatalf("Q30 final page unexpected: len=%d hasMore=%v", len(page3.Tasks), page3.HasMore)
	}
}

func TestFase3PostgresIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dsn == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	var ownerID string
	if err = pool.QueryRow(ctx, `SELECT id::text FROM users ORDER BY created_at ASC LIMIT 1`).Scan(&ownerID); err != nil {
		t.Skipf("no seeded user in DB: %v", err)
	}

	svc := NewService(NewPostgresRepository(pool), []byte("pg-fase3-pepper"))
	code := "PGF3-" + strings.ToUpper(uuid.NewString()[:6])
	proj, err := svc.CreateProject(ctx, ownerID, CreateProjectInput{Code: code, Name: "PG Fase 3 Scale"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, `DELETE FROM mk_projects WHERE id = $1::uuid`, proj.ID)
	}()

	// Column config update + migration on live Postgres.
	tk, err := svc.CreateTask(ctx, ownerID, proj.ID, CreateTaskInput{Title: "PG Blocked", AcceptanceCriteriaMd: "AC", Status: "READY"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.TransitionTask(ctx, ownerID, proj.ID, tk.Code, TransitionTaskInput{Status: "BLOCKED", BlockedReason: "Test"}); err != nil {
		t.Fatal(err)
	}
	cols := DefaultColumnConfig()
	for i := range cols {
		if cols[i].Status == "BLOCKED" {
			cols[i].Enabled = false
		}
	}
	colRes, err := svc.UpdateColumnConfig(ctx, ownerID, proj.ID, UpdateColumnConfigInput{
		Columns:       cols,
		StatusMapping: map[string]string{"BLOCKED": "READY"},
		ActorLabel:    "owner",
	})
	if err != nil || colRes.MigratedTasks != 1 {
		t.Fatalf("PG column migration failed: %+v err=%v", colRes, err)
	}

	// Automation rule + simulation + run log on live Postgres.
	rule, err := svc.UpsertAutomationRule(ctx, ownerID, proj.ID, UpsertAutomationRuleInput{
		Name: "PG Tag Rule", Enabled: true, TriggerEvent: AutomationTriggerTaskCreated,
		Action: AutomationAction{Type: AutomationActionAddLabel, Value: "triaged"},
	})
	if err != nil {
		t.Fatal(err)
	}
	sim, err := svc.SimulateAutomation(ctx, ownerID, proj.ID, SimulateAutomationInput{
		TriggerEvent: AutomationTriggerTaskCreated, TaskCode: tk.Code, RecordLog: true,
	})
	if err != nil || sim.ExecutedActions != 1 {
		t.Fatalf("PG simulation failed: %+v err=%v", sim, err)
	}
	if err = svc.DeleteAutomationRule(ctx, ownerID, proj.ID, rule.ID); err != nil {
		t.Fatal(err)
	}
}
