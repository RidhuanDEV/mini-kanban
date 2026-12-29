package kanban

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"minikanban/backend/internal/db"
	"minikanban/backend/internal/fault"
)

func (p *PostgresRepository) loadScrumAndSpecs(ctx context.Context, wb *ProjectWorkbench) error {
	projectID := wb.Project.ID

	wb.Epics = []Epic{}
	epRows, err := p.pool.Query(ctx, `SELECT id::text, project_id::text, code, title, description_md, status, priority, created_at, updated_at FROM mk_epics WHERE project_id = $1::uuid ORDER BY code`, projectID)
	if err != nil {
		return fault.DB(err)
	}
	for epRows.Next() {
		var ep Epic
		if err = epRows.Scan(&ep.ID, &ep.ProjectID, &ep.Code, &ep.Title, &ep.DescriptionMd, &ep.Status, &ep.Priority, &ep.CreatedAt, &ep.UpdatedAt); err != nil {
			epRows.Close()
			return fault.DB(err)
		}
		wb.Epics = append(wb.Epics, ep)
	}
	epRows.Close()
	if err = epRows.Err(); err != nil {
		return fault.DB(err)
	}

	wb.Sprints = []Sprint{}
	spRows, err := p.pool.Query(ctx, `SELECT id::text, project_id::text, code, name, goal_md, status, start_date, end_date, capacity_points, retro_summary_md, retro_actions, created_at, updated_at FROM mk_sprints WHERE project_id = $1::uuid ORDER BY code`, projectID)
	if err != nil {
		return fault.DB(err)
	}
	for spRows.Next() {
		var sp Sprint
		var actionsB []byte
		if err = spRows.Scan(&sp.ID, &sp.ProjectID, &sp.Code, &sp.Name, &sp.GoalMd, &sp.Status, &sp.StartDate, &sp.EndDate, &sp.CapacityPoints, &sp.RetroSummaryMd, &actionsB, &sp.CreatedAt, &sp.UpdatedAt); err != nil {
			spRows.Close()
			return fault.DB(err)
		}
		sp.RetroActions = []string{}
		_ = json.Unmarshal(actionsB, &sp.RetroActions)
		wb.Sprints = append(wb.Sprints, sp)
	}
	spRows.Close()
	if err = spRows.Err(); err != nil {
		return fault.DB(err)
	}

	wb.ERDEntities = []ERDEntity{}
	erdRows, err := p.pool.Query(ctx, `SELECT id::text, project_id::text, code, table_name, description_md, rls_enabled, columns, indexes, relations, pos_x, pos_y, version, updated_at FROM mk_erd_entities WHERE project_id = $1::uuid ORDER BY code`, projectID)
	if err != nil {
		return fault.DB(err)
	}
	for erdRows.Next() {
		var e ERDEntity
		var colsB, idxB, relB []byte
		if err = erdRows.Scan(&e.ID, &e.ProjectID, &e.Code, &e.TableName, &e.DescriptionMd, &e.RLSEnabled, &colsB, &idxB, &relB, &e.PosX, &e.PosY, &e.Version, &e.UpdatedAt); err != nil {
			erdRows.Close()
			return fault.DB(err)
		}
		e.Columns, e.Indexes, e.Relations = []ERDColumn{}, []ERDIndex{}, []ERDRelation{}
		_ = json.Unmarshal(colsB, &e.Columns)
		_ = json.Unmarshal(idxB, &e.Indexes)
		_ = json.Unmarshal(relB, &e.Relations)
		wb.ERDEntities = append(wb.ERDEntities, e)
	}
	erdRows.Close()
	if err = erdRows.Err(); err != nil {
		return fault.DB(err)
	}

	wb.APIContracts = []APIContract{}
	apiRows, err := p.pool.Query(ctx, `SELECT id::text, project_id::text, code, method, path, summary, auth_policy, request_schema_md, response_schema_md, error_codes, fr_codes, erd_codes, version, updated_at FROM mk_api_contracts WHERE project_id = $1::uuid ORDER BY code`, projectID)
	if err != nil {
		return fault.DB(err)
	}
	for apiRows.Next() {
		var a APIContract
		var errB, frB, erdB []byte
		if err = apiRows.Scan(&a.ID, &a.ProjectID, &a.Code, &a.Method, &a.Path, &a.Summary, &a.AuthPolicy, &a.RequestSchemaMd, &a.ResponseSchemaMd, &errB, &frB, &erdB, &a.Version, &a.UpdatedAt); err != nil {
			apiRows.Close()
			return fault.DB(err)
		}
		a.ErrorCodes, a.FrCodes, a.ErdCodes = []int{}, []string{}, []string{}
		_ = json.Unmarshal(errB, &a.ErrorCodes)
		_ = json.Unmarshal(frB, &a.FrCodes)
		_ = json.Unmarshal(erdB, &a.ErdCodes)
		wb.APIContracts = append(wb.APIContracts, a)
	}
	apiRows.Close()
	return fault.DB(apiRows.Err())
}

