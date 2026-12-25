package kanban

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

var supportedMCPProtocolVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

type mcpToolCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

func (s *Service) HandleMCP(ctx context.Context, key *APIKeyView, rawBody []byte) (*JSONRPCResponse, int) {
	var req JSONRPCRequest
	if err := json.Unmarshal(rawBody, &req); err != nil || req.JSONRPC != "2.0" || req.Method == "" {
		return &JSONRPCResponse{
			JSONRPC: "2.0",
			ID:      json.RawMessage("null"),
			Error:   &JSONRPCError{Code: -32600, Message: "Invalid JSON-RPC 2.0 request"},
		}, 400
	}
	trimmedID := bytes.TrimSpace(req.ID)
	if len(trimmedID) == 0 || (strings.HasPrefix(req.Method, "notifications/") && bytes.Equal(trimmedID, []byte("null"))) {
		// JSON-RPC notifications (such as notifications/initialized) produce no response payload.
		return nil, 202
	}

	switch req.Method {
	case "initialize":
		negotiated := supportedMCPProtocolVersions[0]
		var initParams struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if len(req.Params) > 0 && json.Unmarshal(req.Params, &initParams) == nil && slices.Contains(supportedMCPProtocolVersions, initParams.ProtocolVersion) {
			negotiated = initParams.ProtocolVersion
		}
		return &JSONRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": negotiated,
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": "mini-kanban-mcp", "version": "1.0.0"},
				"instructions":    "Workflow wajib: (1) panggil get_project_context atau get_kanban_board, (2) rancang/perbarui spesifikasi dan mockup FigCraft lewat propose_or_update_spec serta upsert_mockup, (3) pecah PRD/SRS menjadi kartu Kanban lewat create_task, (4) klaim tiket dengan claim_and_get_task_capsule (hanya patuhi activeAdrs dan kontrak mockup FigCraft), (5) setelah kode & tes lulus panggil update_task_progress dengan touchedFiles, verificationSummary, dan compliedAdrCodes, (6) gunakan supersede_adr_and_analyze_impact saat keputusan arsitektur berubah.",
			},
		}, 200
	case "ping":
		return &JSONRPCResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}, 200
	case "tools/list":
		return &JSONRPCResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"tools": mcpToolDefinitions()}}, 200
	case "resources/list":
		return &JSONRPCResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"resources": []any{}}}, 200
	case "prompts/list":
		return &JSONRPCResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"prompts": []any{}}}, 200
	case "tools/call":
		var call mcpToolCallParams
		if err := json.Unmarshal(req.Params, &call); err != nil || call.Name == "" {
			return rpcErr(req.ID, -32602, "Invalid tools/call parameters"), 400
		}
		args := bytes.TrimSpace(call.Arguments)
		if len(args) == 0 || bytes.Equal(args, []byte("null")) {
			args = json.RawMessage("{}")
		}
		res, rpcError := s.executeMCPTool(ctx, key, call.Name, args)
		if rpcError != nil {
			return &JSONRPCResponse{JSONRPC: "2.0", ID: req.ID, Error: rpcError}, 200
		}
		textBytes, _ := json.MarshalIndent(res, "", "  ")
		return &JSONRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content":           []map[string]any{{"type": "text", "text": string(textBytes)}},
				"structuredContent": res,
				"isError":           false,
			},
		}, 200
	default:
		// Per MCP Streamable HTTP spec, return HTTP 200 with JSON-RPC -32601 (not HTTP 404).
		return rpcErr(req.ID, -32601, "Method not found: "+req.Method), 200
	}
}

