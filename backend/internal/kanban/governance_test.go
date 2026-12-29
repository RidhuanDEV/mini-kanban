package kanban

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestFase2DesignLifecycleAndAtomicMigrationQ18(t *testing.T) {
	ctx := context.Background()
	svc := NewService(NewMemoryRepository(), []byte("pepper-fase2-test"))
	owner := uuid.NewString()

	proj, err := svc.CreateProject(ctx, owner, CreateProjectInput{
		Code: "MK-F2-M9",
		Name: "Design Lifecycle & Migration",
	})
	if err != nil {
		t.Fatal(err)
	}
	m1, err := svc.UpsertMockup(ctx, owner, proj.ID, UpsertMockupInput{
		Code: "MOCK-001", Title: "Board Main", FigcraftPath: "./designs/v1.figcraft", FigcraftNodeID: "101",
	})
	if err != nil {
		t.Fatal(err)
	}
	m2, err := svc.UpsertMockup(ctx, owner, proj.ID, UpsertMockupInput{
		Code: "MOCK-002", Title: "Modal Move", FigcraftPath: "./designs/v1.figcraft", FigcraftNodeID: "102",
	})
	if err != nil {
		t.Fatal(err)
	}
	mLegacy, err := svc.UpsertMockup(ctx, owner, proj.ID, UpsertMockupInput{
		Code: "MOCK-003", Title: "Old Legacy", FigcraftPath: "./designs/v1.figcraft", FigcraftNodeID: "103",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Archive MOCK-003 -> must be excluded from active capsules and migrations.
	archived, err := svc.SetMockupLifecycle(ctx, owner, proj.ID, mLegacy.Code, MockupLifecycleArchived)
	if err != nil || archived.LifecycleStatus != MockupLifecycleArchived {
		t.Fatalf("archive failed: %+v err=%v", archived, err)
	}

	task, err := svc.CreateTask(ctx, owner, proj.ID, CreateTaskInput{
		Title:                "Implement board & modal",
		AcceptanceCriteriaMd: "Given AC\nWhen run\nThen pass",
		Status:               "READY",
		MockupCodes:          []string{m1.Code, m2.Code, mLegacy.Code},
	})
	if err != nil {
		t.Fatal(err)
	}
	capRes, err := svc.GetTaskCapsule(ctx, owner, proj.ID, task.Code)
	if err != nil {
		t.Fatal(err)
	}
	if len(capRes.Mockups) != 2 {
		t.Fatalf("expected 2 ACTIVE mockups in capsule (ARCHIVED excluded), got %d", len(capRes.Mockups))
	}

	// Simulate concurrent edit on task (version 1 -> 2) before migration runs.
	newTitle := "Implement board & modal v2"
	updatedTask, err := svc.TransitionTask(ctx, owner, proj.ID, task.Code, TransitionTaskInput{
		Status:      "READY",
		Title:       newTitle,
		UpdateTitle: true,
	})
	if err != nil || updatedTask.Version != 2 {
		t.Fatalf("bump task version failed: %+v err=%v", updatedTask, err)
	}

	// Q18 Precision: 1 missing node mapping (MOCK-002) AND 1 stale task version (expected 1, server 2).
	// Dry-run AND real apply MUST report BOTH conflicts and perform ZERO partial updates!
	migRes, err := svc.MigrateDesignLinks(ctx, owner, proj.ID, MigrateDesignLinksInput{
		DryRun:          false,
		OldFigcraftPath: "./designs/v1.figcraft",
		NewFigcraftPath: "./designs/v2.figcraft",
		NodeMappings: map[string]string{
			"MOCK-001": "901",
			// MOCK-002 intentionally omitted!
		},
		ExpectedTaskVersions: map[string]int{
			task.Code: 1, // stale!
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if migRes.Applied || len(migRes.Conflicts) != 2 {
		t.Fatalf("Q18 failed: expected Applied=false with 2 conflicts, got applied=%v conflicts=%+v", migRes.Applied, migRes.Conflicts)
	}
	wb, err := svc.GetWorkbench(ctx, owner, proj.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, mk := range wb.Mockups {
		if mk.FigcraftPath != "./designs/v1.figcraft" {
			t.Fatalf("Q18 atomic rollback violated: %s changed path to %s", mk.Code, mk.FigcraftPath)
		}
	}

	// Q18 Recall: supply complete node mappings + fresh task version -> atomic apply succeeds.
	okRes, err := svc.MigrateDesignLinks(ctx, owner, proj.ID, MigrateDesignLinksInput{
		DryRun:          false,
		OldFigcraftPath: "./designs/v1.figcraft",
		NewFigcraftPath: "./designs/v2.figcraft",
		NodeMappings: map[string]string{
			"MOCK-001": "901",
			"MOCK-002": "902",
		},
		ExpectedMockupVersions: map[string]int{
			"MOCK-001": m1.Version,
			"MOCK-002": m2.Version,
		},
		ExpectedTaskVersions: map[string]int{
			task.Code: updatedTask.Version,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !okRes.Applied || len(okRes.UpdatedMockups) != 2 || len(okRes.Conflicts) != 0 {
		t.Fatalf("expected clean atomic migration of 2 ACTIVE mockups, got %+v", okRes)
	}
	for _, mk := range okRes.UpdatedMockups {
		if mk.FigcraftPath != "./designs/v2.figcraft" || !strings.HasPrefix(mk.FigcraftURI, "figcraft://node/90") {
			t.Fatalf("unexpected migrated mockup: %+v", mk)
		}
	}
}

func TestFase2PolicyProfilesAndBatchPlanningQ19Q20(t *testing.T) {
	ctx := context.Background()
	svc := NewService(NewMemoryRepository(), []byte("pepper-fase2-policy"))
	owner := uuid.NewString()

	proj, err := svc.CreateProject(ctx, owner, CreateProjectInput{
		Code:          "MK-F2-M10",
		Name:          "Solo Strict Batch Policy",
		PolicyProfile: PolicyProfileSoloStrict,
	})
	if err != nil {
		t.Fatal(err)
	}

	makeTask := func(title string, sp int) Task {
		t.Helper()
		tk, cErr := svc.CreateTask(ctx, owner, proj.ID, CreateTaskInput{
			Title: title, StoryPoints: sp, Status: "BACKLOG",
		})
		if cErr != nil {
			t.Fatal(cErr)
		}
		return tk
	}

	// Four light tasks totaling EXACTLY 21 SP (5 + 5 + 5 + 6 = 21).
	t1 := makeTask("Light A", 5)
	t2 := makeTask("Light B", 5)
	t3 := makeTask("Light C", 5)
	t4 := makeTask("Light D", 6)
	tExtra1 := makeTask("Light E (1 SP)", 1)
	tSmall5 := makeTask("Light F (3 SP)", 3)
	tHeavy := makeTask("Heavy Core Engine", 8)
	tUnest := makeTask("Unestimated Spec", 0)

	// Q19a: Exact 21 SP (4 light tasks) MUST BE ACCEPTED.
	exact, err := svc.ValidateBatchPlan(ctx, owner, proj.ID, []string{t1.Code, t2.Code, t3.Code, t4.Code})
	if err != nil || !exact.Allowed || exact.TotalSp != 21 {
		t.Fatalf("Q19 exact 21 SP should pass, got %+v err=%v", exact, err)
	}

	// Q19b: 22 SP violates BATCH_SP_EXCEEDED, while 5 light cards totaling 19 SP violates BATCH_LIGHT_COUNT_EXCEEDED (distinct codes!).
	overSp, err := svc.ValidateBatchPlan(ctx, owner, proj.ID, []string{t1.Code, t2.Code, t3.Code, t4.Code, tExtra1.Code})
	if err != nil || overSp.Allowed {
		t.Fatalf("Q19 22 SP should fail, got %+v err=%v", overSp, err)
	}
	hasSpErr := false
	hasLightErr := false
	for _, v := range overSp.Violations {
		if v.Code == "BATCH_SP_EXCEEDED" {
			hasSpErr = true
		}
		if v.Code == "BATCH_LIGHT_COUNT_EXCEEDED" {
			hasLightErr = true
		}
	}
	if !hasSpErr || !hasLightErr {
		t.Fatalf("Q19 expected distinct BATCH_SP_EXCEEDED and BATCH_LIGHT_COUNT_EXCEEDED, got %+v", overSp.Violations)
	}

	// Five light tasks totaling 19 SP (<= 21) -> ONLY BATCH_LIGHT_COUNT_EXCEEDED, NOT SP error!
	fiveLight, err := svc.ValidateBatchPlan(ctx, owner, proj.ID, []string{t1.Code, t2.Code, t3.Code, tExtra1.Code, tSmall5.Code})
	if err != nil || fiveLight.Allowed || len(fiveLight.Violations) != 1 || fiveLight.Violations[0].Code != "BATCH_LIGHT_COUNT_EXCEEDED" {
		t.Fatalf("Q19 5 light cards (19 SP) should fail only with BATCH_LIGHT_COUNT_EXCEEDED, got %+v err=%v", fiveLight, err)
	}

	// Q20a: Heavy task alone is allowed; heavy + light mix is rejected with BATCH_HEAVY_MIX_FORBIDDEN.
	heavyAlone, err := svc.ValidateBatchPlan(ctx, owner, proj.ID, []string{tHeavy.Code})
	if err != nil || !heavyAlone.Allowed {
		t.Fatalf("Q20 single heavy task should pass, got %+v err=%v", heavyAlone, err)
	}
	heavyMix, err := svc.ValidateBatchPlan(ctx, owner, proj.ID, []string{tHeavy.Code, tExtra1.Code})
	if err != nil || heavyMix.Allowed || heavyMix.Violations[0].Code != "BATCH_HEAVY_MIX_FORBIDDEN" {
		t.Fatalf("Q20 heavy + light mix should fail with BATCH_HEAVY_MIX_FORBIDDEN, got %+v err=%v", heavyMix, err)
	}

	// Q20b: Empty 0 SP is flagged as ESTIMATE_REQUIRED (never guessed light).
	unestRes, err := svc.ValidateBatchPlan(ctx, owner, proj.ID, []string{tUnest.Code})
	if err != nil || unestRes.Allowed || len(unestRes.UnestimatedCodes) != 1 || unestRes.Violations[0].Code != "ESTIMATE_REQUIRED" {
		t.Fatalf("Q20 0 SP should fail with ESTIMATE_REQUIRED, got %+v err=%v", unestRes, err)
	}

	// Q20c: GENERAL profile accepts unestimated and heavy mix cleanly.
	genProj, err := svc.CreateProject(ctx, owner, CreateProjectInput{
		Code:          "MK-F2-GEN",
		Name:          "General Team",
		PolicyProfile: PolicyProfileGeneral,
	})
	if err != nil {
		t.Fatal(err)
	}
	gt1, _ := svc.CreateTask(ctx, owner, genProj.ID, CreateTaskInput{Title: "General heavy", StoryPoints: 13})
	gt2, _ := svc.CreateTask(ctx, owner, genProj.ID, CreateTaskInput{Title: "General unestimated", StoryPoints: 0})
	genRes, err := svc.ValidateBatchPlan(ctx, owner, genProj.ID, []string{gt1.Code, gt2.Code})
	if err != nil || !genRes.Allowed {
		t.Fatalf("Q20 GENERAL profile should allow mix & unestimated, got %+v err=%v", genRes, err)
	}
}

func TestFase2ArtifactApprovalStaleAndCycleQ21Q22(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	svc := NewService(repo, []byte("pepper-fase2-approvals"))
	owner := uuid.NewString()
	member := uuid.NewString()
	repo.RegisterUser(member, "dev@example.com")

	proj, err := svc.CreateProject(ctx, owner, CreateProjectInput{
		Code:          "MK-F2-M11",
		Name:          "Staged Approval Gates",
		PolicyProfile: PolicyProfileStagedApproval,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.AddProjectMember(ctx, owner, proj.ID, "dev@example.com", MemberRoleMember); err != nil {
		t.Fatal(err)
	}
	mk, err := svc.UpsertMockup(ctx, owner, proj.ID, UpsertMockupInput{
		Code: "MOCK-010", Title: "Checkout Flow", FigcraftPath: "./designs/app.figcraft", FigcraftNodeID: "10",
	})
	if err != nil {
		t.Fatal(err)
	}

	// MEMBER cannot approve artifact revision (human OWNER/ADMIN only).
	if _, err = svc.ApproveArtifact(ctx, member, proj.ID, ApproveArtifactInput{
		ArtifactKind: ApprovalKindMockup, ArtifactCode: mk.Code, ApproverLabel: "dev@example.com",
	}); err == nil {
		t.Fatal("expected MEMBER approval to be rejected")
	}

	// OWNER approves PRD v1 & MOCK-010 v1.
	apMock, err := svc.ApproveArtifact(ctx, owner, proj.ID, ApproveArtifactInput{
		ArtifactKind: ApprovalKindMockup, ArtifactCode: mk.Code, ExpectedVersion: mk.Version, ApproverLabel: "owner@example.com", Note: "LGTM v1",
	})
	if err != nil || apMock.Status != ApprovalStatusApproved || apMock.ApprovedVersion != 1 {
		t.Fatalf("approve mockup failed: %+v err=%v", apMock, err)
	}

	// Q21: Updating mockup to v2 invalidates prior approval -> STALE!
	mk2, err := svc.UpsertMockup(ctx, owner, proj.ID, UpsertMockupInput{
		Code: "MOCK-010", Title: "Checkout Flow v2", FigcraftPath: "./designs/app.figcraft", FigcraftNodeID: "11",
	})
	if err != nil || mk2.Version != 2 {
		t.Fatalf("update mockup failed: %+v err=%v", mk2, err)
	}
	wb, err := svc.GetWorkbench(ctx, owner, proj.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(wb.Approvals) != 1 || wb.Approvals[0].Status != ApprovalStatusStale || wb.Approvals[0].CurrentVersion != 2 {
		t.Fatalf("Q21 failed: expected STALE approval at currentVersion=2, got %+v", wb.Approvals)
	}

	// Under STAGED_APPROVAL, moving linked task to IN_PROGRESS is blocked until re-approved.
	tk, err := svc.CreateTask(ctx, owner, proj.ID, CreateTaskInput{
		Title: "Build checkout", AcceptanceCriteriaMd: "AC", Status: "READY", MockupCodes: []string{"MOCK-010"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.TransitionTask(ctx, owner, proj.ID, tk.Code, TransitionTaskInput{Status: "IN_PROGRESS"}); err == nil || !strings.Contains(err.Error(), "STALE_APPROVAL") {
		t.Fatalf("expected STALE_APPROVAL guard, got %v", err)
	}
	if _, err = svc.ApproveArtifact(ctx, owner, proj.ID, ApproveArtifactInput{
		ArtifactKind: ApprovalKindMockup, ArtifactCode: "MOCK-010", ExpectedVersion: 2, ApproverLabel: "owner@example.com",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.TransitionTask(ctx, owner, proj.ID, tk.Code, TransitionTaskInput{Status: "IN_PROGRESS"}); err != nil {
		t.Fatalf("expected IN_PROGRESS to succeed after human re-approval, got %v", err)
	}

	// Q22: A depends on B, B depends on C, then C -> A rejected with cycle chain!
	tA, _ := svc.CreateTask(ctx, owner, proj.ID, CreateTaskInput{Title: "Node A"})
	tB, _ := svc.CreateTask(ctx, owner, proj.ID, CreateTaskInput{Title: "Node B"})
	tC, _ := svc.CreateTask(ctx, owner, proj.ID, CreateTaskInput{Title: "Node C"})
	if _, err = svc.TransitionTask(ctx, owner, proj.ID, tA.Code, TransitionTaskInput{Status: "BACKLOG", DependsOnCodes: []string{tB.Code}, UpdateDependsOn: true}); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.TransitionTask(ctx, owner, proj.ID, tB.Code, TransitionTaskInput{Status: "BACKLOG", DependsOnCodes: []string{tC.Code}, UpdateDependsOn: true}); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.TransitionTask(ctx, owner, proj.ID, tC.Code, TransitionTaskInput{Status: "BACKLOG", DependsOnCodes: []string{tA.Code}, UpdateDependsOn: true}); err == nil || !strings.Contains(err.Error(), "DAG_CYCLE_DETECTED") {
		t.Fatalf("Q22 expected DAG_CYCLE_DETECTED, got %v", err)
	}
}

func TestFase2BulkEditAtomicPartialAndSafeConfigExportQ25(t *testing.T) {
	ctx := context.Background()
	svc := NewService(NewMemoryRepository(), []byte("pepper-fase2-bulk"))
	owner := uuid.NewString()

	proj, err := svc.CreateProject(ctx, owner, CreateProjectInput{
		Code:        "MK-F2-M15",
		Name:        "Bulk & Safe Export",
		FigcraftDir: `C:\Users\Ridhuan\PrivateDesigns\secret.figcraft`,
		RepoURL:     "https://user:secret@github.com/org/private",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.CreateAPIKey(ctx, owner, proj.ID, "secret-key", []string{ScopeReadSpecs}, 30); err != nil {
		t.Fatal(err)
	}

	t1, _ := svc.CreateTask(ctx, owner, proj.ID, CreateTaskInput{Title: "Card 1", Priority: "P2"})
	t2, _ := svc.CreateTask(ctx, owner, proj.ID, CreateTaskInput{Title: "Card 2", Priority: "P2"})

	p0 := "P0"
	// Q25 Atomic: 1 valid + 1 stale expectedVersion -> ZERO writes, RolledBack=true.
	atomicRes, err := svc.BulkEditTasks(ctx, owner, proj.ID, BulkEditTasksInput{
		DryRun: false,
		Mode:   BulkModeAtomic,
		Items: []BulkTaskEditItem{
			{TaskCode: t1.Code, ExpectedVersion: t1.Version, Priority: &p0, AddLabels: []string{"release"}},
			{TaskCode: t2.Code, ExpectedVersion: 99, Priority: &p0}, // conflict!
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !atomicRes.RolledBack || atomicRes.AppliedCount != 0 || atomicRes.ConflictCount != 1 {
		t.Fatalf("Q25 ATOMIC rollback failed: %+v", atomicRes)
	}
	wb, _ := svc.GetWorkbench(ctx, owner, proj.ID)
	for _, tk := range wb.Tasks {
		if tk.Priority != "P2" || tk.Version != 1 {
			t.Fatalf("Q25 ATOMIC leaked partial write on %s: %+v", tk.Code, tk)
		}
	}

	// PARTIAL mode applies valid card 1 while reporting card 2 conflict.
	partialRes, err := svc.BulkEditTasks(ctx, owner, proj.ID, BulkEditTasksInput{
		DryRun: false,
		Mode:   BulkModePartial,
		Items: []BulkTaskEditItem{
			{TaskCode: t1.Code, ExpectedVersion: t1.Version, Priority: &p0, AddLabels: []string{"release"}},
			{TaskCode: t2.Code, ExpectedVersion: 99, Priority: &p0},
		},
	})
	if err != nil || partialRes.AppliedCount != 1 || partialRes.ConflictCount != 1 || partialRes.RolledBack {
		t.Fatalf("PARTIAL bulk edit failed: %+v err=%v", partialRes, err)
	}

	// MK-15 Safe config export must NEVER contain secrets, API keys, or local paths!
	snap, err := svc.ExportProjectConfig(ctx, owner, proj.ID)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(snap)
	text := string(raw)
	for _, forbidden := range []string{"mk_live_", "secret-key", "Ridhuan", "PrivateDesigns", "user:secret", "figcraftDir", "repoUrl"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("MK-15 config export leaked forbidden token %q: %s", forbidden, text)
		}
	}

	// Import config into a second project restores policyProfile & batchPolicy safely.
	proj2, err := svc.CreateProject(ctx, owner, CreateProjectInput{Code: "MK-F2-IMP", Name: "Restore Target"})
	if err != nil {
		t.Fatal(err)
	}
	snap.PolicyProfile = PolicyProfileSoloStrict
	snap.WipLimit = 2
	snap.CustomLabels = []string{"backend", "security"}
	restored, err := svc.ImportProjectConfig(ctx, owner, proj2.ID, snap, "owner@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if restored.PolicyProfile != PolicyProfileSoloStrict || restored.WipLimit != 2 || len(restored.CustomLabels) != 2 {
		t.Fatalf("config import did not restore settings: %+v", restored)
	}
}

func TestFase2PostgresIntegration(t *testing.T) {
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

	svc := NewService(NewPostgresRepository(pool), []byte("pg-fase2-pepper"))
	code := "PGF2-" + strings.ToUpper(uuid.NewString()[:6])
	proj, err := svc.CreateProject(ctx, ownerID, CreateProjectInput{
		Code:          code,
		Name:          "PG Fase 2 Governance Test",
		PolicyProfile: PolicyProfileStagedApproval,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, `DELETE FROM mk_projects WHERE id = $1::uuid`, proj.ID)
	}()

	// Mockup lifecycle + approval + auto-stale on update + atomic migration on real Postgres!
	mk, err := svc.UpsertMockup(ctx, ownerID, proj.ID, UpsertMockupInput{
		Code: "MOCK-001", Title: "PG Board", FigcraftPath: "./d/v1.figcraft", FigcraftNodeID: "11",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.ApproveArtifact(ctx, ownerID, proj.ID, ApproveArtifactInput{
		ArtifactKind: ApprovalKindMockup, ArtifactCode: mk.Code, ExpectedVersion: 1, ApproverLabel: "owner",
	}); err != nil {
		t.Fatal(err)
	}
	mig, err := svc.MigrateDesignLinks(ctx, ownerID, proj.ID, MigrateDesignLinksInput{
		DryRun:          false,
		OldFigcraftPath: "./d/v1.figcraft",
		NewFigcraftPath: "./d/v2.figcraft",
		NodeMappings:    map[string]string{"MOCK-001": "22"},
	})
	if err != nil || !mig.Applied {
		t.Fatalf("PG migration failed: %+v err=%v", mig, err)
	}
	wb, err := svc.GetWorkbench(ctx, ownerID, proj.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(wb.Approvals) != 1 || wb.Approvals[0].Status != ApprovalStatusStale {
		t.Fatalf("PG Q21 auto-stale failed after migration: %+v", wb.Approvals)
	}

	// Bulk edit atomic rollback on Postgres.
	tk, err := svc.CreateTask(ctx, ownerID, proj.ID, CreateTaskInput{Title: "PG Bulk", Priority: "P2"})
	if err != nil {
		t.Fatal(err)
	}
	p0 := "P0"
	bulkFail, err := svc.BulkEditTasks(ctx, ownerID, proj.ID, BulkEditTasksInput{
		Mode: BulkModeAtomic,
		Items: []BulkTaskEditItem{
			{TaskCode: tk.Code, ExpectedVersion: tk.Version, Priority: &p0},
			{TaskCode: "TASK-999999", ExpectedVersion: 1, Priority: &p0},
		},
	})
	if err != nil || !bulkFail.RolledBack || bulkFail.AppliedCount != 0 {
		t.Fatalf("PG Q25 atomic rollback failed: %+v err=%v", bulkFail, err)
	}
}
