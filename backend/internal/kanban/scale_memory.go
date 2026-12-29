package kanban

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"minikanban/backend/internal/fault"
)

func (m *MemoryRepository) UpdateColumnConfig(_ context.Context, projectID string, in UpdateColumnConfigInput) (ColumnConfigUpdateResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return ColumnConfigUpdateResult{}, fault.New(fault.Missing, "Project not found")
	}
	enabledSet := map[string]bool{}
	for _, col := range in.Columns {
		enabledSet[col.Status] = col.Enabled
	}

	// Validate that every card sitting in a column being disabled has an enabled mapping target (Q27).
	countsByDisabled := map[string]int{}
	for _, tk := range st.tasks {
		if tk.Status == "CANCELLED" {
			continue
		}
		if enabled, known := enabledSet[tk.Status]; known && !enabled {
			countsByDisabled[tk.Status]++
		}
	}
	for disabledSt, cnt := range countsByDisabled {
		target := strings.ToUpper(strings.TrimSpace(in.StatusMapping[disabledSt]))
		if target == "" || !enabledSet[target] {
			return ColumnConfigUpdateResult{}, fault.New(fault.Invalid, fmt.Sprintf("COLUMN_MAPPING_REQUIRED: disabling %s with %d card(s) requires an enabled target in statusMapping", disabledSt, cnt))
		}
	}

	now := time.Now().UTC()
	migrated := 0
	for id, tk := range st.tasks {
		if tk.Status == "CANCELLED" {
			continue
		}
		if enabled, known := enabledSet[tk.Status]; known && !enabled {
			oldStatus := tk.Status
			target := strings.ToUpper(strings.TrimSpace(in.StatusMapping[oldStatus]))
			tk.Status = target
			tk.Position = m.nextPositionLocked(st, target)
			tk.StatusChangedAt = now
			tk.Version++
			tk.UpdatedAt = now
			st.tasks[id] = tk
			st.project.OrderVersion++
			m.appendStatusEventLocked(st, tk.ID, tk.Code, oldStatus, target, "Column disabled migration ("+oldStatus+" -> "+target+")", in.ActorLabel, now)
			migrated++
		}
	}
	st.project.ColumnConfig = append([]ColumnConfigItem{}, in.Columns...)
	st.project.UpdatedAt = now
	m.appendAuditLocked(st, in.APIKeyPrefix, in.ActorLabel, "project.updateColumns", st.project.Code, "UPDATED", fmt.Sprintf("Updated column config (migrated %d tasks)", migrated))
	return ColumnConfigUpdateResult{
		Project:       m.enrichCountsLocked(st),
		Columns:       append([]ColumnConfigItem{}, st.project.ColumnConfig...),
		MigratedTasks: migrated,
	}, nil
}

func (m *MemoryRepository) ListAutomations(_ context.Context, projectID string) (AutomationOverview, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return AutomationOverview{}, fault.New(fault.Missing, "Project not found")
	}
	rules := make([]AutomationRule, 0, len(st.automationRules))
	for _, r := range st.automationRules {
		rules = append(rules, r)
	}
	sort.Slice(rules, func(i, j int) bool { return rules[i].CreatedAt.Before(rules[j].CreatedAt) })
	runs := append([]AutomationRun{}, st.automationRuns...)
	return AutomationOverview{Rules: rules, Runs: runs}, nil
}

func (m *MemoryRepository) UpsertAutomationRule(_ context.Context, projectID string, in UpsertAutomationRuleInput) (AutomationRule, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return AutomationRule{}, fault.New(fault.Missing, "Project not found")
	}
	if st.automationRules == nil {
		st.automationRules = map[string]AutomationRule{}
	}
	now := time.Now().UTC()
	id := strings.TrimSpace(in.ID)
	if id != "" {
		if existing, found := st.automationRules[id]; found {
			existing.Name = in.Name
			existing.Enabled = in.Enabled
			existing.TriggerEvent = in.TriggerEvent
			existing.Condition = in.Condition
			existing.Action = in.Action
			existing.UpdatedAt = now
			st.automationRules[id] = existing
			m.appendAuditLocked(st, in.APIKeyPrefix, in.ActorLabel, "automation.upsert", existing.Name, "UPDATED", existing.TriggerEvent)
			return existing, nil
		}
	}
	id = uuid.NewString()
	rule := AutomationRule{
		ID:           id,
		ProjectID:    projectID,
		Name:         in.Name,
		Enabled:      in.Enabled,
		TriggerEvent: in.TriggerEvent,
		Condition:    in.Condition,
		Action:       in.Action,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	st.automationRules[id] = rule
	m.appendAuditLocked(st, in.APIKeyPrefix, in.ActorLabel, "automation.upsert", rule.Name, "CREATED", rule.TriggerEvent)
	return rule, nil
}

func (m *MemoryRepository) DeleteAutomationRule(_ context.Context, projectID string, ruleID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return fault.New(fault.Missing, "Project not found")
	}
	if _, found := st.automationRules[ruleID]; !found {
		return fault.New(fault.Missing, "Automation rule not found")
	}
	delete(st.automationRules, ruleID)
	m.appendAuditLocked(st, "", "owner", "automation.delete", ruleID, "DELETED", "Deleted automation rule")
	return nil
}

func (m *MemoryRepository) RecordAutomationRun(_ context.Context, projectID string, run AutomationRun) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.projects[projectID]
	if !ok {
		return fault.New(fault.Missing, "Project not found")
	}
	m.automationRunSeq++
	run.ID = m.automationRunSeq
	run.ProjectID = projectID
	if run.CreatedAt.IsZero() {
		run.CreatedAt = time.Now().UTC()
	}
	st.automationRuns = append([]AutomationRun{run}, st.automationRuns...)
	if len(st.automationRuns) > 100 {
		st.automationRuns = st.automationRuns[:100]
	}
	return nil
}