func (s *Service) executeMCPTool(ctx context.Context, key *APIKeyView, name string, rawArgs json.RawMessage) (any, *JSONRPCError) {
	hasScope := func(required string) bool {
		return slices.Contains(key.Scopes, required)
	}
	if len(rawArgs) == 0 {
		rawArgs = json.RawMessage("{}")
	}

	switch name {
	case "get_project_context":
		if !hasScope(ScopeReadSpecs) {
			return nil, &JSONRPCError{Code: -32003, Message: "FORBIDDEN_SCOPE: requires read:specs"}
		}
		wb, err := s.Repo.GetWorkbenchForProject(ctx, key.ProjectID)
		if err != nil {
			return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
		}
		activeADRs := []map[string]any{}
		for _, a := range wb.ADRs {
			if a.Status == "ACCEPTED" {
				activeADRs = append(activeADRs, map[string]any{"code": a.Code, "title": a.Title, "decision": a.DecisionMd})
			}
		}
		counts := map[string]int{}
		for _, t := range wb.Tasks {
			counts[t.Status]++
		}
		membersSummary := make([]map[string]any, 0, len(wb.Members))
		for _, m := range wb.Members {
			membersSummary = append(membersSummary, map[string]any{
				"userId": m.UserID,
				"email":  m.Email,
				"role":   m.MemberRole,
			})
		}
		return map[string]any{
			"project":          wb.Project,
			"members":          membersSummary,
			"activeAdrsOnly":   activeADRs,
			"documentIndex":    len(wb.Documents),
			"requirementCount": len(wb.Requirements),
			"mockupCount":      len(wb.Mockups),
			"taskCounts":       counts,
		}, nil

	case "read_spec_document":
		if !hasScope(ScopeReadSpecs) {
			return nil, &JSONRPCError{Code: -32003, Message: "FORBIDDEN_SCOPE: requires read:specs"}
		}
		var args struct {
			Target string `json:"target"`
		}
		if err := strictDecode(rawArgs, &args); err != nil || strings.TrimSpace(args.Target) == "" {
			return nil, &JSONRPCError{Code: -32602, Message: "target is required (slug, FR-*, ADR-*, or MOCK-*)"}
		}
		wb, err := s.Repo.GetWorkbenchForProject(ctx, key.ProjectID)
		if err != nil {
			return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
		}
		needle := strings.TrimSpace(args.Target)
		for _, d := range wb.Documents {
			if strings.EqualFold(d.Slug, needle) || strings.EqualFold(d.DocType, needle) {
				return map[string]any{"kind": "DOCUMENT", "document": d}, nil
			}
		}
		for _, r := range wb.Requirements {
			if strings.EqualFold(r.Code, needle) {
				return map[string]any{"kind": "REQUIREMENT", "requirement": r}, nil
			}
		}
		for _, a := range wb.ADRs {
			if strings.EqualFold(a.Code, needle) {
				return map[string]any{"kind": "ADR", "adr": a, "isActiveRule": a.Status == "ACCEPTED"}, nil
			}
		}
		for _, mk := range wb.Mockups {
			if strings.EqualFold(mk.Code, needle) {
				return map[string]any{"kind": "MOCKUP", "mockup": mk}, nil
			}
		}
		return nil, &JSONRPCError{Code: -32004, Message: "Spec target not found: " + needle}

	case "propose_or_update_spec":
		if !hasScope(ScopeAgentArchitect) {
			return nil, &JSONRPCError{Code: -32003, Message: "FORBIDDEN_SCOPE: requires agent:architect"}
		}
		var args struct {
			Kind            string      `json:"kind"`
			SlugOrCode      string      `json:"slugOrCode"`
			DocType         string      `json:"docType"`
			Title           string      `json:"title"`
			ContentMd       string      `json:"contentMd"`
			Priority        string      `json:"priority"`
			GherkinAc       string      `json:"gherkinAc"`
			SupersedesAdrID string      `json:"supersedesAdrId"`
			Options         []ADROption `json:"optionsConsidered"`
			DecisionMd      string      `json:"decisionMd"`
			ConsequencesMd  string      `json:"consequencesMd"`
			ExpectedVersion int         `json:"expectedVersion"`
			ChangeSummary   string      `json:"changeSummary"`
			IdempotencyKey  string      `json:"idempotencyKey"`
		}
		if err := strictDecode(rawArgs, &args); err != nil || strings.TrimSpace(args.IdempotencyKey) == "" {
			return nil, &JSONRPCError{Code: -32602, Message: "Invalid arguments or missing idempotencyKey"}
		}
		switch strings.ToUpper(args.Kind) {
		case "DOCUMENT":
			doc, err := s.upsertDocumentForProject(ctx, key.ProjectID, UpsertDocInput{
				DocType: args.DocType, Slug: args.SlugOrCode, Title: args.Title, ContentMd: args.ContentMd,
				ChangeSummary: args.ChangeSummary, ExpectedVersion: args.ExpectedVersion, ActorLabel: key.Name,
			})
			if err != nil {
				return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
			}
			return map[string]any{"status": "UPDATED", "document": doc}, nil
		case "REQUIREMENT":
			reqNode, err := s.upsertRequirementForProject(ctx, key.ProjectID, UpsertRequirementInput{
				Code: args.SlugOrCode, Title: args.Title, Priority: args.Priority, InvariantsMd: args.ContentMd, GherkinAc: args.GherkinAc,
			})
			if err != nil {
				return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
			}
			return map[string]any{"status": "UPDATED", "requirement": reqNode}, nil
		case "ADR":
			adr, err := s.createADRForProject(ctx, key.ProjectID, CreateADRInput{
				Title: args.Title, Status: "PROPOSED", SupersedesAdrID: args.SupersedesAdrID,
				ContextMd: args.ContentMd, OptionsConsidered: args.Options, DecisionMd: args.DecisionMd, ConsequencesMd: args.ConsequencesMd,
			})
			if err != nil {
				return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
			}
			return map[string]any{"status": "PROPOSED", "adr": adr}, nil
		default:
			return nil, &JSONRPCError{Code: -32602, Message: "kind must be DOCUMENT, REQUIREMENT, or ADR"}
		}

	case "upsert_mockup":
		if !hasScope(ScopeAgentArchitect) {
			return nil, &JSONRPCError{Code: -32003, Message: "FORBIDDEN_SCOPE: requires agent:architect"}
		}
		var args struct {
			Code            string            `json:"code"`
			Title           string            `json:"title"`
			AssetKind       string            `json:"assetKind"`
			FigcraftPath    string            `json:"figcraftPath"`
			FigcraftPage    string            `json:"figcraftPage"`
			FigcraftNodeID  string            `json:"figcraftNodeId"`
			ExternalURL     string            `json:"externalUrl"`
			UIStateContract map[string]string `json:"uiStateContract"`
			IdempotencyKey  string            `json:"idempotencyKey"`
		}
		if err := strictDecode(rawArgs, &args); err != nil || strings.TrimSpace(args.IdempotencyKey) == "" {
			return nil, &JSONRPCError{Code: -32602, Message: "Invalid arguments or missing idempotencyKey"}
		}
		mock, err := s.upsertMockupForProject(ctx, key.ProjectID, UpsertMockupInput{
			Code: args.Code, Title: args.Title, AssetKind: args.AssetKind,
			FigcraftPath: args.FigcraftPath, FigcraftPage: args.FigcraftPage, FigcraftNodeID: args.FigcraftNodeID,
			ExternalURL: args.ExternalURL, UIStateContract: args.UIStateContract,
		})
		if err != nil {
			return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
		}
		_ = s.Repo.AppendAudit(ctx, AgentAuditEntry{
			ProjectID: key.ProjectID, APIKeyPrefix: key.KeyPrefix, ActorLabel: key.Name,
			ActionOrTool: "upsert_mockup", EntityCode: mock.Code,
			OutcomeStatus: "UPSERTED", Summary: mock.Title,
		})
		return map[string]any{"status": "UPSERTED", "mockup": mock}, nil

	case "create_task":
		if !hasScope(ScopeAgentImplement) && !hasScope(ScopeAgentArchitect) {
			return nil, &JSONRPCError{Code: -32003, Message: "FORBIDDEN_SCOPE: requires agent:implement or agent:architect"}
		}
		var args struct {
			TaskType             string   `json:"taskType"`
			Title                string   `json:"title"`
			DescriptionMd        string   `json:"descriptionMd"`
			AcceptanceCriteriaMd string   `json:"acceptanceCriteriaMd"`
			Status               string   `json:"status"`
			Priority             string   `json:"priority"`
			AssigneeLabel        string   `json:"assigneeLabel"`
			FrCodes              []string `json:"frCodes"`
			AdrCodes             []string `json:"adrCodes"`
			MockupCodes          []string `json:"mockupCodes"`
			IdempotencyKey       string   `json:"idempotencyKey"`
		}
		if err := strictDecode(rawArgs, &args); err != nil || strings.TrimSpace(args.Title) == "" || strings.TrimSpace(args.IdempotencyKey) == "" {
			return nil, &JSONRPCError{Code: -32602, Message: "Invalid arguments: title and idempotencyKey are required"}
		}
		wb, err := s.Repo.GetWorkbenchForProject(ctx, key.ProjectID)
		if err != nil {
			return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
		}
		created, err := s.createTaskValidated(ctx, wb, CreateTaskInput{
			TaskType: args.TaskType, Title: args.Title, DescriptionMd: args.DescriptionMd,
			AcceptanceCriteriaMd: args.AcceptanceCriteriaMd, Status: args.Status, Priority: args.Priority,
			AssigneeLabel: args.AssigneeLabel,
			FrCodes:       args.FrCodes, AdrCodes: args.AdrCodes, MockupCodes: args.MockupCodes,
		}, key.Name, key.KeyPrefix)
		if err != nil {
			return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
		}
		return map[string]any{"status": "CREATED", "task": created}, nil

	case "supersede_adr_and_analyze_impact":
		if !hasScope(ScopeAgentArchitect) {
			return nil, &JSONRPCError{Code: -32003, Message: "FORBIDDEN_SCOPE: requires agent:architect"}
		}
		var args struct {
			NewAdrCodeOrID string `json:"newAdrCodeOrId"`
			ExecuteApprove bool   `json:"executeApprove"`
			IdempotencyKey string `json:"idempotencyKey"`
		}
		if err := strictDecode(rawArgs, &args); err != nil || strings.TrimSpace(args.NewAdrCodeOrID) == "" {
			return nil, &JSONRPCError{Code: -32602, Message: "newAdrCodeOrId is required"}
		}
		wb, err := s.Repo.GetWorkbenchForProject(ctx, key.ProjectID)
		if err != nil {
			return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
		}
		preview, err := previewImpactFromWorkbench(wb, args.NewAdrCodeOrID)
		if err != nil {
			return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
		}
		if !args.ExecuteApprove || !hasScope(ScopeApproveADR) {
			_ = s.Repo.AppendAudit(ctx, AgentAuditEntry{
				ProjectID: key.ProjectID, APIKeyPrefix: key.KeyPrefix, ActorLabel: key.Name,
				ActionOrTool: "supersede_adr_and_analyze_impact", EntityCode: preview.NewADRCode,
				OutcomeStatus: "HITL_APPROVAL_REQUIRED", Summary: fmt.Sprintf("Previewed blast radius against %s", preview.OldADRCode),
			})
			return map[string]any{
				"status":      "HITL_APPROVAL_REQUIRED",
				"message":     "Ask the human Monarch to approve this ADR supersession in the Web UI (or grant approve:adr scope).",
				"blastRadius": preview,
			}, nil
		}
		if strings.TrimSpace(args.IdempotencyKey) == "" {
			return nil, &JSONRPCError{Code: -32602, Message: "idempotencyKey is required when executeApprove is true"}
		}
		outcome, err := s.Repo.AcceptADRAndApplyImpact(ctx, key.ProjectID, args.NewAdrCodeOrID, "", args.IdempotencyKey, key.Name, key.KeyPrefix)
		if err != nil {
			return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
		}
		return map[string]any{"status": "ACCEPTED_AND_BACKLOG_SPAWNED", "outcome": outcome}, nil

	case "get_kanban_board":
		if !hasScope(ScopeReadTasks) {
			return nil, &JSONRPCError{Code: -32003, Message: "FORBIDDEN_SCOPE: requires read:tasks"}
		}
		var args struct {
			Status   string `json:"status"`
			TaskType string `json:"taskType"`
			Assignee string `json:"assignee"`
		}
		if err := strictDecode(rawArgs, &args); err != nil {
			return nil, &JSONRPCError{Code: -32602, Message: "Invalid filter parameters"}
		}
		wb, err := s.Repo.GetWorkbenchForProject(ctx, key.ProjectID)
		if err != nil {
			return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
		}
		assigneeNeedle := strings.ToLower(strings.TrimSpace(args.Assignee))
		filtered := []Task{}
		for _, t := range wb.Tasks {
			if args.Status != "" && !strings.EqualFold(t.Status, args.Status) {
				continue
			}
			if args.TaskType != "" && !strings.EqualFold(t.TaskType, args.TaskType) {
				continue
			}
			if assigneeNeedle != "" {
				matchLabel := strings.Contains(strings.ToLower(t.AssigneeLabel), assigneeNeedle)
				matchUID := strings.EqualFold(t.AssigneeUserID, assigneeNeedle)
				matchEmail := false
				if t.AssigneeUserID != "" {
					for _, m := range wb.Members {
						if m.UserID == t.AssigneeUserID && strings.Contains(strings.ToLower(m.Email), assigneeNeedle) {
							matchEmail = true
							break
						}
					}
				}
				if !matchLabel && !matchUID && !matchEmail {
					continue
				}
			}
			filtered = append(filtered, t)
		}
		return map[string]any{"projectCode": wb.Project.Code, "wipLimit": wb.Project.WipLimit, "tasks": filtered}, nil

	case "claim_and_get_task_capsule":
		if !hasScope(ScopeAgentImplement) {
			return nil, &JSONRPCError{Code: -32003, Message: "FORBIDDEN_SCOPE: requires agent:implement"}
		}
		var args struct {
			TaskCode       string `json:"taskCode"`
			AgentSessionID string `json:"agentSessionId"`
			IdempotencyKey string `json:"idempotencyKey"`
		}
		if err := strictDecode(rawArgs, &args); err != nil || strings.TrimSpace(args.TaskCode) == "" || strings.TrimSpace(args.IdempotencyKey) == "" {
			return nil, &JSONRPCError{Code: -32602, Message: "taskCode and idempotencyKey are required"}
		}
		agentLabel := strings.TrimSpace(args.AgentSessionID)
		if agentLabel == "" {
			agentLabel = key.Name
		}
		leaseUntil := time.Now().UTC().Add(DefaultLeaseTTL)
		if _, err := s.Repo.ClaimTaskLease(ctx, key.ProjectID, args.TaskCode, agentLabel, key.ID, key.KeyPrefix, leaseUntil); err != nil {
			return nil, &JSONRPCError{Code: -32009, Message: err.Error()}
		}
		wb, err := s.Repo.GetWorkbenchForProject(ctx, key.ProjectID)
		if err != nil {
			return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
		}
		capsule, err := buildCapsuleFromWorkbench(wb, args.TaskCode)
		if err != nil {
			return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
		}
		return capsule, nil

	case "update_task_progress":
		if !hasScope(ScopeAgentImplement) {
			return nil, &JSONRPCError{Code: -32003, Message: "FORBIDDEN_SCOPE: requires agent:implement"}
		}
		var args struct {
			TaskCode            string   `json:"taskCode"`
			Status              string   `json:"status"`
			ExpectedVersion     int      `json:"expectedVersion"`
			BlockedReason       string   `json:"blockedReason"`
			AssigneeLabel       string   `json:"assigneeLabel"`
			TouchedFiles        []string `json:"touchedFiles"`
			VerificationSummary string   `json:"verificationSummary"`
			GitCommitSha        string   `json:"gitCommitSha"`
			CompliedAdrCodes    []string `json:"compliedAdrCodes"`
			IdempotencyKey      string   `json:"idempotencyKey"`
		}
		if err := strictDecode(rawArgs, &args); err != nil || strings.TrimSpace(args.TaskCode) == "" || strings.TrimSpace(args.IdempotencyKey) == "" {
			return nil, &JSONRPCError{Code: -32602, Message: "taskCode, status, and idempotencyKey are required"}
		}
		status := strings.ToUpper(strings.TrimSpace(args.Status))
		if !slices.Contains([]string{"READY", "IN_PROGRESS", "BLOCKED", "IN_REVIEW", "DONE"}, status) {
			return nil, &JSONRPCError{Code: -32602, Message: "Invalid status transition"}
		}
		for _, f := range args.TouchedFiles {
			if err := validateRepoRelativePath(f); err != nil {
				return nil, &JSONRPCError{Code: -32602, Message: err.Error()}
			}
		}
		if status == "IN_REVIEW" || status == "DONE" {
			if len(args.TouchedFiles) == 0 || strings.TrimSpace(args.VerificationSummary) == "" {
				return nil, &JSONRPCError{Code: -32602, Message: "INVALID_IMPLEMENTATION_RECEIPT: touchedFiles and verificationSummary are mandatory for IN_REVIEW/DONE"}
			}
		}
		assigneeUID := ""
		assigneeLbl := strings.TrimSpace(args.AssigneeLabel)
		if assigneeLbl != "" {
			wb, wbErr := s.Repo.GetWorkbenchForProject(ctx, key.ProjectID)
			if wbErr != nil {
				return nil, &JSONRPCError{Code: -32000, Message: wbErr.Error()}
			}
			var rErr error
			assigneeUID, assigneeLbl, rErr = resolveAssignee(wb, "", assigneeLbl)
			if rErr != nil {
				return nil, &JSONRPCError{Code: -32602, Message: rErr.Error()}
			}
		}
		updated, err := s.Repo.TransitionTask(ctx, key.ProjectID, args.TaskCode, TransitionTaskInput{
			Status:              status,
			ExpectedVersion:     args.ExpectedVersion,
			BlockedReason:       args.BlockedReason,
			AssigneeUserID:      assigneeUID,
			AssigneeLabel:       assigneeLbl,
			TouchedFiles:        args.TouchedFiles,
			VerificationSummary: args.VerificationSummary,
			GitCommitSha:        args.GitCommitSha,
			CompliedAdrCodes:    args.CompliedAdrCodes,
			ActorLabel:          key.Name,
			APIKeyPrefix:        key.KeyPrefix,
		})
		if err != nil {
			return nil, &JSONRPCError{Code: -32009, Message: err.Error()}
		}
		return map[string]any{"status": "UPDATED", "task": updated}, nil

	case "sync_git_commits":
		if !hasScope(ScopeAgentImplement) && !hasScope(ScopeAgentArchitect) {
			return nil, &JSONRPCError{Code: -32003, Message: "FORBIDDEN_SCOPE: requires agent:implement or agent:architect"}
		}
		var args struct {
			Commits        []GitCommitInput `json:"commits"`
			IdempotencyKey string           `json:"idempotencyKey"`
		}
		if err := strictDecode(rawArgs, &args); err != nil || strings.TrimSpace(args.IdempotencyKey) == "" {
			return nil, &JSONRPCError{Code: -32602, Message: "Invalid arguments: commits and idempotencyKey are required"}
		}
		res, err := s.SyncGitCommits(ctx, key.ProjectID, args.Commits, key.Name, key.KeyPrefix)
		if err != nil {
			return nil, &JSONRPCError{Code: -32602, Message: err.Error()}
		}
		return res, nil

	case "export_progress_markdown":
		if !hasScope(ScopeReadSpecs) || !hasScope(ScopeReadTasks) {
			return nil, &JSONRPCError{Code: -32003, Message: "FORBIDDEN_SCOPE: requires read:specs and read:tasks"}
		}
		var args struct{}
		if err := strictDecode(rawArgs, &args); err != nil {
			return nil, &JSONRPCError{Code: -32602, Message: "export_progress_markdown accepts no arguments"}
		}
		res, err := s.exportProgressMarkdownForProject(ctx, key.ProjectID)
		if err != nil {
			return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
		}
		return res, nil

	default:
		return nil, &JSONRPCError{Code: -32601, Message: "Unknown MCP tool: " + name}
	}
}

