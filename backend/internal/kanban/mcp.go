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
				"instructions":    "Workflow wajib (1 shared hub, isolasi per proyek lewat API key): (1) panggil get_project_context (cek projectSettings.figcraftDir & defaultDodTemplate) atau get_kanban_board, (2) rancang/perbarui spesifikasi, ERD, API contract, dan mockup FigCraft milik proyek ini lewat propose_or_update_spec, upsert_erd_entity, upsert_api_contract, serta upsert_mockup, (3) pecah PRD/SRS menjadi kartu Kanban lewat create_task (otomatis mewarisi defaultDodTemplate proyek), (4) klaim tiket dengan claim_and_get_task_capsule (hanya patuhi activeAdrs dan kontrak mockup FigCraft), (5) setelah kode, tes, & sinkronisasi FigCraft UI selesai panggil update_task_progress dengan touchedFiles, verificationSummary, dan compliedAdrCodes, (6) gunakan update_project_settings untuk menyelaraskan konfigurasi khusus proyek dan supersede_adr_and_analyze_impact saat keputusan arsitektur berubah.",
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
			"project": wb.Project,
			"projectSettings": map[string]any{
				"wipLimit":            wb.Project.WipLimit,
				"figcraftDir":         wb.Project.FigcraftDir,
				"requireFigcraftOnUi": wb.Project.RequireFigcraftOnUI,
				"repoUrl":             wb.Project.RepoURL,
				"defaultBranch":       wb.Project.DefaultBranch,
				"defaultDodTemplate":  wb.Project.DefaultDodTemplate,
				"leaseTtlMinutes":     wb.Project.LeaseTTLMinutes,
				"customLabels":        wb.Project.CustomLabels,
				"policyProfile":       wb.Project.PolicyProfile,
				"batchPolicy":         wb.Project.BatchPolicy,
			},
			"members":          membersSummary,
			"activeAdrsOnly":   activeADRs,
			"approvals":        wb.Approvals,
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
		for _, e := range wb.ERDEntities {
			if strings.EqualFold(e.Code, needle) || strings.EqualFold(e.TableName, needle) {
				return map[string]any{"kind": "ERD_ENTITY", "entity": e, "mermaid": buildMermaidERD([]ERDEntity{e})}, nil
			}
		}
		for _, a := range wb.APIContracts {
			if strings.EqualFold(a.Code, needle) {
				return map[string]any{"kind": "API_CONTRACT", "contract": a}, nil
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
			TaskType             string          `json:"taskType"`
			Title                string          `json:"title"`
			DescriptionMd        string          `json:"descriptionMd"`
			AcceptanceCriteriaMd string          `json:"acceptanceCriteriaMd"`
			Status               string          `json:"status"`
			Priority             string          `json:"priority"`
			AssigneeLabel        string          `json:"assigneeLabel"`
			EpicCode             string          `json:"epicCode"`
			SprintCode           string          `json:"sprintCode"`
			StoryPoints          int             `json:"storyPoints"`
			DependsOnCodes       []string        `json:"dependsOnCodes"`
			ErdCodes             []string        `json:"erdCodes"`
			ApiCodes             []string        `json:"apiCodes"`
			DodChecklist         []ChecklistItem `json:"dodChecklist"`
			FrCodes              []string        `json:"frCodes"`
			AdrCodes             []string        `json:"adrCodes"`
			MockupCodes          []string        `json:"mockupCodes"`
			Labels               []string        `json:"labels"`
			IdempotencyKey       string          `json:"idempotencyKey"`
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
			EpicCode:      args.EpicCode, SprintCode: args.SprintCode, StoryPoints: args.StoryPoints,
			DependsOnCodes: args.DependsOnCodes, ErdCodes: args.ErdCodes, ApiCodes: args.ApiCodes, DodChecklist: args.DodChecklist,
			FrCodes: args.FrCodes, AdrCodes: args.AdrCodes, MockupCodes: args.MockupCodes, Labels: args.Labels,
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
			Status     string `json:"status"`
			TaskType   string `json:"taskType"`
			Assignee   string `json:"assignee"`
			SprintCode string `json:"sprintCode"`
			EpicCode   string `json:"epicCode"`
			Label      string `json:"label"`
		}
		if err := strictDecode(rawArgs, &args); err != nil {
			return nil, &JSONRPCError{Code: -32602, Message: "Invalid filter parameters"}
		}
		wb, err := s.Repo.GetWorkbenchForProject(ctx, key.ProjectID)
		if err != nil {
			return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
		}
		assigneeNeedle := strings.ToLower(strings.TrimSpace(args.Assignee))
		labelNeedle := strings.ToLower(strings.TrimSpace(args.Label))
		filtered := []Task{}
		for _, t := range wb.Tasks {
			if args.Status != "" && !strings.EqualFold(t.Status, args.Status) {
				continue
			}
			if args.TaskType != "" && !strings.EqualFold(t.TaskType, args.TaskType) {
				continue
			}
			if args.SprintCode != "" && !strings.EqualFold(t.SprintCode, args.SprintCode) {
				continue
			}
			if args.EpicCode != "" && !strings.EqualFold(t.EpicCode, args.EpicCode) {
				continue
			}
			if labelNeedle != "" {
				foundLabel := false
				for _, lbl := range t.Labels {
					if strings.EqualFold(strings.TrimSpace(lbl), labelNeedle) {
						foundLabel = true
						break
					}
				}
				if !foundLabel {
					continue
				}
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
		return map[string]any{
			"projectCode":    wb.Project.Code,
			"wipLimit":       wb.Project.WipLimit,
			"orderVersion":   wb.Project.OrderVersion,
			"activeWipCount": wb.Metrics.ActiveWipCount,
			"inFlowWipCount": wb.Metrics.InFlowWipCount,
			"tasks":          filtered,
		}, nil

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
		preWb, err := s.Repo.GetWorkbenchForProject(ctx, key.ProjectID)
		if err != nil {
			return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
		}
		leaseTTL := DefaultLeaseTTL
		if preWb.Project.LeaseTTLMinutes >= 5 && preWb.Project.LeaseTTLMinutes <= 240 {
			leaseTTL = time.Duration(preWb.Project.LeaseTTLMinutes) * time.Minute
		}
		leaseUntil := time.Now().UTC().Add(leaseTTL)
		upperTask := strings.ToUpper(strings.TrimSpace(args.TaskCode))
		for _, t := range preWb.Tasks {
			if t.Code == upperTask || t.ID == args.TaskCode {
				if unmet := unmetDependencies(preWb.Tasks, t.DependsOnCodes); len(unmet) > 0 {
					return nil, &JSONRPCError{Code: -32009, Message: "BLOCKED_BY_DEPENDENCIES: complete " + strings.Join(unmet, ", ") + " first"}
				}
				break
			}
		}
		if _, err := s.Repo.ClaimTaskLease(ctx, key.ProjectID, args.TaskCode, agentLabel, key.ID, key.KeyPrefix, leaseUntil); err != nil {
			return nil, &JSONRPCError{Code: -32009, Message: err.Error()}
		}
		s.publish(key.ProjectID, "task.claimed", upperTask, agentLabel)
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
			TaskCode             string           `json:"taskCode"`
			Status               string           `json:"status"`
			ExpectedVersion      int              `json:"expectedVersion"`
			ExpectedOrderVersion int64            `json:"expectedOrderVersion"`
			Placement            *TaskPlacement   `json:"placement"`
			TransitionReason     string           `json:"transitionReason"`
			ReleaseLease         bool             `json:"releaseLease"`
			BlockedReason        string           `json:"blockedReason"`
			TaskType             *string          `json:"taskType"`
			Priority             *string          `json:"priority"`
			Title                *string          `json:"title"`
			DescriptionMd        *string          `json:"descriptionMd"`
			AcceptanceCriteriaMd *string          `json:"acceptanceCriteriaMd"`
			Labels               *[]string        `json:"labels"`
			AssigneeLabel        string           `json:"assigneeLabel"`
			ClearAssignee        bool             `json:"clearAssignee"`
			ReviewerLabel        *string          `json:"reviewerLabel"`
			EpicCode             *string          `json:"epicCode"`
			SprintCode           *string          `json:"sprintCode"`
			StoryPoints          *int             `json:"storyPoints"`
			DependsOnCodes       *[]string        `json:"dependsOnCodes"`
			FrCodes              *[]string        `json:"frCodes"`
			AdrCodes             *[]string        `json:"adrCodes"`
			MockupCodes          *[]string        `json:"mockupCodes"`
			ErdCodes             *[]string        `json:"erdCodes"`
			ApiCodes             *[]string        `json:"apiCodes"`
			DodChecklist         *[]ChecklistItem `json:"dodChecklist"`
			TouchedFiles         []string         `json:"touchedFiles"`
			VerificationSummary  string           `json:"verificationSummary"`
			GitCommitSha         string           `json:"gitCommitSha"`
			CompliedAdrCodes     []string         `json:"compliedAdrCodes"`
			IdempotencyKey       string           `json:"idempotencyKey"`
		}
		if err := strictDecode(rawArgs, &args); err != nil || strings.TrimSpace(args.TaskCode) == "" || strings.TrimSpace(args.IdempotencyKey) == "" {
			return nil, &JSONRPCError{Code: -32602, Message: "taskCode, status, and idempotencyKey are required"}
		}
		status := strings.ToUpper(strings.TrimSpace(args.Status))
		if !slices.Contains([]string{"BACKLOG", "READY", "IN_PROGRESS", "BLOCKED", "IN_REVIEW", "DONE", "CANCELLED"}, status) {
			return nil, &JSONRPCError{Code: -32602, Message: "Invalid target status"}
		}
		wb, wbErr := s.Repo.GetWorkbenchForProject(ctx, key.ProjectID)
		if wbErr != nil {
			return nil, &JSONRPCError{Code: -32000, Message: wbErr.Error()}
		}
		assigneeUID := ""
		assigneeLbl := strings.TrimSpace(args.AssigneeLabel)
		if !args.ClearAssignee && assigneeLbl != "" {
			var rErr error
			assigneeUID, assigneeLbl, rErr = resolveAssignee(wb, "", assigneeLbl)
			if rErr != nil {
				return nil, &JSONRPCError{Code: -32602, Message: rErr.Error()}
			}
		}
		ti := TransitionTaskInput{
			Status:               status,
			ExpectedVersion:      args.ExpectedVersion,
			ExpectedOrderVersion: args.ExpectedOrderVersion,
			Placement:            args.Placement,
			IdempotencyKey:       args.IdempotencyKey,
			TransitionReason:     args.TransitionReason,
			ReleaseLease:         args.ReleaseLease,
			BlockedReason:        args.BlockedReason,
			AssigneeUserID:       assigneeUID,
			AssigneeLabel:        assigneeLbl,
			ClearAssignee:        args.ClearAssignee,
			TouchedFiles:         args.TouchedFiles,
			VerificationSummary:  args.VerificationSummary,
			GitCommitSha:         args.GitCommitSha,
			CompliedAdrCodes:     args.CompliedAdrCodes,
			ActorLabel:           key.Name,
			ActorScope:           "key:" + key.KeyPrefix,
			APIKeyID:             key.ID,
			APIKeyPrefix:         key.KeyPrefix,
		}
		if args.TaskType != nil {
			ti.TaskType = *args.TaskType
			ti.UpdateTaskType = true
		}
		if args.Priority != nil {
			ti.Priority = *args.Priority
			ti.UpdatePriority = true
		}
		if args.Title != nil {
			ti.Title = *args.Title
			ti.UpdateTitle = true
		}
		if args.DescriptionMd != nil {
			ti.DescriptionMd = *args.DescriptionMd
			ti.UpdateDescriptionMd = true
		}
		if args.AcceptanceCriteriaMd != nil {
			ti.AcceptanceCriteriaMd = *args.AcceptanceCriteriaMd
			ti.UpdateAcceptanceCriteriaMd = true
		}
		if args.Labels != nil {
			ti.Labels = *args.Labels
			ti.UpdateLabels = true
		}
		if args.ReviewerLabel != nil {
			ti.ReviewerLabel = *args.ReviewerLabel
			ti.UpdateReviewerLabel = true
		}
		if args.EpicCode != nil {
			ti.EpicCode = *args.EpicCode
			ti.UpdateEpicCode = true
		}
		if args.SprintCode != nil {
			ti.SprintCode = *args.SprintCode
			ti.UpdateSprintCode = true
		}
		if args.StoryPoints != nil {
			ti.StoryPoints = *args.StoryPoints
			ti.UpdateStoryPoints = true
		}
		if args.DependsOnCodes != nil {
			ti.DependsOnCodes = *args.DependsOnCodes
			ti.UpdateDependsOn = true
		}
		if args.FrCodes != nil {
			ti.FrCodes = *args.FrCodes
			ti.UpdateFrCodes = true
		}
		if args.AdrCodes != nil {
			ti.AdrCodes = *args.AdrCodes
			ti.UpdateAdrCodes = true
		}
		if args.MockupCodes != nil {
			ti.MockupCodes = *args.MockupCodes
			ti.UpdateMockupCodes = true
		}
		if args.ErdCodes != nil {
			ti.ErdCodes = *args.ErdCodes
			ti.UpdateErdCodes = true
		}
		if args.ApiCodes != nil {
			ti.ApiCodes = *args.ApiCodes
			ti.UpdateApiCodes = true
		}
		if args.DodChecklist != nil {
			ti.DodChecklist = *args.DodChecklist
			ti.UpdateDodChecklist = true
		}
		updated, err := s.transitionTaskValidated(ctx, wb, args.TaskCode, ti)
		if err != nil {
			return nil, &JSONRPCError{Code: -32009, Message: err.Error()}
		}
		afterWb, _ := s.Repo.GetWorkbenchForProject(ctx, key.ProjectID)
		return map[string]any{"status": "UPDATED", "orderVersion": afterWb.Project.OrderVersion, "task": updated}, nil

	case "add_task_comment":
		if !hasScope(ScopeAgentImplement) && !hasScope(ScopeAgentArchitect) {
			return nil, &JSONRPCError{Code: -32003, Message: "FORBIDDEN_SCOPE: requires agent:implement or agent:architect"}
		}
		var args struct {
			TaskCode       string `json:"taskCode"`
			BodyMd         string `json:"bodyMd"`
			Kind           string `json:"kind"`
			IdempotencyKey string `json:"idempotencyKey"`
		}
		if err := strictDecode(rawArgs, &args); err != nil || strings.TrimSpace(args.TaskCode) == "" || strings.TrimSpace(args.BodyMd) == "" || strings.TrimSpace(args.IdempotencyKey) == "" {
			return nil, &JSONRPCError{Code: -32602, Message: "taskCode, bodyMd, and idempotencyKey are required"}
		}
		comment, err := s.addTaskCommentForProject(ctx, key.ProjectID, args.TaskCode, AddTaskCommentInput{
			AuthorLabel:  key.Name,
			Kind:         args.Kind,
			BodyMd:       args.BodyMd,
			APIKeyPrefix: key.KeyPrefix,
		})
		if err != nil {
			return nil, &JSONRPCError{Code: -32009, Message: err.Error()}
		}
		return map[string]any{"status": "COMMENTED", "comment": comment}, nil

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

	case "upsert_erd_entity":
		if !hasScope(ScopeAgentArchitect) {
			return nil, &JSONRPCError{Code: -32003, Message: "FORBIDDEN_SCOPE: requires agent:architect"}
		}
		var args struct {
			Code           string        `json:"code"`
			TableName      string        `json:"tableName"`
			DescriptionMd  string        `json:"descriptionMd"`
			RLSEnabled     bool          `json:"rlsEnabled"`
			Columns        []ERDColumn   `json:"columns"`
			Indexes        []ERDIndex    `json:"indexes"`
			Relations      []ERDRelation `json:"relations"`
			PosX           int           `json:"posX"`
			PosY           int           `json:"posY"`
			IdempotencyKey string        `json:"idempotencyKey"`
		}
		if err := strictDecode(rawArgs, &args); err != nil || strings.TrimSpace(args.IdempotencyKey) == "" {
			return nil, &JSONRPCError{Code: -32602, Message: "Invalid arguments or missing idempotencyKey"}
		}
		ent, err := s.upsertERDEntityForProject(ctx, key.ProjectID, UpsertERDEntityInput{
			Code: args.Code, TableName: args.TableName, DescriptionMd: args.DescriptionMd,
			RLSEnabled: args.RLSEnabled, Columns: args.Columns, Indexes: args.Indexes,
			Relations: args.Relations, PosX: args.PosX, PosY: args.PosY,
		})
		if err != nil {
			return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
		}
		return map[string]any{"status": "UPSERTED", "entity": ent, "mermaid": buildMermaidERD([]ERDEntity{ent})}, nil

	case "upsert_api_contract":
		if !hasScope(ScopeAgentArchitect) {
			return nil, &JSONRPCError{Code: -32003, Message: "FORBIDDEN_SCOPE: requires agent:architect"}
		}
		var args struct {
			Code             string   `json:"code"`
			Method           string   `json:"method"`
			Path             string   `json:"path"`
			Summary          string   `json:"summary"`
			AuthPolicy       string   `json:"authPolicy"`
			RequestSchemaMd  string   `json:"requestSchemaMd"`
			ResponseSchemaMd string   `json:"responseSchemaMd"`
			ErrorCodes       []int    `json:"errorCodes"`
			FrCodes          []string `json:"frCodes"`
			ErdCodes         []string `json:"erdCodes"`
			IdempotencyKey   string   `json:"idempotencyKey"`
		}
		if err := strictDecode(rawArgs, &args); err != nil || strings.TrimSpace(args.IdempotencyKey) == "" {
			return nil, &JSONRPCError{Code: -32602, Message: "Invalid arguments or missing idempotencyKey"}
		}
		contract, err := s.upsertAPIContractForProject(ctx, key.ProjectID, UpsertAPIContractInput{
			Code: args.Code, Method: args.Method, Path: args.Path, Summary: args.Summary,
			AuthPolicy: args.AuthPolicy, RequestSchemaMd: args.RequestSchemaMd, ResponseSchemaMd: args.ResponseSchemaMd,
			ErrorCodes: args.ErrorCodes, FrCodes: args.FrCodes, ErdCodes: args.ErdCodes,
		})
		if err != nil {
			return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
		}
		return map[string]any{"status": "UPSERTED", "contract": contract}, nil

	case "manage_scrum_planning":
		if !hasScope(ScopeAgentArchitect) && !hasScope(ScopeAgentImplement) {
			return nil, &JSONRPCError{Code: -32003, Message: "FORBIDDEN_SCOPE: requires agent:architect or agent:implement"}
		}
		var args struct {
			Kind           string   `json:"kind"`
			Code           string   `json:"code"`
			Title          string   `json:"title"`
			DescriptionMd  string   `json:"descriptionMd"`
			Status         string   `json:"status"`
			Priority       string   `json:"priority"`
			StartDate      string   `json:"startDate"`
			EndDate        string   `json:"endDate"`
			CapacityPoints int      `json:"capacityPoints"`
			RetroSummaryMd string   `json:"retroSummaryMd"`
			RetroActions   []string `json:"retroActions"`
			IdempotencyKey string   `json:"idempotencyKey"`
		}
		if err := strictDecode(rawArgs, &args); err != nil || strings.TrimSpace(args.IdempotencyKey) == "" {
			return nil, &JSONRPCError{Code: -32602, Message: "Invalid arguments or missing idempotencyKey"}
		}
		switch strings.ToUpper(strings.TrimSpace(args.Kind)) {
		case "EPIC":
			ep, err := s.upsertEpicForProject(ctx, key.ProjectID, UpsertEpicInput{
				Code: args.Code, Title: args.Title, DescriptionMd: args.DescriptionMd, Status: args.Status, Priority: args.Priority,
			})
			if err != nil {
				return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
			}
			return map[string]any{"status": "UPSERTED", "epic": ep}, nil
		case "SPRINT":
			sp, err := s.upsertSprintForProject(ctx, key.ProjectID, UpsertSprintInput{
				Code: args.Code, Name: args.Title, GoalMd: args.DescriptionMd, Status: args.Status,
				StartDate: args.StartDate, EndDate: args.EndDate, CapacityPoints: args.CapacityPoints,
				RetroSummaryMd: args.RetroSummaryMd, RetroActions: args.RetroActions,
			})
			if err != nil {
				return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
			}
			return map[string]any{"status": "UPSERTED", "sprint": sp}, nil
		default:
			return nil, &JSONRPCError{Code: -32602, Message: "kind must be EPIC or SPRINT"}
		}

	case "get_traceability_and_metrics":
		if !hasScope(ScopeReadSpecs) || !hasScope(ScopeReadTasks) {
			return nil, &JSONRPCError{Code: -32003, Message: "FORBIDDEN_SCOPE: requires read:specs and read:tasks"}
		}
		var args struct{}
		if err := strictDecode(rawArgs, &args); err != nil {
			return nil, &JSONRPCError{Code: -32602, Message: "get_traceability_and_metrics accepts no arguments"}
		}
		wb, err := s.Repo.GetWorkbenchForProject(ctx, key.ProjectID)
		if err != nil {
			return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
		}
		return map[string]any{
			"metrics":    wb.Metrics,
			"rtm":        wb.RTM,
			"mermaidErd": buildMermaidERD(wb.ERDEntities),
		}, nil

	case "update_project_settings":
		if !hasScope(ScopeAgentArchitect) {
			return nil, &JSONRPCError{Code: -32003, Message: "FORBIDDEN_SCOPE: requires agent:architect"}
		}
		var args struct {
			Name                *string      `json:"name"`
			Description         *string      `json:"description"`
			WipLimit            *int         `json:"wipLimit"`
			FigcraftDir         *string      `json:"figcraftDir"`
			RequireFigcraftOnUI *bool        `json:"requireFigcraftOnUi"`
			RepoURL             *string      `json:"repoUrl"`
			DefaultBranch       *string      `json:"defaultBranch"`
			DefaultDodTemplate  *[]string    `json:"defaultDodTemplate"`
			LeaseTTLMinutes     *int         `json:"leaseTtlMinutes"`
			CustomLabels        *[]string    `json:"customLabels"`
			PolicyProfile       *string      `json:"policyProfile"`
			BatchPolicy         *BatchPolicy `json:"batchPolicy"`
			IdempotencyKey      string       `json:"idempotencyKey"`
		}
		if err := strictDecode(rawArgs, &args); err != nil || strings.TrimSpace(args.IdempotencyKey) == "" {
			return nil, &JSONRPCError{Code: -32602, Message: "Invalid arguments or missing idempotencyKey"}
		}
		in := UpdateProjectSettingsInput{ActorLabel: key.Name, APIKeyPrefix: key.KeyPrefix}
		if args.Name != nil {
			in.Name = *args.Name
			in.UpdateName = true
		}
		if args.Description != nil {
			in.Description = *args.Description
			in.UpdateDescription = true
		}
		if args.WipLimit != nil {
			in.WipLimit = *args.WipLimit
			in.UpdateWipLimit = true
		}
		if args.FigcraftDir != nil {
			in.FigcraftDir = *args.FigcraftDir
			in.UpdateFigcraftDir = true
		}
		if args.RequireFigcraftOnUI != nil {
			in.RequireFigcraftOnUI = *args.RequireFigcraftOnUI
			in.UpdateRequireFigcraftOnUI = true
		}
		if args.RepoURL != nil {
			in.RepoURL = *args.RepoURL
			in.UpdateRepoURL = true
		}
		if args.DefaultBranch != nil {
			in.DefaultBranch = *args.DefaultBranch
			in.UpdateDefaultBranch = true
		}
		if args.DefaultDodTemplate != nil {
			in.DefaultDodTemplate = *args.DefaultDodTemplate
			in.UpdateDefaultDodTemplate = true
		}
		if args.LeaseTTLMinutes != nil {
			in.LeaseTTLMinutes = *args.LeaseTTLMinutes
			in.UpdateLeaseTTLMinutes = true
		}
		if args.CustomLabels != nil {
			in.CustomLabels = *args.CustomLabels
			in.UpdateCustomLabels = true
		}
		if args.PolicyProfile != nil {
			in.PolicyProfile = *args.PolicyProfile
			in.UpdatePolicyProfile = true
		}
		if args.BatchPolicy != nil {
			in.BatchPolicy = args.BatchPolicy
			in.UpdateBatchPolicy = true
		}
		updated, err := s.updateProjectSettingsForProject(ctx, key.ProjectID, in)
		if err != nil {
			return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
		}
		return map[string]any{"status": "UPDATED", "project": updated}, nil

	case "migrate_design_links":
		if !hasScope(ScopeAgentArchitect) {
			return nil, &JSONRPCError{Code: -32003, Message: "FORBIDDEN_SCOPE: requires agent:architect"}
		}
		var args struct {
			DryRun                 bool              `json:"dryRun"`
			OldFigcraftPath        string            `json:"oldFigcraftPath"`
			NewFigcraftPath        string            `json:"newFigcraftPath"`
			NodeMappings           map[string]string `json:"nodeMappings"`
			ExpectedMockupVersions map[string]int    `json:"expectedMockupVersions"`
			ExpectedTaskVersions   map[string]int    `json:"expectedTaskVersions"`
			IdempotencyKey         string            `json:"idempotencyKey"`
		}
		if err := strictDecode(rawArgs, &args); err != nil || strings.TrimSpace(args.IdempotencyKey) == "" {
			return nil, &JSONRPCError{Code: -32602, Message: "Invalid arguments or missing idempotencyKey"}
		}
		res, err := s.migrateDesignLinksForProject(ctx, key.ProjectID, MigrateDesignLinksInput{
			DryRun:                 args.DryRun,
			OldFigcraftPath:        args.OldFigcraftPath,
			NewFigcraftPath:        args.NewFigcraftPath,
			NodeMappings:           args.NodeMappings,
			ExpectedMockupVersions: args.ExpectedMockupVersions,
			ExpectedTaskVersions:   args.ExpectedTaskVersions,
			ActorLabel:             key.Name,
			APIKeyPrefix:           key.KeyPrefix,
		})
		if err != nil {
			return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
		}
		return res, nil

	case "validate_batch_plan":
		if !hasScope(ScopeReadTasks) {
			return nil, &JSONRPCError{Code: -32003, Message: "FORBIDDEN_SCOPE: requires read:tasks"}
		}
		var args struct {
			TaskCodes []string `json:"taskCodes"`
		}
		if err := strictDecode(rawArgs, &args); err != nil {
			return nil, &JSONRPCError{Code: -32602, Message: "Invalid taskCodes arguments"}
		}
		res, err := s.validateBatchPlanForProject(ctx, key.ProjectID, args.TaskCodes)
		if err != nil {
			return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
		}
		return res, nil

	case "bulk_edit_tasks":
		if !hasScope(ScopeAgentImplement) && !hasScope(ScopeAgentArchitect) {
			return nil, &JSONRPCError{Code: -32003, Message: "FORBIDDEN_SCOPE: requires agent:implement or agent:architect"}
		}
		var args struct {
			DryRun         bool               `json:"dryRun"`
			Mode           string             `json:"mode"`
			Items          []BulkTaskEditItem `json:"items"`
			IdempotencyKey string             `json:"idempotencyKey"`
		}
		if err := strictDecode(rawArgs, &args); err != nil || strings.TrimSpace(args.IdempotencyKey) == "" {
			return nil, &JSONRPCError{Code: -32602, Message: "Invalid arguments or missing idempotencyKey"}
		}
		res, err := s.bulkEditTasksForProject(ctx, key.ProjectID, BulkEditTasksInput{
			DryRun:       args.DryRun,
			Mode:         args.Mode,
			Items:        args.Items,
			ActorLabel:   key.Name,
			APIKeyPrefix: key.KeyPrefix,
		})
		if err != nil {
			return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
		}
		return res, nil

	case "export_project_config":
		if !hasScope(ScopeReadSpecs) {
			return nil, &JSONRPCError{Code: -32003, Message: "FORBIDDEN_SCOPE: requires read:specs"}
		}
		var args struct{}
		if err := strictDecode(rawArgs, &args); err != nil {
			return nil, &JSONRPCError{Code: -32602, Message: "export_project_config accepts no arguments"}
		}
		snap, err := s.exportProjectConfigForProject(ctx, key.ProjectID)
		if err != nil {
			return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
		}
		return snap, nil

	case "update_column_config":
		if !hasScope(ScopeAgentArchitect) {
			return nil, &JSONRPCError{Code: -32003, Message: "FORBIDDEN_SCOPE: requires agent:architect"}
		}
		var args struct {
			Columns        []ColumnConfigItem `json:"columns"`
			StatusMapping  map[string]string  `json:"statusMapping"`
			IdempotencyKey string             `json:"idempotencyKey"`
		}
		if err := strictDecode(rawArgs, &args); err != nil || strings.TrimSpace(args.IdempotencyKey) == "" {
			return nil, &JSONRPCError{Code: -32602, Message: "Invalid arguments or missing idempotencyKey"}
		}
		res, err := s.updateColumnConfigForProject(ctx, key.ProjectID, UpdateColumnConfigInput{
			Columns:       args.Columns,
			StatusMapping: args.StatusMapping,
			ActorLabel:    key.Name,
			APIKeyPrefix:  key.KeyPrefix,
		})
		if err != nil {
			return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
		}
		return res, nil

	case "manage_automation_rules":
		if !hasScope(ScopeAgentArchitect) {
			return nil, &JSONRPCError{Code: -32003, Message: "FORBIDDEN_SCOPE: requires agent:architect"}
		}
		var args struct {
			Action         string              `json:"action"`
			RuleID         string              `json:"ruleId"`
			Name           string              `json:"name"`
			Enabled        *bool               `json:"enabled"`
			TriggerEvent   string              `json:"triggerEvent"`
			Condition      AutomationCondition `json:"condition"`
			RuleAction     AutomationAction    `json:"ruleAction"`
			TaskCode       string              `json:"taskCode"`
			TargetStatus   string              `json:"targetStatus"`
			AddedLabel     string              `json:"addedLabel"`
			RecordLog      bool                `json:"recordLog"`
			IdempotencyKey string              `json:"idempotencyKey"`
		}
		if err := strictDecode(rawArgs, &args); err != nil {
			return nil, &JSONRPCError{Code: -32602, Message: "Invalid manage_automation_rules arguments"}
		}
		switch strings.ToUpper(strings.TrimSpace(args.Action)) {
		case "LIST":
			ov, err := s.Repo.ListAutomations(ctx, key.ProjectID)
			if err != nil {
				return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
			}
			return ov, nil
		case "UPSERT":
			if strings.TrimSpace(args.IdempotencyKey) == "" {
				return nil, &JSONRPCError{Code: -32602, Message: "idempotencyKey is required for UPSERT"}
			}
			en := true
			if args.Enabled != nil {
				en = *args.Enabled
			}
			rule, err := s.upsertAutomationRuleForProject(ctx, key.ProjectID, UpsertAutomationRuleInput{
				ID:           args.RuleID,
				Name:         args.Name,
				Enabled:      en,
				TriggerEvent: args.TriggerEvent,
				Condition:    args.Condition,
				Action:       args.RuleAction,
				ActorLabel:   key.Name,
				APIKeyPrefix: key.KeyPrefix,
			})
			if err != nil {
				return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
			}
			return rule, nil
		case "DELETE":
			if strings.TrimSpace(args.RuleID) == "" {
				return nil, &JSONRPCError{Code: -32602, Message: "ruleId is required for DELETE"}
			}
			if err := s.Repo.DeleteAutomationRule(ctx, key.ProjectID, args.RuleID); err != nil {
				return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
			}
			return map[string]any{"status": "DELETED", "ruleId": args.RuleID}, nil
		case "SIMULATE":
			wb, err := s.Repo.GetWorkbenchForProject(ctx, key.ProjectID)
			if err != nil {
				return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
			}
			sim, err := s.simulateAutomationForWorkbench(ctx, wb, SimulateAutomationInput{
				TriggerEvent: args.TriggerEvent,
				TaskCode:     args.TaskCode,
				TargetStatus: args.TargetStatus,
				AddedLabel:   args.AddedLabel,
				RecordLog:    args.RecordLog,
			})
			if err != nil {
				return nil, &JSONRPCError{Code: -32000, Message: err.Error()}
			}
			return sim, nil
		default:
			return nil, &JSONRPCError{Code: -32602, Message: "action must be LIST, UPSERT, DELETE, or SIMULATE"}
		}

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
			"description": "List Kanban cards in the bound project with optional status, taskType, assignee, sprintCode, epicCode, and label filters.",
			"annotations": map[string]any{"readOnlyHint": true},
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"status":     map[string]any{"type": "string"},
					"taskType":   map[string]any{"type": "string"},
					"assignee":   map[string]any{"type": "string"},
					"sprintCode": map[string]any{"type": "string"},
					"epicCode":   map[string]any{"type": "string"},
					"label":      map[string]any{"type": "string"},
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
					"epicCode":             map[string]any{"type": "string"},
					"sprintCode":           map[string]any{"type": "string"},
					"storyPoints":          map[string]any{"type": "integer"},
					"dependsOnCodes":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"erdCodes":             map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"apiCodes":             map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"dodChecklist":         map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
					"frCodes":              map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"adrCodes":             map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"mockupCodes":          map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"labels":               map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"idempotencyKey":       map[string]any{"type": "string"},
				},
				"required":             []string{"title", "idempotencyKey"},
				"additionalProperties": false,
			},
		},
		{
			"name":        "update_task_progress",
			"description": "Transition task to any status (BACKLOG, READY, IN_PROGRESS, BLOCKED, IN_REVIEW, DONE, CANCELLED), reorder via placement, release lease, edit dependencies/relations (absent keeps current; [] clears), and record mandatory real Implementation Receipt for IN_REVIEW/DONE or reason for BLOCKED/revision/reopen.",
			"annotations": map[string]any{"readOnlyHint": false},
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"taskCode":             map[string]any{"type": "string"},
					"status":               map[string]any{"type": "string", "enum": []string{"BACKLOG", "READY", "IN_PROGRESS", "BLOCKED", "IN_REVIEW", "DONE", "CANCELLED"}},
					"expectedVersion":      map[string]any{"type": "integer"},
					"expectedOrderVersion": map[string]any{"type": "integer"},
					"placement": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"mode":       map[string]any{"type": "string", "enum": []string{"first", "last", "before", "after"}},
							"anchorCode": map[string]any{"type": "string"},
						},
						"required":             []string{"mode"},
						"additionalProperties": false,
					},
					"transitionReason":     map[string]any{"type": "string"},
					"releaseLease":         map[string]any{"type": "boolean"},
					"blockedReason":        map[string]any{"type": "string"},
					"taskType":             map[string]any{"type": "string", "enum": []string{"FEATURE", "BUG", "REFACTOR", "DESIGN", "CHORE"}},
					"priority":             map[string]any{"type": "string", "enum": []string{"P0", "P1", "P2"}},
					"title":                map[string]any{"type": "string"},
					"descriptionMd":        map[string]any{"type": "string"},
					"acceptanceCriteriaMd": map[string]any{"type": "string"},
					"labels":               map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"assigneeLabel":        map[string]any{"type": "string"},
					"clearAssignee":        map[string]any{"type": "boolean"},
					"reviewerLabel":        map[string]any{"type": "string"},
					"epicCode":             map[string]any{"type": "string"},
					"sprintCode":           map[string]any{"type": "string"},
					"storyPoints":          map[string]any{"type": "integer"},
					"dependsOnCodes":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"frCodes":              map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"adrCodes":             map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"mockupCodes":          map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"erdCodes":             map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"apiCodes":             map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"dodChecklist":         map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
					"touchedFiles":         map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"verificationSummary":  map[string]any{"type": "string"},
					"gitCommitSha":         map[string]any{"type": "string"},
					"compliedAdrCodes":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"idempotencyKey":       map[string]any{"type": "string"},
				},
				"required":             []string{"taskCode", "status", "idempotencyKey"},
				"additionalProperties": false,
			},
		},
		{
			"name":        "add_task_comment",
			"description": "Add a structured comment, revision request, blocker note, or reopen note with @mentions on a Kanban task.",
			"annotations": map[string]any{"readOnlyHint": false},
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"taskCode":       map[string]any{"type": "string"},
					"bodyMd":         map[string]any{"type": "string"},
					"kind":           map[string]any{"type": "string", "enum": []string{"COMMENT", "REVISION_REQUEST", "BLOCK_NOTE", "REOPEN_NOTE", "APPROVAL_NOTE"}},
					"idempotencyKey": map[string]any{"type": "string"},
				},
				"required":             []string{"taskCode", "bodyMd", "idempotencyKey"},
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
			"description": "Generate a secret-free PROGRESS.md Markdown snapshot summarizing Kanban status counts, sprint metrics, RTM coverage, active ADRs, and task rows.",
			"annotations": map[string]any{"readOnlyHint": true},
			"inputSchema": map[string]any{
				"type":                 "object",
				"properties":           map[string]any{},
				"additionalProperties": false,
			},
		},
		{
			"name":        "upsert_erd_entity",
			"description": "Create or update a Living ERD entity schema (ERD-*) with columns, indexes, relations, RLS flag, and canvas position. Breaking column changes flag linked DONE tasks.",
			"annotations": map[string]any{"readOnlyHint": false},
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"code":           map[string]any{"type": "string"},
					"tableName":      map[string]any{"type": "string"},
					"descriptionMd":  map[string]any{"type": "string"},
					"rlsEnabled":     map[string]any{"type": "boolean"},
					"columns":        map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
					"indexes":        map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
					"relations":      map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
					"posX":           map[string]any{"type": "integer"},
					"posY":           map[string]any{"type": "integer"},
					"idempotencyKey": map[string]any{"type": "string"},
				},
				"required":             []string{"code", "tableName", "idempotencyKey"},
				"additionalProperties": false,
			},
		},
		{
			"name":        "upsert_api_contract",
			"description": "Create or update a Living API Contract (API-*) linked to FR-* requirements and ERD-* entities.",
			"annotations": map[string]any{"readOnlyHint": false},
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"code":             map[string]any{"type": "string"},
					"method":           map[string]any{"type": "string", "enum": []string{"GET", "POST", "PUT", "PATCH", "DELETE"}},
					"path":             map[string]any{"type": "string"},
					"summary":          map[string]any{"type": "string"},
					"authPolicy":       map[string]any{"type": "string"},
					"requestSchemaMd":  map[string]any{"type": "string"},
					"responseSchemaMd": map[string]any{"type": "string"},
					"errorCodes":       map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
					"frCodes":          map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"erdCodes":         map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"idempotencyKey":   map[string]any{"type": "string"},
				},
				"required":             []string{"code", "method", "path", "summary", "idempotencyKey"},
				"additionalProperties": false,
			},
		},
		{
			"name":        "manage_scrum_planning",
			"description": "Create or update an Agile Scrum EPIC or SPRINT (including goal, dates, capacityPoints, and retrospective actions). Enforces at most one ACTIVE sprint per project.",
			"annotations": map[string]any{"readOnlyHint": false},
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"kind":           map[string]any{"type": "string", "enum": []string{"EPIC", "SPRINT"}},
					"code":           map[string]any{"type": "string"},
					"title":          map[string]any{"type": "string"},
					"descriptionMd":  map[string]any{"type": "string"},
					"status":         map[string]any{"type": "string"},
					"priority":       map[string]any{"type": "string", "enum": []string{"P0", "P1", "P2"}},
					"startDate":      map[string]any{"type": "string"},
					"endDate":        map[string]any{"type": "string"},
					"capacityPoints": map[string]any{"type": "integer"},
					"retroSummaryMd": map[string]any{"type": "string"},
					"retroActions":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"idempotencyKey": map[string]any{"type": "string"},
				},
				"required":             []string{"kind", "title", "idempotencyKey"},
				"additionalProperties": false,
			},
		},
		{
			"name":        "get_traceability_and_metrics",
			"description": "Return the Requirement Traceability Matrix (FR <-> API <-> ERD <-> MOCK <-> TASK), Sprint burndown/velocity metrics, and Mermaid erDiagram string.",
			"annotations": map[string]any{"readOnlyHint": true},
			"inputSchema": map[string]any{
				"type":                 "object",
				"properties":           map[string]any{},
				"additionalProperties": false,
			},
		},
		{
			"name":        "update_project_settings",
			"description": "Update per-project settings (figcraftDir, requireFigcraftOnUi, wipLimit, repoUrl, defaultBranch, defaultDodTemplate, leaseTtlMinutes, customLabels) strictly scoped to the API key project.",
			"annotations": map[string]any{"readOnlyHint": false},
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name":                map[string]any{"type": "string"},
					"description":         map[string]any{"type": "string"},
					"wipLimit":            map[string]any{"type": "integer"},
					"figcraftDir":         map[string]any{"type": "string"},
					"requireFigcraftOnUi": map[string]any{"type": "boolean"},
					"repoUrl":             map[string]any{"type": "string"},
					"defaultBranch":       map[string]any{"type": "string"},
					"defaultDodTemplate":  map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"leaseTtlMinutes":     map[string]any{"type": "integer"},
					"customLabels":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"policyProfile":       map[string]any{"type": "string", "enum": []string{"GENERAL", "SOLO_STRICT", "STAGED_APPROVAL"}},
					"batchPolicy":         map[string]any{"type": "object"},
					"idempotencyKey":      map[string]any{"type": "string"},
				},
				"required":             []string{"idempotencyKey"},
				"additionalProperties": false,
			},
		},
		{
			"name":        "migrate_design_links",
			"description": "Preview (dryRun=true) or atomically migrate ACTIVE FigCraft mockup paths and node IDs. Any missing node mapping or mockup/task version conflict aborts the entire migration with zero partial updates.",
			"annotations": map[string]any{"readOnlyHint": false},
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"dryRun":                 map[string]any{"type": "boolean"},
					"oldFigcraftPath":        map[string]any{"type": "string"},
					"newFigcraftPath":        map[string]any{"type": "string"},
					"nodeMappings":           map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}},
					"expectedMockupVersions": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "integer"}},
					"expectedTaskVersions":   map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "integer"}},
					"idempotencyKey":         map[string]any{"type": "string"},
				},
				"required":             []string{"newFigcraftPath", "idempotencyKey"},
				"additionalProperties": false,
			},
		},
		{
			"name":        "validate_batch_plan",
			"description": "Validate a planned batch of task codes against the project's policyProfile (GENERAL, SOLO_STRICT, STAGED_APPROVAL) and batchPolicy (maxSp, maxLightTasks, heavy mixing, unestimated 0 SP guard).",
			"annotations": map[string]any{"readOnlyHint": true},
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"taskCodes": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "minItems": 1, "maxItems": 50},
				},
				"required":             []string{"taskCodes"},
				"additionalProperties": false,
			},
		},
		{
			"name":        "bulk_edit_tasks",
			"description": "Preview (dryRun=true) or apply bulk metadata updates (priority, sprintCode, epicCode, assigneeLabel, storyPoints, labels) in ATOMIC (all-or-nothing) or PARTIAL mode with per-card expectedVersion checks.",
			"annotations": map[string]any{"readOnlyHint": false},
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"dryRun":         map[string]any{"type": "boolean"},
					"mode":           map[string]any{"type": "string", "enum": []string{"ATOMIC", "PARTIAL"}},
					"items":          map[string]any{"type": "array", "items": map[string]any{"type": "object"}, "minItems": 1, "maxItems": 100},
					"idempotencyKey": map[string]any{"type": "string"},
				},
				"required":             []string{"items", "idempotencyKey"},
				"additionalProperties": false,
			},
		},
		{
			"name":        "export_project_config",
			"description": "Export a strictly secret-free, local-path-free JSON configuration snapshot for the bound project (omits API keys, tokens, emails, and machine-local figcraftDir).",
			"annotations": map[string]any{"readOnlyHint": true},
			"inputSchema": map[string]any{
				"type":                 "object",
				"properties":           map[string]any{},
				"additionalProperties": false,
			},
		},
		{
			"name":        "update_column_config",
			"description": "Configure custom Kanban column labels and enablement for the bound project. Disabling a column that contains cards requires an enabled statusMapping target and preserves flow metrics history.",
			"annotations": map[string]any{"readOnlyHint": false},
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"columns":        map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
					"statusMapping":  map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}},
					"idempotencyKey": map[string]any{"type": "string"},
				},
				"required":             []string{"columns", "idempotencyKey"},
				"additionalProperties": false,
			},
		},
		{
			"name":        "manage_automation_rules",
			"description": "List, upsert, delete, or simulate project automation rules with loop breaker and human-decision gate protection (ADR acceptance, artifact approvals, and DONE/IN_REVIEW bypasses cannot be automated).",
			"annotations": map[string]any{"readOnlyHint": false},
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action":         map[string]any{"type": "string", "enum": []string{"LIST", "UPSERT", "DELETE", "SIMULATE"}},
					"ruleId":         map[string]any{"type": "string"},
					"name":           map[string]any{"type": "string"},
					"enabled":        map[string]any{"type": "boolean"},
					"triggerEvent":   map[string]any{"type": "string", "enum": []string{"TASK_MOVED", "TASK_CREATED", "TASK_BLOCKED", "LABEL_ADDED"}},
					"condition":      map[string]any{"type": "object"},
					"ruleAction":     map[string]any{"type": "object"},
					"taskCode":       map[string]any{"type": "string"},
					"targetStatus":   map[string]any{"type": "string"},
					"addedLabel":     map[string]any{"type": "string"},
					"recordLog":      map[string]any{"type": "boolean"},
					"idempotencyKey": map[string]any{"type": "string"},
				},
				"required":             []string{"action"},
				"additionalProperties": false,
			},
		},
	}
}
