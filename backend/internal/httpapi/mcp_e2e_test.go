package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"minikanban/backend/internal/kanban"
)

type rpcEnvelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func postMCP(t *testing.T, client *http.Client, url, bearer string, payload string) (int, []byte, http.Header) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, body, resp.Header
}

func decodeRPC(t *testing.T, status int, body []byte) rpcEnvelope {
	t.Helper()
	if status != http.StatusOK {
		t.Fatalf("expected HTTP 200, got %d body=%s", status, string(body))
	}
	var env rpcEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatalf("invalid JSON-RPC response %q: %v", string(body), err)
	}
	return env
}

func TestMCPStreamableHTTPEndToEnd(t *testing.T) {
	server, err := testBareServer(testConfig())
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(server.Router)
	defer ts.Close()
	client := ts.Client()
	mcpURL := ts.URL + "/api/mcp"

	owner := "00000000-0000-4000-8000-000000000042"
	proj, err := server.Kanban.CreateProject(t.Context(), owner, kanban.CreateProjectInput{
		Code:        "MK-E2E",
		Name:        "Mini Kanban E2E",
		Description: "End-to-end MCP compatibility suite",
		WipLimit:    3,
	})
	if err != nil {
		t.Fatal(err)
	}
	roKey, err := server.Kanban.CreateAPIKey(t.Context(), owner, proj.ID, "ro-host", []string{kanban.ScopeReadSpecs, kanban.ScopeReadTasks}, 7)
	if err != nil {
		t.Fatal(err)
	}
	fullKey, err := server.Kanban.CreateAPIKey(t.Context(), owner, proj.ID, "architect-builder-host", []string{
		kanban.ScopeReadSpecs, kanban.ScopeReadTasks, kanban.ScopeAgentImplement, kanban.ScopeAgentArchitect,
	}, 7)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Missing / invalid / revoked API keys -> 401 with WWW-Authenticate: Bearer.
	status, _, hdr := postMCP(t, client, mcpURL, "", `{"jsonrpc":"2.0","id":1,"method":"ping"}`)
	if status != http.StatusUnauthorized || hdr.Get("WWW-Authenticate") != "Bearer" {
		t.Fatalf("missing key: status=%d www-auth=%q", status, hdr.Get("WWW-Authenticate"))
	}
	status, _, hdr = postMCP(t, client, mcpURL, "mk_live_invalid1_secretvalue1234567890", `{"jsonrpc":"2.0","id":1,"method":"ping"}`)
	if status != http.StatusUnauthorized || hdr.Get("WWW-Authenticate") != "Bearer" {
		t.Fatalf("invalid key: status=%d www-auth=%q", status, hdr.Get("WWW-Authenticate"))
	}
	revokeTarget, err := server.Kanban.CreateAPIKey(t.Context(), owner, proj.ID, "temp-revoke", []string{kanban.ScopeReadSpecs}, 7)
	if err != nil {
		t.Fatal(err)
	}
	if err = server.Kanban.RevokeAPIKey(t.Context(), owner, proj.ID, revokeTarget.Key.ID); err != nil {
		t.Fatal(err)
	}
	status, _, hdr = postMCP(t, client, mcpURL, revokeTarget.PlaintextKey, `{"jsonrpc":"2.0","id":1,"method":"ping"}`)
	if status != http.StatusUnauthorized || hdr.Get("WWW-Authenticate") != "Bearer" {
		t.Fatalf("revoked key: status=%d www-auth=%q", status, hdr.Get("WWW-Authenticate"))
	}

	// 2. GET /api/mcp and DELETE /api/mcp -> 405 with Allow: POST.
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		req, reqErr := http.NewRequest(method, mcpURL, nil)
		if reqErr != nil {
			t.Fatal(reqErr)
		}
		resp, doErr := client.Do(req)
		if doErr != nil {
			t.Fatal(doErr)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusMethodNotAllowed || resp.Header.Get("Allow") != http.MethodPost {
			t.Fatalf("%s /api/mcp: status=%d allow=%q", method, resp.StatusCode, resp.Header.Get("Allow"))
		}
	}

	// 3. Protocol version negotiation + outer envelope _meta tolerance.
	status, body, _ := postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","id":1,"method":"initialize","_meta":{"trace":"abc"},"params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"probe","version":"1.0"}}}`)
	initEnv := decodeRPC(t, status, body)
	var initRes struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if err = json.Unmarshal(initEnv.Result, &initRes); err != nil || initRes.ProtocolVersion != "2025-03-26" {
		t.Fatalf("expected echoed protocolVersion 2025-03-26, got %q err=%v body=%s", initRes.ProtocolVersion, err, string(body))
	}
	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","id":2,"method":"initialize","params":{"protocolVersion":"2024-01-01"}}`)
	initFallback := decodeRPC(t, status, body)
	if err = json.Unmarshal(initFallback.Result, &initRes); err != nil || initRes.ProtocolVersion != "2025-11-25" {
		t.Fatalf("expected fallback protocolVersion 2025-11-25, got %q err=%v", initRes.ProtocolVersion, err)
	}

	// 4. notifications/initialized -> 202 with empty body.
	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	if status != http.StatusAccepted || len(bytes.TrimSpace(body)) != 0 {
		t.Fatalf("notification: status=%d body=%q", status, string(body))
	}
	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","id":null,"method":"notifications/cancelled"}`)
	if status != http.StatusAccepted || len(bytes.TrimSpace(body)) != 0 {
		t.Fatalf("null-id notification: status=%d body=%q", status, string(body))
	}

	// 5. tools/list returns 23 tools including Fase 2 & Fase 3 tools, zero projectId/tenantId.
	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","id":3,"method":"tools/list"}`)
	listEnv := decodeRPC(t, status, body)
	var toolsRes struct {
		Tools []struct {
			Name        string `json:"name"`
			InputSchema struct {
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"inputSchema"`
		} `json:"tools"`
	}
	if err = json.Unmarshal(listEnv.Result, &toolsRes); err != nil {
		t.Fatal(err)
	}
	if len(toolsRes.Tools) != 23 {
		t.Fatalf("expected 23 tools, got %d", len(toolsRes.Tools))
	}
	toolNames := make([]string, 0, len(toolsRes.Tools))
	for _, tool := range toolsRes.Tools {
		toolNames = append(toolNames, tool.Name)
		if _, hasProj := tool.InputSchema.Properties["projectId"]; hasProj {
			t.Fatalf("tool %s exposes forbidden projectId arg", tool.Name)
		}
		if _, hasTenant := tool.InputSchema.Properties["tenantId"]; hasTenant {
			t.Fatalf("tool %s exposes forbidden tenantId arg", tool.Name)
		}
	}
	for _, want := range []string{
		"create_task", "upsert_mockup", "claim_and_get_task_capsule", "update_task_progress",
		"add_task_comment", "supersede_adr_and_analyze_impact", "sync_git_commits", "export_progress_markdown",
		"upsert_erd_entity", "upsert_api_contract", "manage_scrum_planning", "get_traceability_and_metrics",
		"update_project_settings", "migrate_design_links", "validate_batch_plan", "bulk_edit_tasks",
		"export_project_config", "update_column_config", "manage_automation_rules",
	} {
		if !slices.Contains(toolNames, want) {
			t.Fatalf("missing tool %q in %v", want, toolNames)
		}
	}

	// 6. resources/list, prompts/list -> 200 empty arrays; unknown method -> HTTP 200 + -32601.
	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","id":4,"method":"resources/list"}`)
	resEnv := decodeRPC(t, status, body)
	if !strings.Contains(string(resEnv.Result), `"resources":[]`) {
		t.Fatalf("unexpected resources/list: %s", string(resEnv.Result))
	}
	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","id":5,"method":"prompts/list"}`)
	promptEnv := decodeRPC(t, status, body)
	if !strings.Contains(string(promptEnv.Result), `"prompts":[]`) {
		t.Fatalf("unexpected prompts/list: %s", string(promptEnv.Result))
	}
	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","id":6,"method":"unknown/ping"}`)
	unkEnv := decodeRPC(t, status, body)
	if unkEnv.Error == nil || unkEnv.Error.Code != -32601 {
		t.Fatalf("expected JSON-RPC -32601 over HTTP 200, got %+v", unkEnv.Error)
	}

	// 7. Precision probes.
	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"upsert_mockup","arguments":{"code":"MOCK-099","title":"XSS Probe","externalUrl":"javascript:alert(1)","idempotencyKey":"p-xss"}}}`)
	xssEnv := decodeRPC(t, status, body)
	if xssEnv.Error == nil {
		t.Fatalf("expected error for javascript: externalUrl, got %s", string(xssEnv.Result))
	}
	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"create_task","arguments":{"title":"Spoofed","projectId":"other-proj","idempotencyKey":"p-spoof"}}}`)
	spoofEnv := decodeRPC(t, status, body)
	if spoofEnv.Error == nil || spoofEnv.Error.Code != -32602 {
		t.Fatalf("expected -32602 for spoofed projectId arg, got %+v", spoofEnv.Error)
	}
	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"create_task","arguments":{"title":"Missing DoR","status":"READY","idempotencyKey":"p-dor"}}}`)
	dorEnv := decodeRPC(t, status, body)
	if dorEnv.Error == nil {
		t.Fatalf("expected DoR error for READY task without AC/FR, got %s", string(dorEnv.Result))
	}
	status, body, _ = postMCP(t, client, mcpURL, roKey.PlaintextKey, `{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"create_task","arguments":{"title":"RO Write","idempotencyKey":"p-ro1"}}}`)
	roTaskEnv := decodeRPC(t, status, body)
	if roTaskEnv.Error == nil || !strings.Contains(roTaskEnv.Error.Message, "FORBIDDEN_SCOPE") {
		t.Fatalf("expected FORBIDDEN_SCOPE for RO create_task, got %+v", roTaskEnv.Error)
	}
	status, body, _ = postMCP(t, client, mcpURL, roKey.PlaintextKey, `{"jsonrpc":"2.0","id":11,"method":"tools/call","params":{"name":"upsert_mockup","arguments":{"code":"MOCK-010","title":"RO Mock","idempotencyKey":"p-ro2"}}}`)
	roMockEnv := decodeRPC(t, status, body)
	if roMockEnv.Error == nil || !strings.Contains(roMockEnv.Error.Message, "FORBIDDEN_SCOPE") {
		t.Fatalf("expected FORBIDDEN_SCOPE for RO upsert_mockup, got %+v", roMockEnv.Error)
	}

	// 8. Recall E2E flow over live HTTP: mockup (with _meta) -> ADR-001 -> task -> claim -> DONE receipt -> ADR-002 supersede -> clean REFACTOR capsule.
	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","id":12,"method":"tools/call","params":{"name":"upsert_mockup","arguments":{"_meta":{"progressToken":"mk-1"},"code":"MOCK-010","title":"Kanban Board","assetKind":"FIGCRAFT_LOCAL","figcraftPath":"./designs/02-Wireframes-Mini-Kanban.figcraft","figcraftPage":"01 Papan Kanban","figcraftNodeId":"19","uiStateContract":{"default":"3 columns"},"idempotencyKey":"mk-010"}}}`)
	mkEnv := decodeRPC(t, status, body)
	if mkEnv.Error != nil || !strings.Contains(string(mkEnv.Result), "figcraft://node/19") {
		t.Fatalf("upsert_mockup failed: err=%+v result=%s", mkEnv.Error, string(mkEnv.Result))
	}

	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","id":13,"method":"tools/call","params":{"name":"propose_or_update_spec","arguments":{"kind":"ADR","title":"Initial Cookie Auth","contentMd":"Need session auth","optionsConsidered":[{"title":"JWT","summary":"Client token","chosen":false},{"title":"Cookie","summary":"HttpOnly","chosen":true}],"decisionMd":"Use simple session cookie","consequencesMd":"Server tracks session","idempotencyKey":"adr-1"}}}`)
	adr1Env := decodeRPC(t, status, body)
	if adr1Env.Error != nil {
		t.Fatalf("propose ADR-001 failed: %+v", adr1Env.Error)
	}
	var adr1Tool struct {
		StructuredContent struct {
			ADR kanban.ADR `json:"adr"`
		} `json:"structuredContent"`
	}
	if err = json.Unmarshal(adr1Env.Result, &adr1Tool); err != nil {
		t.Fatal(err)
	}
	if _, err = server.Kanban.AcceptADR(t.Context(), owner, proj.ID, adr1Tool.StructuredContent.ADR.ID, "owner-accept-adr-1"); err != nil {
		t.Fatal(err)
	}

	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","id":14,"method":"tools/call","params":{"name":"create_task","arguments":{"taskType":"FEATURE","title":"Build cookie login","acceptanceCriteriaMd":"HttpOnly cookie set on login","status":"READY","priority":"P0","adrCodes":["ADR-001"],"mockupCodes":["MOCK-010"],"idempotencyKey":"t-1"}}}`)
	t1Env := decodeRPC(t, status, body)
	if t1Env.Error != nil || !strings.Contains(string(t1Env.Result), `"TASK-1"`) {
		t.Fatalf("create_task failed: err=%+v result=%s", t1Env.Error, string(t1Env.Result))
	}

	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","id":15,"method":"tools/call","params":{"name":"claim_and_get_task_capsule","arguments":{"taskCode":"TASK-1","agentSessionId":"e2e-agent","idempotencyKey":"c-1"}}}`)
	c1Env := decodeRPC(t, status, body)
	if c1Env.Error != nil || !strings.Contains(string(c1Env.Result), "figcraft://node/19") {
		t.Fatalf("claim TASK-1 failed: err=%+v result=%s", c1Env.Error, string(c1Env.Result))
	}

	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","id":16,"method":"tools/call","params":{"name":"update_task_progress","arguments":{"taskCode":"TASK-1","status":"DONE","touchedFiles":["backend/internal/auth/cookie.go"],"verificationSummary":"go test PASS","gitCommitSha":"abc1234","compliedAdrCodes":["ADR-001"],"idempotencyKey":"u-1"}}}`)
	u1Env := decodeRPC(t, status, body)
	if u1Env.Error != nil {
		t.Fatalf("complete TASK-1 failed: %+v", u1Env.Error)
	}

	adr2Payload := `{"jsonrpc":"2.0","id":17,"method":"tools/call","params":{"name":"propose_or_update_spec","arguments":{"kind":"ADR","title":"Hardened __Host- Session Cookie","supersedesAdrId":"` + adr1Tool.StructuredContent.ADR.ID + `","contentMd":"Enforce __Host- prefix","optionsConsidered":[{"title":"Legacy cookie","summary":"No prefix","chosen":false},{"title":"__Host- cookie","summary":"Subdomain safe","chosen":true}],"decisionMd":"Use __Host- HttpOnly Secure SameSite=Lax","consequencesMd":"Refactor cookie.go","idempotencyKey":"adr-2"}}}`
	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, adr2Payload)
	adr2Env := decodeRPC(t, status, body)
	if adr2Env.Error != nil {
		t.Fatalf("propose ADR-002 failed: %+v", adr2Env.Error)
	}
	var adr2Tool struct {
		StructuredContent struct {
			ADR kanban.ADR `json:"adr"`
		} `json:"structuredContent"`
	}
	if err = json.Unmarshal(adr2Env.Result, &adr2Tool); err != nil {
		t.Fatal(err)
	}
	if _, err = server.Kanban.AcceptADR(t.Context(), owner, proj.ID, adr2Tool.StructuredContent.ADR.ID, "owner-accept-adr-2"); err != nil {
		t.Fatal(err)
	}

	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","id":18,"method":"tools/call","params":{"name":"get_kanban_board","arguments":{"taskType":"REFACTOR","status":"BACKLOG"}}}`)
	boardEnv := decodeRPC(t, status, body)
	if boardEnv.Error != nil || !strings.Contains(string(boardEnv.Result), `"TASK-2"`) {
		t.Fatalf("expected auto-spawned TASK-2 REFACTOR in BACKLOG, err=%+v result=%s", boardEnv.Error, string(boardEnv.Result))
	}

	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","id":19,"method":"tools/call","params":{"name":"claim_and_get_task_capsule","arguments":{"taskCode":"TASK-2","agentSessionId":"e2e-agent","idempotencyKey":"c-2"}}}`)
	c2Env := decodeRPC(t, status, body)
	if c2Env.Error != nil {
		t.Fatalf("claim TASK-2 failed: %+v", c2Env.Error)
	}
	var c2Tool struct {
		StructuredContent kanban.TaskCapsule `json:"structuredContent"`
	}
	if err = json.Unmarshal(c2Env.Result, &c2Tool); err != nil {
		t.Fatal(err)
	}
	capsule := c2Tool.StructuredContent
	if len(capsule.ActiveADRs) != 1 || capsule.ActiveADRs[0].Code != "ADR-002" {
		t.Fatalf("expected only ADR-002 in activeAdrs, got %+v", capsule.ActiveADRs)
	}
	if !slices.Contains(capsule.ExcludedSupersededADRs, "ADR-001") {
		t.Fatalf("expected ADR-001 in excludedSupersededAdrs, got %v", capsule.ExcludedSupersededADRs)
	}
	if len(capsule.Mockups) != 1 || capsule.Mockups[0].FigcraftURI != "figcraft://node/19" {
		t.Fatalf("expected MOCK-010 figcraft://node/19 on TASK-2 capsule, got %+v", capsule.Mockups)
	}
	if !slices.Contains(capsule.Task.TouchedFiles, "backend/internal/auth/cookie.go") {
		t.Fatalf("expected inherited touchedFiles on TASK-2, got %v", capsule.Task.TouchedFiles)
	}

	// 9. sync_git_commits precision (path traversal + RO scope) and recall (dedup + alert).
	status, body, _ = postMCP(t, client, mcpURL, roKey.PlaintextKey, `{"jsonrpc":"2.0","id":20,"method":"tools/call","params":{"name":"sync_git_commits","arguments":{"commits":[{"sha":"abcdef1","message":"TASK-1"}],"idempotencyKey":"gs-ro"}}}`)
	gsRoEnv := decodeRPC(t, status, body)
	if gsRoEnv.Error == nil || !strings.Contains(gsRoEnv.Error.Message, "FORBIDDEN_SCOPE") {
		t.Fatalf("expected FORBIDDEN_SCOPE for RO sync_git_commits, got %+v", gsRoEnv.Error)
	}
	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","id":21,"method":"tools/call","params":{"name":"sync_git_commits","arguments":{"commits":[{"sha":"abcdef1","message":"TASK-1","changedFiles":["../.env"]}],"idempotencyKey":"gs-bad"}}}`)
	gsBadEnv := decodeRPC(t, status, body)
	if gsBadEnv.Error == nil {
		t.Fatalf("expected path traversal rejection for sync_git_commits, got %s", string(gsBadEnv.Result))
	}
	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","id":22,"method":"tools/call","params":{"name":"sync_git_commits","arguments":{"commits":[{"sha":"deadbeef12","author":"teammate","message":"fix(auth): update TASK-1 handler","changedFiles":["backend/internal/auth/cookie.go"]}],"idempotencyKey":"gs-ok"}}}`)
	gsOkEnv := decodeRPC(t, status, body)
	if gsOkEnv.Error != nil || !strings.Contains(string(gsOkEnv.Result), `"adrComplianceAlerts"`) {
		t.Fatalf("sync_git_commits recall failed: err=%+v result=%s", gsOkEnv.Error, string(gsOkEnv.Result))
	}

	// 10. export_progress_markdown returns secret-free snapshot.
	status, body, _ = postMCP(t, client, mcpURL, roKey.PlaintextKey, `{"jsonrpc":"2.0","id":23,"method":"tools/call","params":{"name":"export_progress_markdown","arguments":{}}}`)
	mdEnv := decodeRPC(t, status, body)
	if mdEnv.Error != nil || !strings.Contains(string(mdEnv.Result), "ADR-002") || strings.Contains(string(mdEnv.Result), fullKey.PlaintextKey) {
		t.Fatalf("export_progress_markdown failed or leaked secret: err=%+v", mdEnv.Error)
	}

	// 11. Agile Scrum, Living ERD, API Contract & RTM/Metrics MCP tools.
	status, body, _ = postMCP(t, client, mcpURL, roKey.PlaintextKey, `{"jsonrpc":"2.0","id":24,"method":"tools/call","params":{"name":"upsert_erd_entity","arguments":{"code":"ERD-USERS","tableName":"users","rlsEnabled":true,"columns":[{"name":"id","dataType":"uuid","primaryKey":true}],"idempotencyKey":"erd-ro"}}}`)
	erdRoEnv := decodeRPC(t, status, body)
	if erdRoEnv.Error == nil || !strings.Contains(erdRoEnv.Error.Message, "FORBIDDEN_SCOPE") {
		t.Fatalf("expected FORBIDDEN_SCOPE for RO upsert_erd_entity, got %+v", erdRoEnv.Error)
	}

	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","id":25,"method":"tools/call","params":{"name":"upsert_erd_entity","arguments":{"code":"ERD-USERS","tableName":"app_users","rlsEnabled":true,"columns":[{"name":"id","dataType":"uuid","primaryKey":true},{"name":"email","dataType":"text","unique":true}],"idempotencyKey":"erd-1"}}}`)
	erdEnv := decodeRPC(t, status, body)
	if erdEnv.Error != nil || !strings.Contains(string(erdEnv.Result), "app_users") {
		t.Fatalf("upsert_erd_entity failed: err=%+v result=%s", erdEnv.Error, string(erdEnv.Result))
	}

	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","id":26,"method":"tools/call","params":{"name":"upsert_api_contract","arguments":{"code":"API-AUTH-LOGIN","method":"POST","path":"/api/auth/login","summary":"Issue session cookie","authPolicy":"public","erdCodes":["ERD-USERS"],"idempotencyKey":"api-1"}}}`)
	apiEnv := decodeRPC(t, status, body)
	if apiEnv.Error != nil || !strings.Contains(string(apiEnv.Result), "API-AUTH-LOGIN") {
		t.Fatalf("upsert_api_contract failed: err=%+v result=%s", apiEnv.Error, string(apiEnv.Result))
	}

	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","id":27,"method":"tools/call","params":{"name":"manage_scrum_planning","arguments":{"kind":"EPIC","title":"Core Auth","priority":"P0","idempotencyKey":"ep-1"}}}`)
	epEnv := decodeRPC(t, status, body)
	if epEnv.Error != nil || !strings.Contains(string(epEnv.Result), "EPIC-1") {
		t.Fatalf("manage_scrum_planning EPIC failed: err=%+v result=%s", epEnv.Error, string(epEnv.Result))
	}

	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","id":28,"method":"tools/call","params":{"name":"manage_scrum_planning","arguments":{"kind":"SPRINT","title":"Sprint 1","status":"ACTIVE","capacityPoints":13,"idempotencyKey":"sp-1"}}}`)
	spEnv := decodeRPC(t, status, body)
	if spEnv.Error != nil || !strings.Contains(string(spEnv.Result), "SPRINT-1") {
		t.Fatalf("manage_scrum_planning SPRINT failed: err=%+v result=%s", spEnv.Error, string(spEnv.Result))
	}

	status, body, _ = postMCP(t, client, mcpURL, roKey.PlaintextKey, `{"jsonrpc":"2.0","id":29,"method":"tools/call","params":{"name":"get_traceability_and_metrics","arguments":{}}}`)
	rtmEnv := decodeRPC(t, status, body)
	if rtmEnv.Error != nil || !strings.Contains(string(rtmEnv.Result), `"metrics"`) || !strings.Contains(string(rtmEnv.Result), `"SPRINT-1"`) {
		t.Fatalf("get_traceability_and_metrics failed: err=%+v result=%s", rtmEnv.Error, string(rtmEnv.Result))
	}

	// 12. update_project_settings precision (RO scope, path traversal) & recall (update + get_project_context).
	status, body, _ = postMCP(t, client, mcpURL, roKey.PlaintextKey, `{"jsonrpc":"2.0","id":30,"method":"tools/call","params":{"name":"update_project_settings","arguments":{"figcraftDir":"designs/e2e","idempotencyKey":"ps-ro"}}}`)
	psRoEnv := decodeRPC(t, status, body)
	if psRoEnv.Error == nil || !strings.Contains(psRoEnv.Error.Message, "FORBIDDEN_SCOPE") {
		t.Fatalf("expected FORBIDDEN_SCOPE for RO update_project_settings, got %+v", psRoEnv.Error)
	}
	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","id":31,"method":"tools/call","params":{"name":"update_project_settings","arguments":{"figcraftDir":"../escape","idempotencyKey":"ps-bad"}}}`)
	psBadEnv := decodeRPC(t, status, body)
	if psBadEnv.Error == nil {
		t.Fatalf("expected path traversal rejection for figcraftDir, got %s", string(psBadEnv.Result))
	}
	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","id":32,"method":"tools/call","params":{"name":"update_project_settings","arguments":{"figcraftDir":"designs/mk-e2e","leaseTtlMinutes":45,"defaultDodTemplate":["Tests pass","FigCraft synced"],"idempotencyKey":"ps-ok"}}}`)
	psOkEnv := decodeRPC(t, status, body)
	if psOkEnv.Error != nil || !strings.Contains(string(psOkEnv.Result), `"designs/mk-e2e"`) {
		t.Fatalf("update_project_settings failed: err=%+v result=%s", psOkEnv.Error, string(psOkEnv.Result))
	}
	status, body, _ = postMCP(t, client, mcpURL, roKey.PlaintextKey, `{"jsonrpc":"2.0","id":33,"method":"tools/call","params":{"name":"get_project_context","arguments":{}}}`)
	ctxEnv := decodeRPC(t, status, body)
	if ctxEnv.Error != nil || !strings.Contains(string(ctxEnv.Result), `"projectSettings"`) || !strings.Contains(string(ctxEnv.Result), `"FigCraft synced"`) {
		t.Fatalf("get_project_context missing projectSettings: err=%+v result=%s", ctxEnv.Error, string(ctxEnv.Result))
	}

	// 13. Task labels + editable title/descriptionMd/acceptanceCriteriaMd + label filter via MCP.
	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, `{"jsonrpc":"2.0","id":34,"method":"tools/call","params":{"name":"create_task","arguments":{"title":"Tagged Auth Task","descriptionMd":"Initial description","labels":["backend","security"],"idempotencyKey":"lbl-create"}}}`)
	lblCreateEnv := decodeRPC(t, status, body)
	if lblCreateEnv.Error != nil || !strings.Contains(string(lblCreateEnv.Result), `"security"`) {
		t.Fatalf("create_task with labels failed: err=%+v result=%s", lblCreateEnv.Error, string(lblCreateEnv.Result))
	}
	var createdTagged struct {
		StructuredContent struct {
			Task kanban.Task `json:"task"`
		} `json:"structuredContent"`
	}
	if err = json.Unmarshal(lblCreateEnv.Result, &createdTagged); err != nil {
		t.Fatal(err)
	}
	taggedCode := createdTagged.StructuredContent.Task.Code
	status, body, _ = postMCP(t, client, mcpURL, roKey.PlaintextKey, `{"jsonrpc":"2.0","id":35,"method":"tools/call","params":{"name":"get_kanban_board","arguments":{"label":"security"}}}`)
	lblBoardEnv := decodeRPC(t, status, body)
	if lblBoardEnv.Error != nil || !strings.Contains(string(lblBoardEnv.Result), taggedCode) || strings.Contains(string(lblBoardEnv.Result), `"TASK-1"`) {
		t.Fatalf("get_kanban_board label filter failed: err=%+v result=%s", lblBoardEnv.Error, string(lblBoardEnv.Result))
	}
	status, body, _ = postMCP(t, client, mcpURL, fullKey.PlaintextKey, fmt.Sprintf(`{"jsonrpc":"2.0","id":36,"method":"tools/call","params":{"name":"update_task_progress","arguments":{"taskCode":"%s","status":"READY","title":"Updated Tagged Task","descriptionMd":"Revised description","acceptanceCriteriaMd":"Given updated AC","labels":["backend","urgent"],"idempotencyKey":"lbl-update"}}}`, taggedCode))
	lblUpdEnv := decodeRPC(t, status, body)
	if lblUpdEnv.Error != nil || !strings.Contains(string(lblUpdEnv.Result), `"Updated Tagged Task"`) || !strings.Contains(string(lblUpdEnv.Result), `"Revised description"`) || !strings.Contains(string(lblUpdEnv.Result), `"urgent"`) {
		t.Fatalf("update_task_progress text/labels failed: err=%+v result=%s", lblUpdEnv.Error, string(lblUpdEnv.Result))
	}
}
