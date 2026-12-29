package kanban

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"minikanban/backend/internal/fault"
)

const (
	AutomationTriggerTaskMoved   = "TASK_MOVED"
	AutomationTriggerTaskCreated = "TASK_CREATED"
	AutomationTriggerTaskBlocked = "TASK_BLOCKED"
	AutomationTriggerLabelAdded  = "LABEL_ADDED"

	AutomationActionAddLabel    = "ADD_LABEL"
	AutomationActionSetPriority = "SET_PRIORITY"
	AutomationActionPostComment = "POST_COMMENT"
	AutomationActionMoveStatus  = "MOVE_STATUS"

	AutomationRunApplied          = "APPLIED"
	AutomationRunSimulated        = "SIMULATED"
	AutomationRunLoopStopped      = "LOOP_STOPPED"
	AutomationRunBlockedHumanGate = "BLOCKED_HUMAN_GATE"
)

var boardStatusesOrdered = []string{"BACKLOG", "READY", "IN_PROGRESS", "BLOCKED", "IN_REVIEW", "DONE"}

var defaultColumnLabels = map[string]string{
	"BACKLOG":     "Backlog",
	"READY":       "Ready",
	"IN_PROGRESS": "In Progress",
	"BLOCKED":     "Blocked",
	"IN_REVIEW":   "In Review",
	"DONE":        "Done",
}

type ColumnConfigItem struct {
	Status   string `json:"status"`
	Label    string `json:"label"`
	Enabled  bool   `json:"enabled"`
	WipLimit int    `json:"wipLimit,omitempty"`
}

func DefaultColumnConfig() []ColumnConfigItem {
	out := make([]ColumnConfigItem, 0, len(boardStatusesOrdered))
	for _, st := range boardStatusesOrdered {
		out = append(out, ColumnConfigItem{
			Status:  st,
			Label:   defaultColumnLabels[st],
			Enabled: true,
		})
	}
	return out
}

func NormalizeColumnConfig(items []ColumnConfigItem) ([]ColumnConfigItem, error) {
	if len(items) == 0 {
		return DefaultColumnConfig(), nil
	}
	byStatus := map[string]ColumnConfigItem{}
	for _, it := range items {
		st := strings.ToUpper(strings.TrimSpace(it.Status))
		if !slices.Contains(boardStatusesOrdered, st) {
			return nil, fault.New(fault.Invalid, "Unsupported column status: "+it.Status)
		}
		lbl := strings.TrimSpace(it.Label)
		if lbl == "" {
			lbl = defaultColumnLabels[st]
		}
		if len(lbl) > 40 {
			return nil, fault.New(fault.Invalid, "Column label must be at most 40 characters")
		}
		if it.WipLimit < 0 || it.WipLimit > 50 {
			return nil, fault.New(fault.Invalid, "Column wipLimit must be between 0 and 50")
		}
		byStatus[st] = ColumnConfigItem{
			Status:   st,
			Label:    lbl,
			Enabled:  it.Enabled,
			WipLimit: it.WipLimit,
		}
	}
	out := make([]ColumnConfigItem, 0, len(boardStatusesOrdered))
	for _, st := range boardStatusesOrdered {
		if cfg, ok := byStatus[st]; ok {
			out = append(out, cfg)
		} else {
			out = append(out, ColumnConfigItem{
				Status:  st,
				Label:   defaultColumnLabels[st],
				Enabled: true,
			})
		}
	}
	// Entry (BACKLOG) and terminal (DONE) columns must stay enabled for flow integrity.
	for _, cfg := range out {
		if (cfg.Status == "BACKLOG" || cfg.Status == "DONE") && !cfg.Enabled {
			return nil, fault.New(fault.Invalid, "BACKLOG and DONE columns cannot be disabled")
		}
	}
	return out, nil
}

func isColumnDisabled(cols []ColumnConfigItem, status string) bool {
	if len(cols) == 0 || status == "CANCELLED" {
		return false
	}
	for _, c := range cols {
		if c.Status == status {
			return !c.Enabled
		}
	}
	return false
}

type UpdateColumnConfigInput struct {
	Columns       []ColumnConfigItem
	StatusMapping map[string]string
	ActorLabel    string
	APIKeyPrefix  string
}

