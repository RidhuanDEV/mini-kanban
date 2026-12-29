package kanban

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"minikanban/backend/internal/db"
)

func TestPostgresRepositoryTeamAndIdempotency(t *testing.T) {
	connStr := os.Getenv("DATABASE_URL")
	if connStr == "" {
		t.Skip("DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	pool, err := db.Connect(ctx, connStr)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	// Create two temporary users in a role that exists after seed/migrate, clean up afterwards.
	var roleID string
	if err = pool.QueryRow(ctx, `SELECT id::text FROM roles ORDER BY created_at ASC LIMIT 1`).Scan(&roleID); err != nil {
		t.Fatalf("roles lookup (run migrate & seed first): %v", err)
	}
	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	ownerEmail := "pgtest-owner-" + suffix + "@example.test"
	memberEmail := "pgtest-member-" + suffix + "@example.test"

	var ownerID, memberID string
	if err = pool.QueryRow(ctx, `INSERT INTO users (email, password, role_id) VALUES ($1, 'hashed-not-used', $2::uuid) RETURNING id::text`, ownerEmail, roleID).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	if err = pool.QueryRow(ctx, `INSERT INTO users (email, password, role_id) VALUES ($1, 'hashed-not-used', $2::uuid) RETURNING id::text`, memberEmail, roleID).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	var projID string
	defer func() {
		cleanupCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if projID != "" {
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM mk_projects WHERE id = $1::uuid`, projID)
		}
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM users WHERE id IN ($1::uuid, $2::uuid)`, ownerID, memberID)
	}()

	svc := NewService(NewPostgresRepository(pool), []byte("pg-integration-test-pepper-32bytes!!"))
	proj, err := svc.CreateProject(ctx, ownerID, CreateProjectInput{
		Code:     "PG-" + strings.ToUpper(suffix[:6]),
		Name:     "Postgres Integration Probe",
		WipLimit: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	projID = proj.ID

	wb, err := svc.GetWorkbench(ctx, ownerID, proj.ID)
	if err != nil || wb.ViewerRole != MemberRoleOwner || len(wb.Members) != 1 {
		t.Fatalf("expected OWNER membership on project create, role=%q members=%d err=%v", wb.ViewerRole, len(wb.Members), err)
	}

	if _, err = svc.AddProjectMember(ctx, ownerID, proj.ID, memberEmail, MemberRoleMember); err != nil {
		t.Fatal(err)
	}
	if err = svc.RemoveProjectMember(ctx, ownerID, proj.ID, ownerID); err == nil {
		t.Fatal("last OWNER removal must fail in Postgres")
	}

	adr1, err := svc.CreateADR(ctx, memberID, proj.ID, CreateADRInput{
		Title:             "Initial Postgres Storage",
		ContextMd:         "Need persistence",
		DecisionMd:        "Use v1 schema",
		ConsequencesMd:    "Upgrade on ADR-002",
		OptionsConsidered: []ADROption{{Title: "v1", Summary: "Initial", Chosen: true}, {Title: "v2", Summary: "Later", Chosen: false}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.AcceptADR(ctx, ownerID, proj.ID, adr1.ID, "pg-accept-1-"+suffix); err != nil {
		t.Fatal(err)
	}

	task, err := svc.CreateTask(ctx, memberID, proj.ID, CreateTaskInput{
		Title:                "Persist schema v1",
		Status:               "READY",
		AcceptanceCriteriaMd: "Migration runs cleanly",
		AssigneeUserID:       memberID,
		AdrCodes:             []string{"ADR-001"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.TransitionTask(ctx, memberID, proj.ID, task.Code, TransitionTaskInput{
		Status:              "DONE",
		TouchedFiles:        []string{"backend/internal/db/schema.sql"},
		VerificationSummary: "pg migrate PASS",
	}); err != nil {
		t.Fatal(err)
	}

	adr2, err := svc.CreateADR(ctx, memberID, proj.ID, CreateADRInput{
		Title:             "Switch to v2 schema",
		SupersedesAdrID:   adr1.ID,
		ContextMd:         "Better indexing",
		DecisionMd:        "Use v2 schema",
		ConsequencesMd:    "Refactor schema.sql",
		OptionsConsidered: []ADROption{{Title: "v1", Summary: "Old", Chosen: false}, {Title: "v2", Summary: "New", Chosen: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	idemKey := "pg-accept-2-" + suffix
	firstOutcome, err := svc.AcceptADR(ctx, ownerID, proj.ID, adr2.ID, idemKey)
	if err != nil {
		t.Fatal(err)
	}
	replayOutcome, err := svc.AcceptADR(ctx, ownerID, proj.ID, adr2.ID, idemKey)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(firstOutcome.SpawnedTaskCodes, replayOutcome.SpawnedTaskCodes) || len(firstOutcome.SpawnedTaskCodes) != 1 {
		t.Fatalf("ADR accept idempotency replay mismatch: first=%+v replay=%+v", firstOutcome, replayOutcome)
	}

	// Sync commits dedup & ADR compliance alert against live mk_synced_commits table.
	sha := "abcdef0123456789" + suffix
	syncRes1, err := svc.SyncGitCommits(ctx, proj.ID, []GitCommitInput{
		{SHA: sha, Author: memberEmail, Message: "chore: touch " + task.Code, ChangedFiles: []string{"backend/internal/db/schema.sql"}},
	}, "pg-test", "")
	if err != nil {
		t.Fatal(err)
	}
	if syncRes1.SyncedCommits != 1 || len(syncRes1.ADRComplianceAlerts) == 0 {
		t.Fatalf("expected 1 synced commit + ADR alert, got %+v", syncRes1)
	}
	syncRes2, err := svc.SyncGitCommits(ctx, proj.ID, []GitCommitInput{
		{SHA: sha, Author: memberEmail, Message: "chore: replay " + task.Code, ChangedFiles: []string{"backend/internal/db/schema.sql"}},
	}, "pg-test", "")
	if err != nil {
		t.Fatal(err)
	}
	if syncRes2.SyncedCommits != 0 || syncRes2.SkippedDuplicates != 1 {
		t.Fatalf("expected duplicate commit skipped on replay, got %+v", syncRes2)
	}

	// Verify Agile Scrum, Living ERD, API Contract, Dependencies & DoD persistence in Postgres v8.
	ep, err := svc.UpsertEpic(ctx, ownerID, proj.ID, UpsertEpicInput{Title: "Core Scrum", Priority: "P0"})
	if err != nil || ep.Code != "EPIC-1" {
		t.Fatalf("Postgres UpsertEpic: %v %+v", err, ep)
	}
	sp1, err := svc.UpsertSprint(ctx, ownerID, proj.ID, UpsertSprintInput{Name: "Sprint One", Status: "ACTIVE", CapacityPoints: 13})
	if err != nil || sp1.Code != "SPRINT-1" {
		t.Fatalf("Postgres UpsertSprint 1: %v %+v", err, sp1)
	}
	if _, err = svc.UpsertSprint(ctx, ownerID, proj.ID, UpsertSprintInput{Name: "Sprint Two", Status: "ACTIVE", CapacityPoints: 8}); err == nil {
		t.Fatal("mk_sprints_one_active_idx must reject a second ACTIVE sprint in Postgres")
	}
	if _, err = svc.UpsertERDEntity(ctx, ownerID, proj.ID, UpsertERDEntityInput{
		Code: "ERD-ACCOUNTS", TableName: "accounts", RLSEnabled: true,
		Columns: []ERDColumn{{Name: "id", DataType: "uuid", PrimaryKey: true}, {Name: "email", DataType: "text", Unique: true}},
	}); err != nil {
		t.Fatalf("Postgres UpsertERDEntity: %v", err)
	}
	if _, err = svc.UpsertAPIContract(ctx, ownerID, proj.ID, UpsertAPIContractInput{
		Code: "API-ACCOUNTS-LIST", Method: "GET", Path: "/api/accounts", Summary: "List accounts",
		ErdCodes: []string{"ERD-ACCOUNTS"},
	}); err != nil {
		t.Fatalf("Postgres UpsertAPIContract: %v", err)
	}
	scrumTask, err := svc.CreateTask(ctx, memberID, proj.ID, CreateTaskInput{
		Title: "Wire accounts endpoint", Status: "READY", AcceptanceCriteriaMd: "Returns JSON list",
		EpicCode: ep.Code, SprintCode: sp1.Code, StoryPoints: 5,
		ErdCodes: []string{"ERD-ACCOUNTS"}, ApiCodes: []string{"API-ACCOUNTS-LIST"},
		DodChecklist: []ChecklistItem{{ID: "c1", Label: "Integration test green", Done: true}},
	})
	if err != nil {
		t.Fatalf("Postgres CreateTask scrum: %v", err)
	}
	if scrumTask.SprintCode != sp1.Code || scrumTask.StoryPoints != 5 || len(scrumTask.DodChecklist) != 1 {
		t.Fatalf("Postgres scrum task fields not persisted: %+v", scrumTask)
	}

	// Verify per-project settings persistence in Postgres v9.
	updatedProj, err := svc.UpdateProjectSettings(ctx, ownerID, proj.ID, UpdateProjectSettingsInput{
		FigcraftDir:               "designs/pg-probe",
		UpdateFigcraftDir:         true,
		RequireFigcraftOnUI:       true,
		UpdateRequireFigcraftOnUI: true,
		RepoURL:                   "https://github.com/example/pg-probe.git",
		UpdateRepoURL:             true,
		DefaultBranch:             "develop",
		UpdateDefaultBranch:       true,
		DefaultDodTemplate:        []string{"Tests green", "FigCraft synced"},
		UpdateDefaultDodTemplate:  true,
		LeaseTTLMinutes:           45,
		UpdateLeaseTTLMinutes:     true,
		CustomLabels:              []string{"core", "mcp"},
		UpdateCustomLabels:        true,
	})
	if err != nil {
		t.Fatalf("Postgres UpdateProjectSettings: %v", err)
	}
	if updatedProj.FigcraftDir != "designs/pg-probe" || updatedProj.LeaseTTLMinutes != 45 || len(updatedProj.DefaultDodTemplate) != 2 || len(updatedProj.CustomLabels) != 2 {
		t.Fatalf("Postgres project settings mismatch: %+v", updatedProj)
	}

	// Verify Task labels + editable text fields persistence in Postgres v10.
	lblTask, err := svc.CreateTask(ctx, memberID, proj.ID, CreateTaskInput{
		Title:                "Task with Postgres labels",
		DescriptionMd:        "Initial Postgres description",
		AcceptanceCriteriaMd: "Initial Postgres AC",
		Status:               "READY",
		Labels:               []string{"core", "mcp", "core"},
	})
	if err != nil {
		t.Fatalf("Postgres CreateTask labels: %v", err)
	}
	if len(lblTask.Labels) != 2 || lblTask.Labels[0] != "core" || lblTask.Labels[1] != "mcp" {
		t.Fatalf("Postgres CreateTask labels mismatch: %v", lblTask.Labels)
	}
	claimed, err := svc.Repo.ClaimTaskLease(ctx, proj.ID, lblTask.Code, "pg-agent", "", "", time.Now().UTC().Add(10*time.Minute))
	if err != nil {
		t.Fatalf("Postgres ClaimTaskLease labels: %v", err)
	}
	if len(claimed.Labels) != 2 {
		t.Fatalf("Postgres ClaimTaskLease lost labels: %v", claimed.Labels)
	}
	editedTask, err := svc.TransitionTask(ctx, memberID, proj.ID, lblTask.Code, TransitionTaskInput{
		Status:                     "IN_PROGRESS",
		ExpectedVersion:            claimed.Version,
		Title:                      "Task renamed in Postgres",
		UpdateTitle:                true,
		DescriptionMd:              "Edited Postgres description",
		UpdateDescriptionMd:        true,
		AcceptanceCriteriaMd:       "Edited Postgres AC",
		UpdateAcceptanceCriteriaMd: true,
		Labels:                     []string{"security", "mcp"},
		UpdateLabels:               true,
	})
	if err != nil {
		t.Fatalf("Postgres TransitionTask edit/labels: %v", err)
	}
	if editedTask.Title != "Task renamed in Postgres" || editedTask.DescriptionMd != "Edited Postgres description" || editedTask.AcceptanceCriteriaMd != "Edited Postgres AC" {
		t.Fatalf("Postgres TransitionTask text mismatch: %+v", editedTask)
	}
	if len(editedTask.Labels) != 2 || editedTask.Labels[0] != "security" || editedTask.Labels[1] != "mcp" {
		t.Fatalf("Postgres TransitionTask labels mismatch: %v", editedTask.Labels)
	}
	wbAfter, err := svc.GetWorkbench(ctx, ownerID, proj.ID)
	if err != nil {
		t.Fatalf("Postgres GetWorkbench after v10 edit: %v", err)
	}
	foundEdited := false
	for _, tk := range wbAfter.Tasks {
		if tk.Code == lblTask.Code {
			foundEdited = tk.Title == "Task renamed in Postgres" && len(tk.Labels) == 2 && tk.Labels[0] == "security"
		}
	}
	if !foundEdited {
		t.Fatalf("Postgres GetWorkbench did not round-trip v10 edited task fields")
	}

	// Verify v11 enhancements in live Postgres: position ordering, idempotency replay, comments, status events, and relation updates.
	posA, err := svc.CreateTask(ctx, memberID, proj.ID, CreateTaskInput{Title: "PG Order A", Status: "BACKLOG"})
	if err != nil {
		t.Fatal(err)
	}
	posB, err := svc.CreateTask(ctx, memberID, proj.ID, CreateTaskInput{Title: "PG Order B", Status: "BACKLOG"})
	if err != nil {
		t.Fatal(err)
	}
	movedB, err := svc.TransitionTask(ctx, memberID, proj.ID, posB.Code, TransitionTaskInput{
		Status:          "BACKLOG",
		Placement:       &TaskPlacement{Mode: "before", AnchorCode: posA.Code},
		FrCodes:         []string{"FR-PG-001"},
		UpdateFrCodes:   true,
		DependsOnCodes:  []string{task.Code},
		UpdateDependsOn: true,
		IdempotencyKey:  "pg-order-idem-" + suffix,
	})
	if err != nil {
		t.Fatalf("Postgres ordered transition failed: %v", err)
	}
	replayedB, err := svc.TransitionTask(ctx, memberID, proj.ID, posB.Code, TransitionTaskInput{
		Status:          "BACKLOG",
		Placement:       &TaskPlacement{Mode: "before", AnchorCode: posA.Code},
		FrCodes:         []string{"FR-PG-001"},
		UpdateFrCodes:   true,
		DependsOnCodes:  []string{task.Code},
		UpdateDependsOn: true,
		IdempotencyKey:  "pg-order-idem-" + suffix,
	})
	if err != nil || replayedB.Version != movedB.Version || replayedB.Position != movedB.Position {
		t.Fatalf("Postgres idempotency replay mismatch: moved=%+v replay=%+v err=%v", movedB, replayedB, err)
	}
	if _, err = svc.TransitionTask(ctx, memberID, proj.ID, posB.Code, TransitionTaskInput{
		Status:         "READY",
		IdempotencyKey: "pg-order-idem-" + suffix,
	}); err == nil {
		t.Fatal("Postgres idempotency must reject different payload with same key")
	}
	pgComment, err := svc.AddTaskComment(ctx, memberID, proj.ID, posB.Code, AddTaskCommentInput{
		AuthorLabel: memberEmail,
		BodyMd:      "Verified Postgres comment for @" + ownerEmail,
	})
	if err != nil || len(pgComment.Mentions) != 1 {
		t.Fatalf("Postgres AddTaskComment failed: err=%v c=%+v", err, pgComment)
	}
	pgComments, err := svc.ListTaskComments(ctx, ownerID, proj.ID, posB.Code)
	if err != nil || len(pgComments) != 1 {
		t.Fatalf("Postgres ListTaskComments mismatch: err=%v len=%d", err, len(pgComments))
	}
	wbV11, err := svc.GetWorkbench(ctx, ownerID, proj.ID)
	if err != nil {
		t.Fatal(err)
	}
	if wbV11.Project.OrderVersion < 2 || len(wbV11.StatusEvents) == 0 {
		t.Fatalf("Postgres v11 orderVersion/statusEvents not persisted: orderVer=%d events=%d", wbV11.Project.OrderVersion, len(wbV11.StatusEvents))
	}
	backlogOrder := []string{}
	for _, tk := range wbV11.Tasks {
		if tk.Code == posA.Code || tk.Code == posB.Code {
			backlogOrder = append(backlogOrder, tk.Code)
		}
	}
	if !slices.Equal(backlogOrder, []string{posB.Code, posA.Code}) {
		t.Fatalf("Postgres persisted order mismatch: expected [%s %s], got %v", posB.Code, posA.Code, backlogOrder)
	}

	if err = svc.RemoveProjectMember(ctx, ownerID, proj.ID, memberID); err != nil {
		t.Fatal(err)
	}
}
