package kanban

import (
	"context"
	"encoding/json"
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