func strictDecode(raw json.RawMessage, dst any) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		trimmed = []byte("{}")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &fields); err != nil {
		return err
	}
	if _, hasMeta := fields["_meta"]; hasMeta {
		delete(fields, "_meta")
		var err error
		trimmed, err = json.Marshal(fields)
		if err != nil {
			return err
		}
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func rpcErr(id json.RawMessage, code int, msg string) *JSONRPCResponse {
	return &JSONRPCResponse{JSONRPC: "2.0", ID: id, Error: &JSONRPCError{Code: code, Message: msg}}
}

func mcpToolDefinitions() []map[string]any {
	// Zero projectId/tenantId args exposed to LLM: project scope is derived strictly from the verified API Key.
	return []map[string]any{
		{
			"name":        "get_project_context",
			"description": "Fetch project summary, Kanban counts, and ONLY ACCEPTED ADRs (filtering out SUPERSEDED ADRs).",
			"annotations": map[string]any{"readOnlyHint": true},
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false},
		},
		{
			"name":        "read_spec_document",
			"description": "Read a specific PRD/SRS document by slug, FR-* requirement node, ADR-* record, or MOCK-* FigCraft UI contract.",
			"annotations": map[string]any{"readOnlyHint": true},
			"inputSchema": map[string]any{
				"type":                 "object",
				"properties":           map[string]any{"target": map[string]any{"type": "string", "description": "Document slug (prd, srs) or node code (FR-AUTH-001, ADR-001, MOCK-001)"}},
				"required":             []string{"target"},
				"additionalProperties": false,
			},
		},
		{
			"name":        "propose_or_update_spec",
			"description": "Update a living PRD/SRS document, upsert an FR-* requirement node, or propose a new ADR-* record.",
			"annotations": map[string]any{"readOnlyHint": false},
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"kind":              map[string]any{"type": "string", "enum": []string{"DOCUMENT", "REQUIREMENT", "ADR"}},
					"slugOrCode":        map[string]any{"type": "string"},
					"docType":           map[string]any{"type": "string", "enum": []string{"PRD", "SRS", "OVERVIEW"}},
					"title":             map[string]any{"type": "string"},
					"contentMd":         map[string]any{"type": "string"},
					"priority":          map[string]any{"type": "string", "enum": []string{"P0", "P1", "P2"}},
					"gherkinAc":         map[string]any{"type": "string"},
					"supersedesAdrId":   map[string]any{"type": "string"},
					"optionsConsidered": map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
					"decisionMd":        map[string]any{"type": "string"},
					"consequencesMd":    map[string]any{"type": "string"},
					"expectedVersion":   map[string]any{"type": "integer"},
					"changeSummary":     map[string]any{"type": "string"},
					"idempotencyKey":    map[string]any{"type": "string"},
				},
				"required":             []string{"kind", "title", "idempotencyKey"},
				"additionalProperties": false,
			},
		},
		{
			"name":        "supersede_adr_and_analyze_impact",
			"description": "Analyze blast radius of a proposed superseding ADR across DONE/IN_PROGRESS tasks and touched files, returning HITL_APPROVAL_REQUIRED preview (or executing refactor backlog spawn when approve:adr scope is granted).",
			"annotations": map[string]any{"readOnlyHint": false},
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"newAdrCodeOrId": map[string]any{"type": "string"},
					"executeApprove": map[string]any{"type": "boolean"},
					"idempotencyKey": map[string]any{"type": "string"},
				},
				"required":             []string{"newAdrCodeOrId"},
				"additionalProperties": false,
			},
		},
		{
			"name":        "get_kanban_board",
			"description": "List Kanban cards in the bound project with optional status, taskType, and assignee filters.",
			"annotations": map[string]any{"readOnlyHint": true},
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"status":   map[string]any{"type": "string"},
					"taskType": map[string]any{"type": "string"},
					"assignee": map[string]any{"type": "string"},
				},
				"additionalProperties": false,
			},
		},
		{
			"name":        "claim_and_get_task_capsule",
			"description": "Atomically claim a 30-minute execution lease on a Kanban task and receive its Compiled Execution Capsule (Gherkin AC, active ACCEPTED ADRs only, and local FigCraft mockup contract).",
			"annotations": map[string]any{"readOnlyHint": false},
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"taskCode":       map[string]any{"type": "string"},
					"agentSessionId": map[string]any{"type": "string"},
					"idempotencyKey": map[string]any{"type": "string"},
				},
				"required":             []string{"taskCode", "idempotencyKey"},
				"additionalProperties": false,
			},
		},
		{
			"name":        "upsert_mockup",
			"description": "Create or update a local FigCraft mockup contract (MOCK-001) and its UI state contract without uploading binary blobs.",
			"annotations": map[string]any{"readOnlyHint": false},
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"code":            map[string]any{"type": "string", "description": "Mockup identifier matching MOCK-001"},
					"title":           map[string]any{"type": "string"},
					"assetKind":       map[string]any{"type": "string", "enum": []string{"FIGCRAFT_LOCAL", "FIGCRAFT_SNAPSHOT_DB", "EXTERNAL_FIGMA"}},
					"figcraftPath":    map[string]any{"type": "string"},
					"figcraftPage":    map[string]any{"type": "string"},
					"figcraftNodeId":  map[string]any{"type": "string"},
					"externalUrl":     map[string]any{"type": "string"},
					"uiStateContract": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}},
					"idempotencyKey":  map[string]any{"type": "string"},
				},
				"required":             []string{"code", "title", "idempotencyKey"},
				"additionalProperties": false,
			},
		},
		{
			"name":        "create_task",
			"description": "Create a new Kanban card (BACKLOG or READY) linked to FR-*, active ADR-*, and MOCK-* codes. Enforces Definition of Ready and blocks binding to SUPERSEDED ADRs.",
			"annotations": map[string]any{"readOnlyHint": false},
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"taskType":             map[string]any{"type": "string", "enum": []string{"FEATURE", "BUG", "REFACTOR", "DESIGN", "CHORE"}},
					"title":                map[string]any{"type": "string"},
					"descriptionMd":        map[string]any{"type": "string"},
					"acceptanceCriteriaMd": map[string]any{"type": "string"},
					"status":               map[string]any{"type": "string", "enum": []string{"BACKLOG", "READY"}},
					"priority":             map[string]any{"type": "string", "enum": []string{"P0", "P1", "P2"}},
					"assigneeLabel":        map[string]any{"type": "string"},
					"frCodes":              map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"adrCodes":             map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"mockupCodes":          map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"idempotencyKey":       map[string]any{"type": "string"},
				},
				"required":             []string{"title", "idempotencyKey"},
				"additionalProperties": false,
			},
		},
		{
			"name":        "update_task_progress",
			"description": "Transition task status (IN_PROGRESS, BLOCKED, IN_REVIEW, DONE) and record mandatory Implementation Receipt (touchedFiles, verificationSummary, gitCommitSha, compliedAdrCodes).",
			"annotations": map[string]any{"readOnlyHint": false},
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"taskCode":            map[string]any{"type": "string"},
					"status":              map[string]any{"type": "string", "enum": []string{"READY", "IN_PROGRESS", "BLOCKED", "IN_REVIEW", "DONE"}},
					"expectedVersion":     map[string]any{"type": "integer"},
					"blockedReason":       map[string]any{"type": "string"},
					"assigneeLabel":       map[string]any{"type": "string"},
					"touchedFiles":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"verificationSummary": map[string]any{"type": "string"},
					"gitCommitSha":        map[string]any{"type": "string"},
					"compliedAdrCodes":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"idempotencyKey":      map[string]any{"type": "string"},
				},
				"required":             []string{"taskCode", "status", "idempotencyKey"},
				"additionalProperties": false,
			},
		},
		{
			"name":        "sync_git_commits",
			"description": "Idempotently sync up to 50 Git commits mentioning TASK-* codes, updating touched files and reporting ADR compliance alerts for outdated files.",
			"annotations": map[string]any{"readOnlyHint": false},
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"commits": map[string]any{
						"type":     "array",
						"minItems": 1,
						"maxItems": 50,
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"sha":          map[string]any{"type": "string"},
								"author":       map[string]any{"type": "string"},
								"message":      map[string]any{"type": "string"},
								"changedFiles": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
							},
							"required":             []string{"sha", "message"},
							"additionalProperties": false,
						},
					},
					"idempotencyKey": map[string]any{"type": "string"},
				},
				"required":             []string{"commits", "idempotencyKey"},
				"additionalProperties": false,
			},
		},
		{
			"name":        "export_progress_markdown",
			"description": "Generate a secret-free PROGRESS.md Markdown snapshot summarizing Kanban status counts, members, active ACCEPTED ADRs, and task rows.",
			"annotations": map[string]any{"readOnlyHint": true},
			"inputSchema": map[string]any{
				"type":                 "object",
				"properties":           map[string]any{},
				"additionalProperties": false,
			},
		},
	}
}