type ColumnConfigUpdateResult struct {
	Project       Project            `json:"project"`
	Columns       []ColumnConfigItem `json:"columns"`
	MigratedTasks int                `json:"migratedTasks"`
}

type AutomationCondition struct {
	Status   string `json:"status,omitempty"`
	Priority string `json:"priority,omitempty"`
	Label    string `json:"label,omitempty"`
	TaskType string `json:"taskType,omitempty"`
}

type AutomationAction struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type AutomationRule struct {
	ID           string              `json:"id"`
	ProjectID    string              `json:"projectId"`
	Name         string              `json:"name"`
	Enabled      bool                `json:"enabled"`
	TriggerEvent string              `json:"triggerEvent"`
	Condition    AutomationCondition `json:"condition"`
	Action       AutomationAction    `json:"action"`
	CreatedAt    time.Time           `json:"createdAt"`
	UpdatedAt    time.Time           `json:"updatedAt"`
}

type AutomationRun struct {
	ID           int64     `json:"id"`
	ProjectID    string    `json:"projectId"`
	RuleID       string    `json:"ruleId,omitempty"`
	RuleName     string    `json:"ruleName"`
	TriggerEvent string    `json:"triggerEvent"`
	EntityCode   string    `json:"entityCode"`
	Status       string    `json:"status"`
	Detail       string    `json:"detail"`
	CreatedAt    time.Time `json:"createdAt"`
}

type UpsertAutomationRuleInput struct {
	ID           string
	Name         string
	Enabled      bool
	TriggerEvent string
	Condition    AutomationCondition
	Action       AutomationAction
	ActorLabel   string
	APIKeyPrefix string
}

type AutomationOverview struct {
	Rules []AutomationRule `json:"rules"`
	Runs  []AutomationRun  `json:"runs"`
}

type SimulateAutomationInput struct {
	TriggerEvent string
	TaskCode     string
	TargetStatus string
	AddedLabel   string
	RecordLog    bool
}

type AutomationSimulationStep struct {
	Depth        int    `json:"depth"`
	RuleID       string `json:"ruleId"`
	RuleName     string `json:"ruleName"`
	TriggerEvent string `json:"triggerEvent"`
	ActionType   string `json:"actionType"`
	ActionValue  string `json:"actionValue"`
	Status       string `json:"status"`
	Detail       string `json:"detail"`
}

type AutomationSimulationResult struct {
	TriggerEvent    string                     `json:"triggerEvent"`
	TaskCode        string                     `json:"taskCode"`
	LoopStopped     bool                       `json:"loopStopped"`
	BlockedHuman    bool                       `json:"blockedHuman"`
	ExecutedActions int                        `json:"executedActions"`
	Steps           []AutomationSimulationStep `json:"steps"`
}

type PortfolioProjectItem struct {
	ProjectID           string  `json:"projectId"`
	ProjectCode         string  `json:"projectCode"`
	ProjectName         string  `json:"projectName"`
	ViewerRole          string  `json:"viewerRole"`
	PolicyProfile       string  `json:"policyProfile"`
	WipLimit            int     `json:"wipLimit"`
	TaskCount           int     `json:"taskCount"`
	ActiveWipCount      int     `json:"activeWipCount"`
	InFlowWipCount      int     `json:"inFlowWipCount"`
	BlockedCount        int     `json:"blockedCount"`
	ReviewCount         int     `json:"reviewCount"`
	OldestReviewAgeHrs  float64 `json:"oldestReviewAgeHrs"`
	StaleApprovalsCount int     `json:"staleApprovalsCount"`
}