func (p *PostgresRepository) UpsertEpic(ctx context.Context, projectID string, in UpsertEpicInput) (Epic, error) {
	var out Epic
	err := db.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		code := in.Code
		if code == "" {
			var seq int
			if err := tx.QueryRow(ctx, `UPDATE mk_projects SET next_epic_seq = next_epic_seq + 1 WHERE id = $1::uuid RETURNING next_epic_seq - 1`, projectID).Scan(&seq); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return fault.New(fault.Missing, "Project not found")
				}
				return fault.DB(err)
			}
			code = fmt.Sprintf("EPIC-%d", seq)
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO mk_epics (project_id, code, title, description_md, status, priority)
			VALUES ($1::uuid, $2, $3, $4, $5, $6)
			ON CONFLICT (project_id, code) DO UPDATE
			SET title = EXCLUDED.title, description_md = EXCLUDED.description_md,
			    status = EXCLUDED.status, priority = EXCLUDED.priority, updated_at = now()
			RETURNING id::text, project_id::text, code, title, description_md, status, priority, created_at, updated_at`,
			projectID, code, in.Title, in.DescriptionMd, in.Status, in.Priority,
		).Scan(&out.ID, &out.ProjectID, &out.Code, &out.Title, &out.DescriptionMd, &out.Status, &out.Priority, &out.CreatedAt, &out.UpdatedAt); err != nil {
			return fault.DB(err)
		}
		_, err := tx.Exec(ctx, `INSERT INTO mk_agent_audit_logs (project_id, api_key_prefix, actor_label, action_or_tool, entity_code, outcome_status, summary) VALUES ($1::uuid, '', 'scrum', 'epic.upsert', $2, $3, $4)`,
			projectID, out.Code, out.Status, out.Title)
		return fault.DB(err)
	})
	return out, err
}

func (p *PostgresRepository) UpsertSprint(ctx context.Context, projectID string, in UpsertSprintInput) (Sprint, error) {
	var out Sprint
	err := db.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		code := in.Code
		if code == "" {
			var seq int
			if err := tx.QueryRow(ctx, `UPDATE mk_projects SET next_sprint_seq = next_sprint_seq + 1 WHERE id = $1::uuid RETURNING next_sprint_seq - 1`, projectID).Scan(&seq); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return fault.New(fault.Missing, "Project not found")
				}
				return fault.DB(err)
			}
			code = fmt.Sprintf("SPRINT-%d", seq)
		}
		if in.Status == "ACTIVE" {
			var other string
			err := tx.QueryRow(ctx, `SELECT code FROM mk_sprints WHERE project_id = $1::uuid AND status = 'ACTIVE' AND code <> $2`, projectID, code).Scan(&other)
			if err == nil {
				return fault.New(fault.Duplicate, fmt.Sprintf("Another sprint (%s) is already ACTIVE", other))
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return fault.DB(err)
			}
		}
		actionsB, _ := json.Marshal(dedupStrings(in.RetroActions))
		if err := tx.QueryRow(ctx, `
			INSERT INTO mk_sprints (project_id, code, name, goal_md, status, start_date, end_date, capacity_points, retro_summary_md, retro_actions)
			VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10::jsonb)
			ON CONFLICT (project_id, code) DO UPDATE
			SET name = EXCLUDED.name, goal_md = EXCLUDED.goal_md, status = EXCLUDED.status,
			    start_date = EXCLUDED.start_date, end_date = EXCLUDED.end_date,
			    capacity_points = EXCLUDED.capacity_points, retro_summary_md = EXCLUDED.retro_summary_md,
			    retro_actions = EXCLUDED.retro_actions, updated_at = now()
			RETURNING id::text, project_id::text, code, name, goal_md, status, start_date, end_date, capacity_points, retro_summary_md, created_at, updated_at`,
			projectID, code, in.Name, in.GoalMd, in.Status, in.StartDate, in.EndDate, in.CapacityPoints, in.RetroSummaryMd, string(actionsB),
		).Scan(&out.ID, &out.ProjectID, &out.Code, &out.Name, &out.GoalMd, &out.Status, &out.StartDate, &out.EndDate, &out.CapacityPoints, &out.RetroSummaryMd, &out.CreatedAt, &out.UpdatedAt); err != nil {
			return fault.DB(err)
		}
		out.RetroActions = dedupStrings(in.RetroActions)
		_, err := tx.Exec(ctx, `INSERT INTO mk_agent_audit_logs (project_id, api_key_prefix, actor_label, action_or_tool, entity_code, outcome_status, summary) VALUES ($1::uuid, '', 'scrum', 'sprint.upsert', $2, $3, $4)`,
			projectID, out.Code, out.Status, out.Name)
		return fault.DB(err)
	})
	return out, err
}

func (p *PostgresRepository) UpsertERDEntity(ctx context.Context, projectID string, in UpsertERDEntityInput) (ERDEntity, error) {
	var out ERDEntity
	err := db.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		var oldColsB []byte
		rErr := tx.QueryRow(ctx, `SELECT columns FROM mk_erd_entities WHERE project_id = $1::uuid AND code = $2 FOR UPDATE`, projectID, in.Code).Scan(&oldColsB)
		breaking := false
		if rErr == nil {
			var oldEntity ERDEntity
			_ = json.Unmarshal(oldColsB, &oldEntity.Columns)
			breaking = erdBreakingChange(oldEntity, in.Columns)
		} else if !errors.Is(rErr, pgx.ErrNoRows) {
			return fault.DB(rErr)
		}
		colsB, _ := json.Marshal(in.Columns)
		idxB, _ := json.Marshal(in.Indexes)
		relB, _ := json.Marshal(in.Relations)
		if err := tx.QueryRow(ctx, `
			INSERT INTO mk_erd_entities (project_id, code, table_name, description_md, rls_enabled, columns, indexes, relations, pos_x, pos_y)
			VALUES ($1::uuid, $2, $3, $4, $5, $6::jsonb, $7::jsonb, $8::jsonb, $9, $10)
			ON CONFLICT (project_id, code) DO UPDATE
			SET table_name = EXCLUDED.table_name, description_md = EXCLUDED.description_md,
			    rls_enabled = EXCLUDED.rls_enabled, columns = EXCLUDED.columns,
			    indexes = EXCLUDED.indexes, relations = EXCLUDED.relations,
			    pos_x = EXCLUDED.pos_x, pos_y = EXCLUDED.pos_y,
			    version = mk_erd_entities.version + 1, updated_at = now()
			RETURNING id::text, project_id::text, code, table_name, description_md, rls_enabled, pos_x, pos_y, version, updated_at`,
			projectID, in.Code, in.TableName, in.DescriptionMd, in.RLSEnabled, string(colsB), string(idxB), string(relB), in.PosX, in.PosY,
		).Scan(&out.ID, &out.ProjectID, &out.Code, &out.TableName, &out.DescriptionMd, &out.RLSEnabled, &out.PosX, &out.PosY, &out.Version, &out.UpdatedAt); err != nil {
			return fault.DB(err)
		}
		if breaking {
			codeJSON, _ := json.Marshal([]string{in.Code})
			if _, err := tx.Exec(ctx, `
				UPDATE mk_tasks SET drift_status = 'SPEC_UPDATED', version = version + 1, updated_at = now()
				WHERE project_id = $1::uuid AND status = 'DONE' AND drift_status = 'CLEAN' AND erd_codes @> $2::jsonb`,
				projectID, string(codeJSON)); err != nil {
				return fault.DB(err)
			}
		}
		out.Columns = append([]ERDColumn{}, in.Columns...)
		out.Indexes = append([]ERDIndex{}, in.Indexes...)
		out.Relations = append([]ERDRelation{}, in.Relations...)
		if err := markApprovalStaleTx(ctx, tx, projectID, ApprovalKindERD, out.Code, out.Version); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO mk_agent_audit_logs (project_id, api_key_prefix, actor_label, action_or_tool, entity_code, outcome_status, summary) VALUES ($1::uuid, '', 'architect', 'erd.upsert', $2, 'UPSERTED', $3)`,
			projectID, out.Code, out.TableName)
		return fault.DB(err)
	})
	return out, err
}

