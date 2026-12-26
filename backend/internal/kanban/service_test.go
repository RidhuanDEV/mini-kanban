package kanban

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestEndToEndADRSupersessionAndMCPControlPlane(t *testing.T) {
	ctx := context.Background()
	svc := NewService(NewMemoryRepository(), []byte("unit-test-pepper-at-least-32-bytes!!"))
	owner := "00000000-0000-4000-8000-000000000010"

	proj, err := svc.CreateProject(ctx, owner, CreateProjectInput{
		Code:        "MK-CORE",
		Name:        "Mini Kanban Platform",
		Description: "Spec-driven AI Kanban",
		WipLimit:    3,
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	if _, err = svc.UpsertRequirement(ctx, owner, proj.ID, UpsertRequirementInput{
		Code:         "FR-AUTH-001",
		Title:        "Session Authentication",
		Priority:     "P0",
		InvariantsMd: "Zero token in localStorage after ADR-002",
		GherkinAc:    "Given valid credentials When POST /api/auth/login Then set HttpOnly cookie",
	}); err != nil {
		t.Fatalf("UpsertRequirement: %v", err)
	}

	mock, err := svc.UpsertMockup(ctx, owner, proj.ID, UpsertMockupInput{
		Code:           "MOCK-001",
		Title:          "Kanban & Capsule Screen",
		AssetKind:      "FIGCRAFT_LOCAL",
		FigcraftPath:   `./designs/02-Wireframes-Mini-Kanban.figcraft`,
		FigcraftPage:   "01 Papan Kanban & Kapsul MCP",
		FigcraftNodeID: "19",
		UIStateContract: map[string]string{
			"default": "3-column board with capsule drawer",
			"loading": "Card skeleton placeholders",
			"empty":   "CTA split from SRS",
			"error":   "Inline retry preserving filters",
			"409":     "Reload capsule banner on ADR change",
		},
	})
	if err != nil || mock.FigcraftURI != "figcraft://node/19" {
		t.Fatalf("UpsertMockup: %v uri=%q", err, mock.FigcraftURI)
	}

	adr1, err := svc.CreateADR(ctx, owner, proj.ID, CreateADRInput{
		Title:      "Store JWT in Browser LocalStorage",
		Status:     "PROPOSED",
		ContextMd:  "Initial quick prototype auth",
		DecisionMd: "Keep bearer JWT in localStorage",
		OptionsConsidered: []ADROption{
			{Title: "LocalStorage JWT", Summary: "Simple client storage", Chosen: true},
			{Title: "HttpOnly Cookie", Summary: "Server cookie", Chosen: false},
		},
		ConsequencesMd: "Vulnerable to XSS token exfiltration",
	})
	if err != nil {
		t.Fatalf("CreateADR 1: %v", err)
	}
	if _, err = svc.AcceptADR(ctx, owner, proj.ID, adr1.ID, "idem-adr-1"); err != nil {
		t.Fatalf("AcceptADR 1: %v", err)
	}

	t1, err := svc.CreateTask(ctx, owner, proj.ID, CreateTaskInput{
		TaskType:             "FEATURE",
		Title:                "Implement initial JWT login client",
		AcceptanceCriteriaMd: "Login stores token",
		Status:               "READY",
		Priority:             "P0",
		FrCodes:              []string{"FR-AUTH-001"},
		AdrCodes:             []string{"ADR-001"},
		MockupCodes:          []string{"MOCK-001"},
	})
	if err != nil {
		t.Fatalf("CreateTask 1: %v", err)
	}
	t2, err := svc.CreateTask(ctx, owner, proj.ID, CreateTaskInput{
		TaskType:             "FEATURE",
		Title:                "Add silent token refresh timer",
		AcceptanceCriteriaMd: "Refresh before expiry",
		Status:               "READY",
		Priority:             "P1",
		AdrCodes:             []string{"ADR-001"},
	})
	if err != nil {
		t.Fatalf("CreateTask 2: %v", err)
	}

	// Issue Read-Only Key (precision probe: must NOT allow task mutations) and Builder+Architect Key.
	roKeyRes, err := svc.CreateAPIKey(ctx, owner, proj.ID, "readonly-agent", []string{ScopeReadSpecs}, 30)
	if err != nil {
		t.Fatalf("CreateAPIKey ro: %v", err)
	}
	builderKeyRes, err := svc.CreateAPIKey(ctx, owner, proj.ID, "antigravity-agent", []string{ScopeReadSpecs, ScopeReadTasks, ScopeAgentImplement, ScopeAgentArchitect}, 30)
	if err != nil {
		t.Fatalf("CreateAPIKey builder: %v", err)
	}

	roAuth, err := svc.AuthenticateAPIKey(ctx, "Bearer "+roKeyRes.PlaintextKey)
	if err != nil {
		t.Fatalf("AuthenticateAPIKey ro: %v", err)
	}
	// Precision probe: read-only key attempting mutating claim_and_get_task_capsule must fail with FORBIDDEN_SCOPE.
	forbiddenResp, _ := svc.HandleMCP(ctx, roAuth, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"claim_and_get_task_capsule","arguments":{"taskCode":"TASK-1","idempotencyKey":"k1"}}}`))
	if forbiddenResp.Error == nil || !strings.Contains(forbiddenResp.Error.Message, "FORBIDDEN_SCOPE") {
		t.Fatalf("expected FORBIDDEN_SCOPE for read-only key, got %+v", forbiddenResp)
	}

	// Revocation probe: revoked key must fail closed immediately with API_KEY_REVOKED.
	if err = svc.RevokeAPIKey(ctx, owner, proj.ID, roKeyRes.Key.ID); err != nil {
		t.Fatalf("RevokeAPIKey: %v", err)
	}
	if _, err = svc.AuthenticateAPIKey(ctx, "Bearer "+roKeyRes.PlaintextKey); err == nil {
		t.Fatal("revoked API key was accepted")
	}

	agentAuth, err := svc.AuthenticateAPIKey(ctx, "Bearer "+builderKeyRes.PlaintextKey)
	if err != nil {
		t.Fatalf("AuthenticateAPIKey builder: %v", err)
	}

	// Agent claims TASK-1 and completes it with an Implementation Receipt.
	claim1, code := svc.HandleMCP(ctx, agentAuth, []byte(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"claim_and_get_task_capsule","arguments":{"taskCode":"`+t1.Code+`","agentSessionId":"gemini-session-1","idempotencyKey":"claim-1"}}}`))
	if code != 200 || claim1.Error != nil {
		t.Fatalf("claim TASK-1 failed: code=%d err=%+v", code, claim1.Error)
	}

	// Negative traversal probe on touchedFiles: "../secret" must be rejected.
	badPathResp, _ := svc.HandleMCP(ctx, agentAuth, []byte(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"update_task_progress","arguments":{"taskCode":"`+t1.Code+`","status":"DONE","touchedFiles":["../secret.env"],"verificationSummary":"ok","idempotencyKey":"u-bad"}}}`))
	if badPathResp.Error == nil {
		t.Fatal("path traversal in touchedFiles was accepted")
	}

	done1, _ := svc.HandleMCP(ctx, agentAuth, []byte(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"update_task_progress","arguments":{"taskCode":"`+t1.Code+`","status":"DONE","touchedFiles":["frontend/src/auth/jwtClient.ts","frontend/src/api/http.ts"],"verificationSummary":"Vitest 12/12 PASS","gitCommitSha":"a81c92f","compliedAdrCodes":["ADR-001"],"idempotencyKey":"done-1"}}}`))
	if done1.Error != nil {
		t.Fatalf("complete TASK-1 failed: %+v", done1.Error)
	}

	// Agent claims TASK-2 (stays IN_PROGRESS when ADR changes!).
	claim2, _ := svc.HandleMCP(ctx, agentAuth, []byte(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"claim_and_get_task_capsule","arguments":{"taskCode":"`+t2.Code+`","agentSessionId":"gemini-session-1","idempotencyKey":"claim-2"}}}`))
	if claim2.Error != nil {
		t.Fatalf("claim TASK-2 failed: %+v", claim2.Error)
	}

	// Propose ADR-002 superseding ADR-001.
	adr2, err := svc.CreateADR(ctx, owner, proj.ID, CreateADRInput{
		Title:           "Switch Session Auth to HttpOnly SameSite=Lax Cookie",
		Status:          "PROPOSED",
		SupersedesAdrID: adr1.ID,
		ContextMd:       "Eliminate XSS token theft risk",
		DecisionMd:      "Store refresh token exclusively in HttpOnly cookie and access token in memory",
		OptionsConsidered: []ADROption{
			{Title: "Keep LocalStorage", Summary: "High XSS risk", Chosen: false},
			{Title: "HttpOnly Cookie + Memory Access Token", Summary: "ASVS L2 compliant", Chosen: true},
		},
		ConsequencesMd: "Requires refactoring jwtClient.ts and http.ts",
	})
	if err != nil {
		t.Fatalf("CreateADR 2: %v", err)
	}

	// Agent without approve:adr scope calls supersede_adr_and_analyze_impact -> MUST pause at HITL_APPROVAL_REQUIRED.
	hitlResp, _ := svc.HandleMCP(ctx, agentAuth, []byte(`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"supersede_adr_and_analyze_impact","arguments":{"newAdrCodeOrId":"`+adr2.Code+`","executeApprove":true,"idempotencyKey":"sup-1"}}}`))
	if hitlResp.Error != nil {
		t.Fatalf("HITL impact preview error: %+v", hitlResp.Error)
	}
	rawHitl, _ := json.Marshal(hitlResp.Result)
	if !strings.Contains(string(rawHitl), "HITL_APPROVAL_REQUIRED") {
		t.Fatalf("expected HITL_APPROVAL_REQUIRED, got %s", string(rawHitl))
	}

	// Monarch approves ADR-002 -> atomically supersedes ADR-001, blocks TASK-2, and auto-spawns TASK-3 REFACTOR to BACKLOG!
	outcome, err := svc.AcceptADR(ctx, owner, proj.ID, adr2.ID, "monarch-approve-adr2")
	if err != nil {
		t.Fatalf("AcceptADR 2: %v", err)
	}
	if outcome.SupersededADRCode != "ADR-001" || len(outcome.SpawnedTaskCodes) != 1 || len(outcome.BlockedTaskCodes) != 1 {
		t.Fatalf("unexpected supersession outcome: %+v", outcome)
	}
	refactorCode := outcome.SpawnedTaskCodes[0]

	// Falsification probe on Compiled Context Capsule: claiming the spawned REFACTOR task MUST include ADR-002 and EXCLUDE ADR-001!
	capsule, err := svc.GetTaskCapsule(ctx, owner, proj.ID, refactorCode)
	if err != nil {
		t.Fatalf("GetTaskCapsule refactor: %v", err)
	}
	for _, active := range capsule.ActiveADRs {
		if active.Code == "ADR-001" {
			t.Fatal("CRITICAL DEFECT: superseded ADR-001 leaked into activeAdrs of compiled capsule!")
		}
	}
	if len(capsule.ActiveADRs) != 1 || capsule.ActiveADRs[0].Code != "ADR-002" {
		t.Fatalf("expected ADR-002 as sole active ADR, got %+v", capsule.ActiveADRs)
	}
	if !slices.Contains(capsule.ExcludedSupersededADRs, "ADR-001") {
		t.Fatalf("expected ADR-001 in excludedSupersededAdrs, got %v", capsule.ExcludedSupersededADRs)
	}
	if !slices.Contains(capsule.Task.TouchedFiles, "frontend/src/auth/jwtClient.ts") {
		t.Fatalf("expected inherited touchedFiles on REFACTOR task, got %v", capsule.Task.TouchedFiles)
	}
}

func TestTeamRolesGitSyncAndProgressMarkdown(t *testing.T) {
	ctx := context.Background()
	mem := NewMemoryRepository()
	ownerID := "00000000-0000-4000-8000-000000000101"
	adminID := "00000000-0000-4000-8000-000000000102"
	memberID := "00000000-0000-4000-8000-000000000103"
	viewerID := "00000000-0000-4000-8000-000000000104"
	mem.RegisterUser(ownerID, "owner@example.test")
	mem.RegisterUser(adminID, "admin@example.test")
	mem.RegisterUser(memberID, "member@example.test")
	mem.RegisterUser(viewerID, "viewer@example.test")

	svc := NewService(mem, []byte("unit-test-pepper-at-least-32-bytes!!"))
	proj, err := svc.CreateProject(ctx, ownerID, CreateProjectInput{Code: "TEAM-1", Name: "Team Workflow", WipLimit: 3})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.AddProjectMember(ctx, ownerID, proj.ID, "admin@example.test", MemberRoleAdmin); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.AddProjectMember(ctx, adminID, proj.ID, "member@example.test", MemberRoleMember); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.AddProjectMember(ctx, adminID, proj.ID, "viewer@example.test", MemberRoleViewer); err != nil {
		t.Fatal(err)
	}

	// ADMIN cannot remove OWNER; last OWNER cannot be removed.
	if err = svc.RemoveProjectMember(ctx, adminID, proj.ID, ownerID); err == nil {
		t.Fatal("ADMIN should not be allowed to remove OWNER")
	}
	if err = svc.RemoveProjectMember(ctx, ownerID, proj.ID, ownerID); err == nil {
		t.Fatal("last OWNER should not be removable")
	}
	// VIEWER cannot create tasks.
	if _, err = svc.CreateTask(ctx, viewerID, proj.ID, CreateTaskInput{Title: "Unauthorized"}); err == nil {
		t.Fatal("VIEWER should not be able to create tasks")
	}

	adr1, err := svc.CreateADR(ctx, memberID, proj.ID, CreateADRInput{
		Title:             "Initial Auth",
		ContextMd:         "Start",
		DecisionMd:        "Legacy JWT",
		ConsequencesMd:    "Replace later",
		OptionsConsidered: []ADROption{{Title: "A", Summary: "Old", Chosen: true}, {Title: "B", Summary: "New", Chosen: false}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.AcceptADR(ctx, ownerID, proj.ID, adr1.ID, "team-adr-1"); err != nil {
		t.Fatal(err)
	}

	t1, err := svc.CreateTask(ctx, memberID, proj.ID, CreateTaskInput{
		Title:                "Build login handler",
		Status:               "READY",
		AcceptanceCriteriaMd: "Login works",
		AssigneeLabel:        "member@example.test",
		AdrCodes:             []string{"ADR-001"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if t1.AssigneeUserID != memberID {
		t.Fatalf("expected email auto-resolution to %s, got %q", memberID, t1.AssigneeUserID)
	}
	if _, err = svc.TransitionTask(ctx, memberID, proj.ID, t1.Code, TransitionTaskInput{
		Status:              "DONE",
		TouchedFiles:        []string{"backend/auth.go"},
		VerificationSummary: "unit pass",
	}); err != nil {
		t.Fatal(err)
	}

	// Supersede ADR-001 -> marks TASK-1 ADR_OUTDATED.
	adr2, err := svc.CreateADR(ctx, memberID, proj.ID, CreateADRInput{
		Title:             "Cookie Auth",
		SupersedesAdrID:   adr1.ID,
		ContextMd:         "Harden",
		DecisionMd:        "HttpOnly cookie",
		ConsequencesMd:    "Refactor auth.go",
		OptionsConsidered: []ADROption{{Title: "A", Summary: "Old", Chosen: false}, {Title: "B", Summary: "New", Chosen: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.AcceptADR(ctx, adminID, proj.ID, adr2.ID, "team-adr-2"); err != nil {
		t.Fatal(err)
	}

	// Sync commits mentioning outdated file -> triggers ADRComplianceAlerts and dedups on replay.
	commits := []GitCommitInput{
		{SHA: "1234567abcdef", Author: "dev-git", Message: "chore: tweak TASK-1 helper", ChangedFiles: []string{"backend/auth.go"}},
		{SHA: "1234567abcdef", Author: "dev-git", Message: "chore: duplicate", ChangedFiles: []string{"backend/auth.go"}},
	}
	syncRes, err := svc.SyncGitCommits(ctx, proj.ID, commits, "tester", "")
	if err != nil {
		t.Fatal(err)
	}
	if syncRes.SyncedCommits != 1 || syncRes.SkippedDuplicates != 1 || len(syncRes.ADRComplianceAlerts) == 0 {
		t.Fatalf("unexpected sync result: %+v", syncRes)
	}

	// Create API key and verify PROGRESS.md never leaks plaintext key.
	keyRes, err := svc.CreateAPIKey(ctx, ownerID, proj.ID, "progress-check", []string{ScopeReadSpecs, ScopeReadTasks}, 7)
	if err != nil {
		t.Fatal(err)
	}
	md, err := svc.ExportProgressMarkdown(ctx, viewerID, proj.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md.Markdown, "ADR-002") || strings.Contains(md.Markdown, keyRes.PlaintextKey) || strings.Contains(md.Markdown, "mk_live_") {
		t.Fatalf("invalid PROGRESS.md snapshot: %s", md.Markdown)
	}
}

func TestAgileScrumDAGDoDERDDriftAndEventHub(t *testing.T) {
	ctx := context.Background()
	svc := NewService(NewMemoryRepository(), []byte("unit-test-pepper-at-least-32-bytes!!"))
	owner := "00000000-0000-4000-8000-000000000201"
	proj, err := svc.CreateProject(ctx, owner, CreateProjectInput{Code: "AGILE-1", Name: "Agile Suite", WipLimit: 3})
	if err != nil {
		t.Fatal(err)
	}

	// EventHub replay + snapshot_required overflow probe.
	ch, _, _, unsub := svc.Hub.Subscribe(proj.ID, 0)
	defer unsub()
	for i := 0; i < 70; i++ {
		svc.publish(proj.ID, "task.updated", "TASK-1", "test event")
	}
	select {
	case <-ch:
	default:
		t.Fatal("expected buffered event on EventHub subscriber channel")
	}
	_, replay, snapReq, unsub2 := svc.Hub.Subscribe(proj.ID, 1)
	defer unsub2()
	if !snapReq {
		t.Fatalf("expected snapshotRequired=true when cursor falls behind buffer, got replay len=%d", len(replay))
	}

	// Max 1 ACTIVE sprint per project.
	sp1, err := svc.UpsertSprint(ctx, owner, proj.ID, UpsertSprintInput{Name: "Sprint 1", Status: "ACTIVE", CapacityPoints: 13})
	if err != nil || sp1.Code != "SPRINT-1" {
		t.Fatalf("UpsertSprint 1: %v %+v", err, sp1)
	}
	if _, err = svc.UpsertSprint(ctx, owner, proj.ID, UpsertSprintInput{Name: "Sprint 2", Status: "ACTIVE", CapacityPoints: 13}); err == nil {
		t.Fatal("expected conflict when activating a second sprint while SPRINT-1 is ACTIVE")
	}

	// ERD entity & API contract linked to FR.
	if _, err = svc.UpsertRequirement(ctx, owner, proj.ID, UpsertRequirementInput{
		Code: "FR-ORD-001", Title: "Orders", Priority: "P0", GherkinAc: "Given cart When checkout Then order saved",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.UpsertERDEntity(ctx, owner, proj.ID, UpsertERDEntityInput{
		Code: "ERD-ORDERS", TableName: "orders", RLSEnabled: true,
		Columns: []ERDColumn{
			{Name: "id", DataType: "uuid", PrimaryKey: true},
			{Name: "total_cents", DataType: "bigint"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.UpsertAPIContract(ctx, owner, proj.ID, UpsertAPIContractInput{
		Code: "API-ORDERS-CREATE", Method: "POST", Path: "/api/orders", Summary: "Create order",
		FrCodes: []string{"FR-ORD-001"}, ErdCodes: []string{"ERD-ORDERS"},
	}); err != nil {
		t.Fatal(err)
	}

	// Dependency guard + DoD completion guard + DAG cycle guard.
	taskA, err := svc.CreateTask(ctx, owner, proj.ID, CreateTaskInput{
		Title: "Order schema", Status: "READY", AcceptanceCriteriaMd: "Migration done",
		SprintCode: sp1.Code, StoryPoints: 5, FrCodes: []string{"FR-ORD-001"},
		ErdCodes: []string{"ERD-ORDERS"}, ApiCodes: []string{"API-ORDERS-CREATE"},
		DodChecklist: []ChecklistItem{{ID: "d1", Label: "Unit test pass", Done: false}},
	})
	if err != nil {
		t.Fatal(err)
	}
	taskB, err := svc.CreateTask(ctx, owner, proj.ID, CreateTaskInput{
		Title: "Order API", Status: "READY", AcceptanceCriteriaMd: "Endpoint live",
		SprintCode: sp1.Code, StoryPoints: 3, DependsOnCodes: []string{taskA.Code},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Unmet dependency blocks IN_PROGRESS transition on taskB.
	if _, err = svc.TransitionTask(ctx, owner, proj.ID, taskB.Code, TransitionTaskInput{Status: "IN_PROGRESS"}); err == nil {
		t.Fatal("expected unmet dependency guard to block TASK-2 IN_PROGRESS")
	}

	// DAG cycle rejected when TASK-1 depends on TASK-2.
	cycleDeps := []string{taskB.Code}
	if _, err = svc.TransitionTask(ctx, owner, proj.ID, taskA.Code, TransitionTaskInput{
		Status: "READY", DependsOnCodes: cycleDeps, UpdateDependsOn: true,
	}); err == nil {
		t.Fatal("expected DAG cycle rejection when TASK-1 depends on TASK-2")
	}

	// Incomplete DoD blocks DONE on taskA.
	if _, err = svc.TransitionTask(ctx, owner, proj.ID, taskA.Code, TransitionTaskInput{
		Status: "DONE", TouchedFiles: []string{"orders.sql"}, VerificationSummary: "ok",
	}); err == nil {
		t.Fatal("expected DoD incomplete error on DONE transition")
	}

	// Complete DoD -> DONE succeeds and unlocks taskB.
	if _, err = svc.TransitionTask(ctx, owner, proj.ID, taskA.Code, TransitionTaskInput{
		Status: "DONE", TouchedFiles: []string{"orders.sql"}, VerificationSummary: "ok",
		DodChecklist: []ChecklistItem{{ID: "d1", Label: "Unit test pass", Done: true}}, UpdateDodChecklist: true,
	}); err != nil {
		t.Fatalf("expected DONE to succeed with complete DoD: %v", err)
	}

	// Breaking ERD column removal marks linked DONE taskA as SPEC_UPDATED.
	if _, err = svc.UpsertERDEntity(ctx, owner, proj.ID, UpsertERDEntityInput{
		Code: "ERD-ORDERS", TableName: "orders", RLSEnabled: true,
		Columns: []ERDColumn{{Name: "id", DataType: "uuid", PrimaryKey: true}},
	}); err != nil {
		t.Fatal(err)
	}
	wb, err := svc.GetWorkbench(ctx, owner, proj.ID)
	if err != nil {
		t.Fatal(err)
	}
	var drifted bool
	for _, tk := range wb.Tasks {
		if tk.Code == taskA.Code && tk.DriftStatus == "SPEC_UPDATED" {
			drifted = true
		}
	}
	if !drifted {
		t.Fatalf("expected breaking ERD change to mark %s SPEC_UPDATED", taskA.Code)
	}
	if wb.Metrics.ActiveSprintCode != "SPRINT-1" || wb.Metrics.CompletedPoints != 5 || len(wb.RTM) != 1 || wb.RTM[0].Status != "VERIFIED" {
		t.Fatalf("unexpected metrics/RTM: metrics=%+v rtm=%+v", wb.Metrics, wb.RTM)
	}
}

func TestPerProjectSettingsAndIsolation(t *testing.T) {
	ctx := context.Background()
	mem := NewMemoryRepository()
	owner := "00000000-0000-4000-8000-000000000301"
	mem.RegisterUser(owner, "owner@example.test")
	svc := NewService(mem, []byte("unit-test-pepper-at-least-32-bytes!!"))

	reqUI := true
	projA, err := svc.CreateProject(ctx, owner, CreateProjectInput{
		Code:                "SHADOW-A",
		Name:                "Shadow Alpha",
		WipLimit:            4,
		FigcraftDir:         "designs/shadow-alpha",
		RequireFigcraftOnUI: &reqUI,
		RepoURL:             "https://github.com/example/shadow-alpha.git",
		DefaultBranch:       "main",
		DefaultDodTemplate:  []string{"Unit tests pass", "FigCraft mockup synced"},
		LeaseTTLMinutes:     60,
		CustomLabels:        []string{"backend", "ui"},
	})
	if err != nil {
		t.Fatalf("CreateProject A: %v", err)
	}
	if _, err = svc.CreateProject(ctx, owner, CreateProjectInput{
		Code:        "BAD-DIR",
		Name:        "Bad Dir",
		FigcraftDir: "../outside",
	}); err == nil {
		t.Fatal("expected figcraftDir traversal to be rejected")
	}

	// Default DoD template inherits onto newly created tasks when omitted.
	inheritedTask, err := svc.CreateTask(ctx, owner, projA.ID, CreateTaskInput{
		Title: "Inherit DoD", Status: "READY", AcceptanceCriteriaMd: "Works",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(inheritedTask.DodChecklist) != 2 || inheritedTask.DodChecklist[0].Label != "Unit tests pass" {
		t.Fatalf("expected inherited DoD template, got %+v", inheritedTask.DodChecklist)
	}

	// Second project on the same hub stays isolated with its own settings.
	projB, err := svc.CreateProject(ctx, owner, CreateProjectInput{
		Code: "SHADOW-B", Name: "Shadow Beta", FigcraftDir: "designs/shadow-beta", WipLimit: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	updatedA, err := svc.UpdateProjectSettings(ctx, owner, projA.ID, UpdateProjectSettingsInput{
		WipLimit: 5, UpdateWipLimit: true,
		LeaseTTLMinutes: 90, UpdateLeaseTTLMinutes: true,
	})
	if err != nil || updatedA.WipLimit != 5 || updatedA.LeaseTTLMinutes != 90 {
		t.Fatalf("UpdateProjectSettings A failed: %v %+v", err, updatedA)
	}
	wbB, err := svc.GetWorkbench(ctx, owner, projB.ID)
	if err != nil {
		t.Fatal(err)
	}
	if wbB.Project.FigcraftDir != "designs/shadow-beta" || wbB.Project.WipLimit != 2 || len(wbB.Project.DefaultDodTemplate) != 0 {
		t.Fatalf("project B leaked project A settings: %+v", wbB.Project)
	}
}

func TestTaskLabelsAndEditableDetails(t *testing.T) {
	ctx := context.Background()
	svc := NewService(NewMemoryRepository(), []byte("unit-test-pepper-at-least-32-bytes!!"))
	owner := "00000000-0000-4000-8000-000000000401"
	proj, err := svc.CreateProject(ctx, owner, CreateProjectInput{
		Code:         "PARITY-1",
		Name:         "Parity Project",
		WipLimit:     3,
		CustomLabels: []string{"backend", "security", "ui"},
	})
	if err != nil {
		t.Fatal(err)
	}

	task, err := svc.CreateTask(ctx, owner, proj.ID, CreateTaskInput{
		Title:                "Initial title",
		DescriptionMd:        "Initial description",
		AcceptanceCriteriaMd: "Initial AC",
		Status:               "READY",
		Labels:               []string{"backend", "security", "backend"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(task.Labels) != 2 || task.Labels[0] != "backend" || task.Labels[1] != "security" {
		t.Fatalf("expected deduplicated labels [backend security], got %v", task.Labels)
	}

	// Update title, descriptionMd, acceptanceCriteriaMd, and labels via TransitionTask.
	updated, err := svc.TransitionTask(ctx, owner, proj.ID, task.Code, TransitionTaskInput{
		Status:                     "READY",
		ExpectedVersion:            task.Version,
		Title:                      "Renamed title",
		UpdateTitle:                true,
		DescriptionMd:              "Updated markdown body",
		UpdateDescriptionMd:        true,
		AcceptanceCriteriaMd:       "Given updated AC",
		UpdateAcceptanceCriteriaMd: true,
		Labels:                     []string{"ui", "security"},
		UpdateLabels:               true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "Renamed title" || updated.DescriptionMd != "Updated markdown body" || updated.AcceptanceCriteriaMd != "Given updated AC" {
		t.Fatalf("expected updated task text fields, got %+v", updated)
	}
	if len(updated.Labels) != 2 || updated.Labels[0] != "ui" || updated.Labels[1] != "security" {
		t.Fatalf("expected updated labels [ui security], got %v", updated.Labels)
	}

	// Validation bounds: blank title, >20 labels, >40-char label must fail.
	if _, err = svc.TransitionTask(ctx, owner, proj.ID, task.Code, TransitionTaskInput{
		Status: "READY", Title: "   ", UpdateTitle: true,
	}); err == nil {
		t.Fatal("expected blank title update to be rejected")
	}
	tooMany := make([]string, 21)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf("lbl-%d", i)
	}
	if _, err = svc.CreateTask(ctx, owner, proj.ID, CreateTaskInput{
		Title: "Too many labels", Status: "BACKLOG", Labels: tooMany,
	}); err == nil {
		t.Fatal("expected >20 labels to be rejected")
	}
	if _, err = svc.CreateTask(ctx, owner, proj.ID, CreateTaskInput{
		Title: "Long label", Status: "BACKLOG", Labels: []string{strings.Repeat("a", 41)},
	}); err == nil {
		t.Fatal("expected >40-char label to be rejected")
	}
}
