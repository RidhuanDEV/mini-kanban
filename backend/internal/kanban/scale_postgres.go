package kanban

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"minikanban/backend/internal/db"
	"minikanban/backend/internal/fault"
)

func (p *PostgresRepository) UpdateColumnConfig(ctx context.Context, projectID string, in UpdateColumnConfigInput) (ColumnConfigUpdateResult, error) {
	var res ColumnConfigUpdateResult
	err := db.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		var pid string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM mk_projects WHERE id = $1::uuid FOR UPDATE`, projectID).Scan(&pid); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fault.New(fault.Missing, "Project not found")
			}
			return fault.DB(err)
		}

		enabledSet := map[string]bool{}
		for _, col := range in.Columns {
			enabledSet[col.Status] = col.Enabled
		}

		tasks, err := p.loadTasks(ctx, tx, projectID)
		if err != nil {
			return err
		}
		countsByDisabled := map[string]int{}
		for _, tk := range tasks {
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
				return fault.New(fault.Invalid, fmt.Sprintf("COLUMN_MAPPING_REQUIRED: disabling %s with %d card(s) requires an enabled target in statusMapping", disabledSt, cnt))
			}
		}

		migrated := 0
		for _, tk := range tasks {
			if tk.Status == "CANCELLED" {
				continue
			}
			if enabled, known := enabledSet[tk.Status]; known && !enabled {
				oldStatus := tk.Status
				target := strings.ToUpper(strings.TrimSpace(in.StatusMapping[oldStatus]))
				var nextPos int64
				if err = tx.QueryRow(ctx, `SELECT COALESCE(MAX(position), 0) + $2 FROM mk_tasks WHERE project_id = $1::uuid AND status = $3`, projectID, PositionStep, target).Scan(&nextPos); err != nil {
					return fault.DB(err)
				}
				if _, err = tx.Exec(ctx, `
					UPDATE mk_tasks
					SET status = $2, position = $3, status_changed_at = now(), version = version + 1, updated_at = now()
					WHERE id = $1::uuid`, tk.ID, target, nextPos); err != nil {
					return fault.DB(err)
				}
				if _, err = tx.Exec(ctx, `
					INSERT INTO mk_task_status_events (project_id, task_id, task_code, from_status, to_status, reason, actor_label)
					VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7)`,
					projectID, tk.ID, tk.Code, oldStatus, target, "Column disabled migration ("+oldStatus+" -> "+target+")", in.ActorLabel); err != nil {
					return fault.DB(err)
				}
				migrated++
			}
		}

		colB, _ := json.Marshal(in.Columns)
		var dodB, labelsB, bpB, outColB []byte
		if err = tx.QueryRow(ctx, `
			UPDATE mk_projects
			SET column_config = $2::jsonb,
			    order_version = CASE WHEN $3 > 0 THEN order_version + 1 ELSE order_version END,
			    updated_at = now()
			WHERE id = $1::uuid
			RETURNING id::text, owner_user_id::text, code, name, description, wip_limit,
			          figcraft_dir, require_figcraft_on_ui, repo_url, default_branch,
			          default_dod_template, lease_ttl_minutes, custom_labels, policy_profile,
			          batch_policy, column_config, order_version, created_at, updated_at`,
			projectID, string(colB), migrated,
		).Scan(&res.Project.ID, &res.Project.OwnerUserID, &res.Project.Code, &res.Project.Name, &res.Project.Description, &res.Project.WipLimit,
			&res.Project.FigcraftDir, &res.Project.RequireFigcraftOnUI, &res.Project.RepoURL, &res.Project.DefaultBranch,
			&dodB, &res.Project.LeaseTTLMinutes, &labelsB, &res.Project.PolicyProfile,
			&bpB, &outColB, &res.Project.OrderVersion, &res.Project.CreatedAt, &res.Project.UpdatedAt); err != nil {
			return fault.DB(err)
		}
		res.Project.DefaultDodTemplate = []string{}
		res.Project.CustomLabels = []string{}
		res.Project.BatchPolicy = DefaultBatchPolicy()
		res.Project.ColumnConfig = DefaultColumnConfig()
		_ = json.Unmarshal(dodB, &res.Project.DefaultDodTemplate)
		_ = json.Unmarshal(labelsB, &res.Project.CustomLabels)
		_ = json.Unmarshal(bpB, &res.Project.BatchPolicy)
		_ = json.Unmarshal(outColB, &res.Project.ColumnConfig)
		res.Columns = append([]ColumnConfigItem{}, res.Project.ColumnConfig...)
		res.MigratedTasks = migrated

		_, err = tx.Exec(ctx, `
			INSERT INTO mk_agent_audit_logs (project_id, api_key_prefix, actor_label, action_or_tool, entity_code, outcome_status, summary)
			VALUES ($1::uuid, $2, $3, 'project.updateColumns', $4, 'UPDATED', $5)`,
			projectID, in.APIKeyPrefix, in.ActorLabel, res.Project.Code, fmt.Sprintf("Updated column config (migrated %d tasks)", migrated))
		return fault.DB(err)
	})
	return res, err
}

func (p *PostgresRepository) ListAutomations(ctx context.Context, projectID string) (AutomationOverview, error) {
	ov := AutomationOverview{Rules: []AutomationRule{}, Runs: []AutomationRun{}}
	rows, err := p.pool.Query(ctx, `
		SELECT id::text, project_id::text, name, enabled, trigger_event, condition_json, action_json, created_at, updated_at
		FROM mk_automation_rules
		WHERE project_id = $1::uuid
		ORDER BY created_at ASC`, projectID)
	if err != nil {
		return AutomationOverview{}, fault.DB(err)
	}
	for rows.Next() {
		var r AutomationRule
		var condB, actB []byte
		if err = rows.Scan(&r.ID, &r.ProjectID, &r.Name, &r.Enabled, &r.TriggerEvent, &condB, &actB, &r.CreatedAt, &r.UpdatedAt); err != nil {
			rows.Close()
			return AutomationOverview{}, fault.DB(err)
		}
		_ = json.Unmarshal(condB, &r.Condition)
		_ = json.Unmarshal(actB, &r.Action)
		ov.Rules = append(ov.Rules, r)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return AutomationOverview{}, fault.DB(err)
	}

	runRows, err := p.pool.Query(ctx, `
		SELECT id, project_id::text, COALESCE(rule_id::text, ''), rule_name, trigger_event, entity_code, status, detail, created_at
		FROM mk_automation_runs
		WHERE project_id = $1::uuid
		ORDER BY created_at DESC, id DESC LIMIT 100`, projectID)
	if err != nil {
		return AutomationOverview{}, fault.DB(err)
	}
	for runRows.Next() {
		var run AutomationRun
		if err = runRows.Scan(&run.ID, &run.ProjectID, &run.RuleID, &run.RuleName, &run.TriggerEvent, &run.EntityCode, &run.Status, &run.Detail, &run.CreatedAt); err != nil {
			runRows.Close()
			return AutomationOverview{}, fault.DB(err)
		}
		ov.Runs = append(ov.Runs, run)
	}
	runRows.Close()
	return ov, fault.DB(runRows.Err())
}

func (p *PostgresRepository) UpsertAutomationRule(ctx context.Context, projectID string, in UpsertAutomationRuleInput) (AutomationRule, error) {
	var out AutomationRule
	condB, _ := json.Marshal(in.Condition)
	actB, _ := json.Marshal(in.Action)
	err := db.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		if strings.TrimSpace(in.ID) != "" {
			err := tx.QueryRow(ctx, `
				UPDATE mk_automation_rules
				SET name = $3, enabled = $4, trigger_event = $5, condition_json = $6::jsonb, action_json = $7::jsonb, updated_at = now()
				WHERE id = $1::uuid AND project_id = $2::uuid
				RETURNING id::text, project_id::text, name, enabled, trigger_event, created_at, updated_at`,
				in.ID, projectID, in.Name, in.Enabled, in.TriggerEvent, string(condB), string(actB),
			).Scan(&out.ID, &out.ProjectID, &out.Name, &out.Enabled, &out.TriggerEvent, &out.CreatedAt, &out.UpdatedAt)
			if err == nil {
				out.Condition = in.Condition
				out.Action = in.Action
				return nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return fault.DB(err)
			}
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO mk_automation_rules (project_id, name, enabled, trigger_event, condition_json, action_json)
			VALUES ($1::uuid, $2, $3, $4, $5::jsonb, $6::jsonb)
			RETURNING id::text, project_id::text, name, enabled, trigger_event, created_at, updated_at`,
			projectID, in.Name, in.Enabled, in.TriggerEvent, string(condB), string(actB),
		).Scan(&out.ID, &out.ProjectID, &out.Name, &out.Enabled, &out.TriggerEvent, &out.CreatedAt, &out.UpdatedAt); err != nil {
			return fault.DB(err)
		}
		out.Condition = in.Condition
		out.Action = in.Action
		_, err := tx.Exec(ctx, `
			INSERT INTO mk_agent_audit_logs (project_id, api_key_prefix, actor_label, action_or_tool, entity_code, outcome_status, summary)
			VALUES ($1::uuid, $2, $3, 'automation.upsert', $4, 'UPSERTED', $5)`,
			projectID, in.APIKeyPrefix, in.ActorLabel, out.Name, out.TriggerEvent)
		return fault.DB(err)
	})
	return out, err
}

func (p *PostgresRepository) DeleteAutomationRule(ctx context.Context, projectID string, ruleID string) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM mk_automation_rules WHERE id = $1::uuid AND project_id = $2::uuid`, ruleID, projectID)
	if err != nil {
		return fault.DB(err)
	}
	if tag.RowsAffected() == 0 {
		return fault.New(fault.Missing, "Automation rule not found")
	}
	return nil
}

func (p *PostgresRepository) RecordAutomationRun(ctx context.Context, projectID string, run AutomationRun) error {
	var rulePtr *string
	if strings.TrimSpace(run.RuleID) != "" {
		rulePtr = &run.RuleID
	}
	_, err := p.pool.Exec(ctx, `
		INSERT INTO mk_automation_runs (project_id, rule_id, rule_name, trigger_event, entity_code, status, detail)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7)`,
		projectID, rulePtr, run.RuleName, run.TriggerEvent, run.EntityCode, run.Status, run.Detail)
	return fault.DB(err)
}