type PortfolioTaskHit struct {
	ProjectID     string    `json:"projectId"`
	ProjectCode   string    `json:"projectCode"`
	ProjectName   string    `json:"projectName"`
	TaskCode      string    `json:"taskCode"`
	Title         string    `json:"title"`
	Status        string    `json:"status"`
	Priority      string    `json:"priority"`
	AssigneeLabel string    `json:"assigneeLabel"`
	BlockedReason string    `json:"blockedReason"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type PortfolioSummary struct {
	TotalProjects  int                    `json:"totalProjects"`
	TotalTasks     int                    `json:"totalTasks"`
	ActiveWipTotal int                    `json:"activeWipTotal"`
	InFlowWipTotal int                    `json:"inFlowWipTotal"`
	BlockedTotal   int                    `json:"blockedTotal"`
	ReviewTotal    int                    `json:"reviewTotal"`
	Projects       []PortfolioProjectItem `json:"projects"`
	MatchingTasks  []PortfolioTaskHit     `json:"matchingTasks"`
}

type ListTasksPagedInput struct {
	Status string
	Query  string
	Limit  int
	Offset int
}

type PagedTasksResult struct {
	Tasks            []Task          `json:"tasks"`
	Limit            int             `json:"limit"`
	Offset           int             `json:"offset"`
	OrderVersion     int64           `json:"orderVersion"`
	TotalMatching    int             `json:"totalMatching"`
	TotalPerStatus   map[string]int  `json:"totalPerStatus"`
	HasMore          bool            `json:"hasMore"`
	HasMorePerStatus map[string]bool `json:"hasMorePerStatus"`
}

var forbiddenHumanAutomationActions = map[string]string{
	"ADR_ACCEPT":       "Penerimaan ADR adalah keputusan manusia (OWNER/ADMIN) dan tidak boleh diotomasi.",
	"ARTIFACT_APPROVE": "Persetujuan revisi PRD/Desain/ERD wajib dilakukan manusia dan tidak boleh diotomasi.",
	"DONE_BYPASS":      "Penyelesaian kartu tanpa bukti nyata dan DoD tidak boleh diotomasi.",
	"APPROVE_REVIEW":   "Persetujuan hasil review wajib dilakukan manusia.",
}

func validateAutomationRuleInput(in *UpsertAutomationRuleInput) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 120 {
		return fault.New(fault.Invalid, "Automation rule name must be 1-120 characters")
	}
	in.TriggerEvent = strings.ToUpper(strings.TrimSpace(in.TriggerEvent))
	if !slices.Contains([]string{
		AutomationTriggerTaskMoved, AutomationTriggerTaskCreated,
		AutomationTriggerTaskBlocked, AutomationTriggerLabelAdded,
	}, in.TriggerEvent) {
		return fault.New(fault.Invalid, "Invalid automation triggerEvent")
	}
	in.Action.Type = strings.ToUpper(strings.TrimSpace(in.Action.Type))
	in.Action.Value = strings.TrimSpace(in.Action.Value)
	if reason, blocked := forbiddenHumanAutomationActions[in.Action.Type]; blocked {
		return fault.New(fault.Forbidden, "BLOCKED_HUMAN_GATE: "+reason)
	}
	switch in.Action.Type {
	case AutomationActionAddLabel:
		if in.Action.Value == "" || len(in.Action.Value) > 40 {
			return fault.New(fault.Invalid, "ADD_LABEL value must be 1-40 characters")
		}
	case AutomationActionSetPriority:
		in.Action.Value = strings.ToUpper(in.Action.Value)
		if !slices.Contains([]string{"P0", "P1", "P2"}, in.Action.Value) {
			return fault.New(fault.Invalid, "SET_PRIORITY value must be P0, P1, or P2")
		}
	case AutomationActionPostComment:
		if in.Action.Value == "" || len(in.Action.Value) > 300 {
			return fault.New(fault.Invalid, "POST_COMMENT value must be 1-300 characters")
		}
	case AutomationActionMoveStatus:
		in.Action.Value = strings.ToUpper(in.Action.Value)
		if in.Action.Value == "DONE" || in.Action.Value == "IN_REVIEW" {
			return fault.New(fault.Forbidden, "BLOCKED_HUMAN_GATE: otomasi tidak boleh langsung memindahkan kartu ke IN_REVIEW atau DONE tanpa bukti & tinjauan manusia")
		}
		if !slices.Contains([]string{"BACKLOG", "READY", "IN_PROGRESS", "BLOCKED"}, in.Action.Value) {
			return fault.New(fault.Invalid, "MOVE_STATUS value must be BACKLOG, READY, IN_PROGRESS, or BLOCKED")
		}
	default:
		return fault.New(fault.Invalid, "Unsupported automation action type: "+in.Action.Type)
	}
	in.Condition.Status = strings.ToUpper(strings.TrimSpace(in.Condition.Status))
	in.Condition.Priority = strings.ToUpper(strings.TrimSpace(in.Condition.Priority))
	in.Condition.TaskType = strings.ToUpper(strings.TrimSpace(in.Condition.TaskType))
	in.Condition.Label = strings.TrimSpace(in.Condition.Label)
	return nil
}

func ruleMatchesEvent(rule AutomationRule, ev string, status string, priority string, taskType string, labels []string, addedLabel string) bool {
	if !rule.Enabled || rule.TriggerEvent != ev {
		return false
	}
	if rule.Condition.Status != "" && !strings.EqualFold(rule.Condition.Status, status) {
		return false
	}
	if rule.Condition.Priority != "" && !strings.EqualFold(rule.Condition.Priority, priority) {
		return false
	}
	if rule.Condition.TaskType != "" && !strings.EqualFold(rule.Condition.TaskType, taskType) {
		return false
	}
	if rule.Condition.Label != "" {
		if ev == AutomationTriggerLabelAdded {
			if !strings.EqualFold(rule.Condition.Label, addedLabel) {
				return false
			}
		} else {
			matched := false
			for _, l := range labels {
				if strings.EqualFold(l, rule.Condition.Label) {
					matched = true
					break
				}
			}
			if !matched {
				return false
			}
		}
	}
	return true
}

// EvaluateAutomationSimulation runs dry-run rule chaining with strict cycle/loop detection (Q28).
func EvaluateAutomationSimulation(rules []AutomationRule, task Task, in SimulateAutomationInput) AutomationSimulationResult {
	res := AutomationSimulationResult{
		TriggerEvent: strings.ToUpper(strings.TrimSpace(in.TriggerEvent)),
		TaskCode:     task.Code,
		Steps:        []AutomationSimulationStep{},
	}
	type simEvent struct {
		depth      int
		trigger    string
		status     string
		addedLabel string
	}
	curStatus := task.Status
	if strings.TrimSpace(in.TargetStatus) != "" {
		curStatus = strings.ToUpper(strings.TrimSpace(in.TargetStatus))
	}
	curPriority := task.Priority
	curLabels := append([]string{}, task.Labels...)
	queue := []simEvent{{depth: 0, trigger: res.TriggerEvent, status: curStatus, addedLabel: strings.TrimSpace(in.AddedLabel)}}
	visitedRule := map[string]bool{}
	const maxDepth = 4

	for len(queue) > 0 {
		ev := queue[0]
		queue = queue[1:]

		for _, rule := range rules {
			if !ruleMatchesEvent(rule, ev.trigger, ev.status, curPriority, task.TaskType, curLabels, ev.addedLabel) {
				continue
			}
			if visitedRule[rule.ID] || ev.depth >= maxDepth {
				res.LoopStopped = true
				res.Steps = append(res.Steps, AutomationSimulationStep{
					Depth:        ev.depth,
					RuleID:       rule.ID,
					RuleName:     rule.Name,
					TriggerEvent: ev.trigger,
					ActionType:   rule.Action.Type,
					ActionValue:  rule.Action.Value,
					Status:       AutomationRunLoopStopped,
					Detail:       fmt.Sprintf("Siklus otomasi dihentikan pada aturan %q (kedalaman %d) tanpa memproses ulang tindakan.", rule.Name, ev.depth),
				})
				continue
			}
			if reason, blocked := forbiddenHumanAutomationActions[rule.Action.Type]; blocked {
				res.BlockedHuman = true
				res.Steps = append(res.Steps, AutomationSimulationStep{
					Depth:        ev.depth,
					RuleID:       rule.ID,
					RuleName:     rule.Name,
					TriggerEvent: ev.trigger,
					ActionType:   rule.Action.Type,
					ActionValue:  rule.Action.Value,
					Status:       AutomationRunBlockedHumanGate,
					Detail:       reason,
				})
				continue
			}

			visitedRule[rule.ID] = true
			res.ExecutedActions++
			detail := fmt.Sprintf("Simulasi aksi %s(%s) pada %s", rule.Action.Type, rule.Action.Value, task.Code)
			res.Steps = append(res.Steps, AutomationSimulationStep{
				Depth:        ev.depth,
				RuleID:       rule.ID,
				RuleName:     rule.Name,
				TriggerEvent: ev.trigger,
				ActionType:   rule.Action.Type,
				ActionValue:  rule.Action.Value,
				Status:       AutomationRunSimulated,
				Detail:       detail,
			})

			// Emit follow-up synthetic event to test mutual-trigger loop detection!
			switch rule.Action.Type {
			case AutomationActionAddLabel:
				if !slices.Contains(curLabels, rule.Action.Value) {
					curLabels = append(curLabels, rule.Action.Value)
				}
				queue = append(queue, simEvent{
					depth:      ev.depth + 1,
					trigger:    AutomationTriggerLabelAdded,
					status:     curStatus,
					addedLabel: rule.Action.Value,
				})
			case AutomationActionMoveStatus:
				curStatus = rule.Action.Value
				nextTrigger := AutomationTriggerTaskMoved
				if curStatus == "BLOCKED" {
					nextTrigger = AutomationTriggerTaskBlocked
				}
				queue = append(queue, simEvent{
					depth:   ev.depth + 1,
					trigger: nextTrigger,
					status:  curStatus,
				})
			case AutomationActionSetPriority:
				curPriority = rule.Action.Value
			}
		}
	}
	return res
}

func (s *Service) UpdateColumnConfig(ctx context.Context, userID string, projectID string, in UpdateColumnConfigInput) (ColumnConfigUpdateResult, error) {
	if _, _, err := s.requireRole(ctx, userID, projectID, MemberRoleOwner, MemberRoleAdmin); err != nil {
		return ColumnConfigUpdateResult{}, err
	}
	return s.updateColumnConfigForProject(ctx, projectID, in)
}

func (s *Service) updateColumnConfigForProject(ctx context.Context, projectID string, in UpdateColumnConfigInput) (ColumnConfigUpdateResult, error) {
	normalized, err := NormalizeColumnConfig(in.Columns)
	if err != nil {
		return ColumnConfigUpdateResult{}, err
	}
	in.Columns = normalized
	if in.StatusMapping == nil {
		in.StatusMapping = map[string]string{}
	}
	if in.ActorLabel == "" {
		in.ActorLabel = "owner"
	}
	res, err := s.Repo.UpdateColumnConfig(ctx, projectID, in)
	if err == nil {
		s.publish(projectID, "project.columns_updated", res.Project.Code, fmt.Sprintf("migrated %d tasks", res.MigratedTasks))
	}
	return res, err
}

func (s *Service) ListAutomations(ctx context.Context, userID string, projectID string) (AutomationOverview, error) {
	if _, err := s.Repo.GetWorkbench(ctx, userID, projectID); err != nil {
		return AutomationOverview{}, err
	}
	return s.Repo.ListAutomations(ctx, projectID)
}

func (s *Service) UpsertAutomationRule(ctx context.Context, userID string, projectID string, in UpsertAutomationRuleInput) (AutomationRule, error) {
	if _, _, err := s.requireRole(ctx, userID, projectID, MemberRoleOwner, MemberRoleAdmin); err != nil {
		return AutomationRule{}, err
	}
	return s.upsertAutomationRuleForProject(ctx, projectID, in)
}

func (s *Service) upsertAutomationRuleForProject(ctx context.Context, projectID string, in UpsertAutomationRuleInput) (AutomationRule, error) {
	if err := validateAutomationRuleInput(&in); err != nil {
		return AutomationRule{}, err
	}
	if in.ActorLabel == "" {
		in.ActorLabel = "owner"
	}
	rule, err := s.Repo.UpsertAutomationRule(ctx, projectID, in)
	if err == nil {
		s.publish(projectID, "automation.updated", rule.Name, rule.TriggerEvent)
	}
	return rule, err
}

func (s *Service) DeleteAutomationRule(ctx context.Context, userID string, projectID string, ruleID string) error {
	if _, _, err := s.requireRole(ctx, userID, projectID, MemberRoleOwner, MemberRoleAdmin); err != nil {
		return err
	}
	return s.Repo.DeleteAutomationRule(ctx, projectID, ruleID)
}

func (s *Service) SimulateAutomation(ctx context.Context, userID string, projectID string, in SimulateAutomationInput) (AutomationSimulationResult, error) {
	wb, _, err := s.requireRole(ctx, userID, projectID, MemberRoleOwner, MemberRoleAdmin, MemberRoleMember)
	if err != nil {
		return AutomationSimulationResult{}, err
	}
	return s.simulateAutomationForWorkbench(ctx, wb, in)
}

func (s *Service) simulateAutomationForWorkbench(ctx context.Context, wb ProjectWorkbench, in SimulateAutomationInput) (AutomationSimulationResult, error) {
	ev := strings.ToUpper(strings.TrimSpace(in.TriggerEvent))
	if !slices.Contains([]string{
		AutomationTriggerTaskMoved, AutomationTriggerTaskCreated,
		AutomationTriggerTaskBlocked, AutomationTriggerLabelAdded,
	}, ev) {
		return AutomationSimulationResult{}, fault.New(fault.Invalid, "Invalid simulation triggerEvent")
	}
	in.TriggerEvent = ev
	targetTask := Task{Code: "SIM-TASK", Status: "BACKLOG", Priority: "P1", TaskType: "FEATURE", Labels: []string{}}
	if strings.TrimSpace(in.TaskCode) != "" {
		upper := strings.ToUpper(strings.TrimSpace(in.TaskCode))
		found := false
		for _, t := range wb.Tasks {
			if t.Code == upper || t.ID == in.TaskCode {
				targetTask = t
				found = true
				break
			}
		}
		if !found {
			return AutomationSimulationResult{}, fault.New(fault.Missing, "Task not found for simulation: "+in.TaskCode)
		}
	}
	ov, err := s.Repo.ListAutomations(ctx, wb.Project.ID)
	if err != nil {
		return AutomationSimulationResult{}, err
	}
	sim := EvaluateAutomationSimulation(ov.Rules, targetTask, in)
	if in.RecordLog {
		for _, step := range sim.Steps {
			_ = s.Repo.RecordAutomationRun(ctx, wb.Project.ID, AutomationRun{
				ProjectID:    wb.Project.ID,
				RuleID:       step.RuleID,
				RuleName:     step.RuleName,
				TriggerEvent: step.TriggerEvent,
				EntityCode:   targetTask.Code,
				Status:       step.Status,
				Detail:       step.Detail,
			})
		}
	}
	return sim, nil
}

// GetPortfolio aggregates projects and cross-project task search strictly for projects where userID is a verified member (MK-19, Q29).
func (s *Service) GetPortfolio(ctx context.Context, userID string, query string, statusFilter string) (PortfolioSummary, error) {
	projects, err := s.Repo.ListProjects(ctx, userID)
	if err != nil {
		return PortfolioSummary{}, err
	}
	q := strings.ToLower(strings.TrimSpace(query))
	stFilter := strings.ToUpper(strings.TrimSpace(statusFilter))
	summary := PortfolioSummary{
		TotalProjects: len(projects),
		Projects:      make([]PortfolioProjectItem, 0, len(projects)),
		MatchingTasks: []PortfolioTaskHit{},
	}
	for _, p := range projects {
		wb, wErr := s.Repo.GetWorkbench(ctx, userID, p.ID)
		if wErr != nil {
			continue
		}
		staleCount := 0
		for _, ap := range wb.Approvals {
			if ap.Status == ApprovalStatusStale {
				staleCount++
			}
		}
		item := PortfolioProjectItem{
			ProjectID:           wb.Project.ID,
			ProjectCode:         wb.Project.Code,
			ProjectName:         wb.Project.Name,
			ViewerRole:          wb.ViewerRole,
			PolicyProfile:       wb.Project.PolicyProfile,
			WipLimit:            wb.Project.WipLimit,
			TaskCount:           len(wb.Tasks),
			ActiveWipCount:      wb.Metrics.ActiveWipCount,
			InFlowWipCount:      wb.Metrics.InFlowWipCount,
			BlockedCount:        wb.Metrics.BlockedCount,
			ReviewCount:         wb.Metrics.ReviewCount,
			OldestReviewAgeHrs:  wb.Metrics.OldestReviewAgeHrs,
			StaleApprovalsCount: staleCount,
		}
		summary.Projects = append(summary.Projects, item)
		summary.TotalTasks += item.TaskCount
		summary.ActiveWipTotal += item.ActiveWipCount
		summary.InFlowWipTotal += item.InFlowWipCount
		summary.BlockedTotal += item.BlockedCount
		summary.ReviewTotal += item.ReviewCount

		for _, tk := range wb.Tasks {
			if stFilter != "" && tk.Status != stFilter {
				continue
			}
			if q != "" {
				hay := strings.ToLower(tk.Code + " " + tk.Title + " " + tk.AssigneeLabel + " " + wb.Project.Code + " " + wb.Project.Name)
				if !strings.Contains(hay, q) {
					continue
				}
			}
			summary.MatchingTasks = append(summary.MatchingTasks, PortfolioTaskHit{
				ProjectID:     wb.Project.ID,
				ProjectCode:   wb.Project.Code,
				ProjectName:   wb.Project.Name,
				TaskCode:      tk.Code,
				Title:         tk.Title,
				Status:        tk.Status,
				Priority:      tk.Priority,
				AssigneeLabel: tk.AssigneeLabel,
				BlockedReason: tk.BlockedReason,
				UpdatedAt:     tk.UpdatedAt,
			})
		}
	}
	sort.Slice(summary.MatchingTasks, func(i, j int) bool {
		return summary.MatchingTasks[i].UpdatedAt.After(summary.MatchingTasks[j].UpdatedAt)
	})
	if len(summary.MatchingTasks) > 100 {
		summary.MatchingTasks = summary.MatchingTasks[:100]
	}
	return summary, nil
}

// ListTasksPaged provides progressive per-column task loading for large boards (MK-20, Q30).
func (s *Service) ListTasksPaged(ctx context.Context, userID string, projectID string, in ListTasksPagedInput) (PagedTasksResult, error) {
	wb, err := s.Repo.GetWorkbench(ctx, userID, projectID)
	if err != nil {
		return PagedTasksResult{}, err
	}
	if in.Limit <= 0 {
		in.Limit = 50
	}
	if in.Limit > 200 {
		in.Limit = 200
	}
	if in.Offset < 0 {
		in.Offset = 0
	}
	stFilter := strings.ToUpper(strings.TrimSpace(in.Status))
	q := strings.ToLower(strings.TrimSpace(in.Query))

	totalPerStatus := map[string]int{
		"BACKLOG": 0, "READY": 0, "IN_PROGRESS": 0, "BLOCKED": 0, "IN_REVIEW": 0, "DONE": 0, "CANCELLED": 0,
	}
	matched := make([]Task, 0, len(wb.Tasks))
	for _, tk := range wb.Tasks {
		if q != "" {
			hay := strings.ToLower(tk.Code + " " + tk.Title + " " + tk.AssigneeLabel + " " + strings.Join(tk.Labels, " "))
			if !strings.Contains(hay, q) {
				continue
			}
		}
		totalPerStatus[tk.Status]++
		if stFilter != "" && tk.Status != stFilter {
			continue
		}
		matched = append(matched, tk)
	}

	totalMatching := len(matched)
	start := min(in.Offset, totalMatching)
	end := min(start+in.Limit, totalMatching)
	page := append([]Task{}, matched[start:end]...)

	shownPerStatus := map[string]int{}
	for _, tk := range page {
		shownPerStatus[tk.Status]++
	}
	hasMorePerStatus := map[string]bool{}
	for st, total := range totalPerStatus {
		if stFilter != "" && st != stFilter {
			hasMorePerStatus[st] = total > 0
		} else {
			hasMorePerStatus[st] = in.Offset+shownPerStatus[st] < total
		}
	}

	return PagedTasksResult{
		Tasks:            page,
		Limit:            in.Limit,
		Offset:           in.Offset,
		OrderVersion:     wb.Project.OrderVersion,
		TotalMatching:    totalMatching,
		TotalPerStatus:   totalPerStatus,
		HasMore:          end < totalMatching,
		HasMorePerStatus: hasMorePerStatus,
	}, nil
}