func (p *PostgresRepository) UpsertAPIContract(ctx context.Context, projectID string, in UpsertAPIContractInput) (APIContract, error) {
	var out APIContract
	errB, _ := json.Marshal(in.ErrorCodes)
	frB, _ := json.Marshal(dedupStrings(in.FrCodes))
	erdB, _ := json.Marshal(dedupStrings(in.ErdCodes))
	err := p.pool.QueryRow(ctx, `
		INSERT INTO mk_api_contracts (project_id, code, method, path, summary, auth_policy, request_schema_md, response_schema_md, error_codes, fr_codes, erd_codes)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10::jsonb, $11::jsonb)
		ON CONFLICT (project_id, code) DO UPDATE
		SET method = EXCLUDED.method, path = EXCLUDED.path, summary = EXCLUDED.summary,
		    auth_policy = EXCLUDED.auth_policy, request_schema_md = EXCLUDED.request_schema_md,
		    response_schema_md = EXCLUDED.response_schema_md, error_codes = EXCLUDED.error_codes,
		    fr_codes = EXCLUDED.fr_codes, erd_codes = EXCLUDED.erd_codes,
		    version = mk_api_contracts.version + 1, updated_at = now()
		RETURNING id::text, project_id::text, code, method, path, summary, auth_policy, request_schema_md, response_schema_md, version, updated_at`,
		projectID, in.Code, in.Method, in.Path, in.Summary, in.AuthPolicy, in.RequestSchemaMd, in.ResponseSchemaMd, string(errB), string(frB), string(erdB),
	).Scan(&out.ID, &out.ProjectID, &out.Code, &out.Method, &out.Path, &out.Summary, &out.AuthPolicy, &out.RequestSchemaMd, &out.ResponseSchemaMd, &out.Version, &out.UpdatedAt)
	if err != nil {
		return APIContract{}, fault.DB(err)
	}
	out.ErrorCodes = append([]int{}, in.ErrorCodes...)
	out.FrCodes = dedupStrings(in.FrCodes)
	out.ErdCodes = dedupStrings(in.ErdCodes)
	_ = p.AppendAudit(ctx, AgentAuditEntry{
		ProjectID: projectID, ActorLabel: "architect", ActionOrTool: "api_contract.upsert",
		EntityCode: out.Code, OutcomeStatus: "UPSERTED", Summary: out.Method + " " + out.Path,
	})
	return out, nil
}
