package kanban

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"minikanban/backend/internal/db"
	"minikanban/backend/internal/fault"
)

func (p *PostgresRepository) loadApprovals(ctx context.Context, wb *ProjectWorkbench) error {
	wb.Approvals = []ArtifactApproval{}
	rows, err := p.pool.Query(ctx, `
		SELECT id::text, project_id::text, artifact_kind, artifact_code,
		       approved_version, current_version, status,
		       COALESCE(approver_user_id::text, ''), approver_label, note,
		       created_at, updated_at
		FROM mk_artifact_approvals
		WHERE project_id = $1::uuid
		ORDER BY artifact_kind, artifact_code`, wb.Project.ID)
	if err != nil {
		return fault.DB(err)
	}
	defer rows.Close()
	for rows.Next() {
		var ap ArtifactApproval
		if err = rows.Scan(&ap.ID, &ap.ProjectID, &ap.ArtifactKind, &ap.ArtifactCode,
			&ap.ApprovedVersion, &ap.CurrentVersion, &ap.Status,
			&ap.ApproverUserID, &ap.ApproverLabel, &ap.Note,
			&ap.CreatedAt, &ap.UpdatedAt); err != nil {
			return fault.DB(err)
		}
		wb.Approvals = append(wb.Approvals, ap)
	}
	return fault.DB(rows.Err())
}

func markApprovalStaleTx(ctx context.Context, tx pgx.Tx, projectID string, kind string, code string, newVersion int) error {
	normCode := strings.TrimSpace(code)
	if kind == ApprovalKindDocument {
		normCode = strings.ToLower(normCode)
	} else {
		normCode = strings.ToUpper(normCode)
	}
	_, err := tx.Exec(ctx, `
		UPDATE mk_artifact_approvals
		SET current_version = $4,
		    status = CASE WHEN status = 'APPROVED' AND approved_version < $4 THEN 'STALE' ELSE status END,
		    updated_at = now()
		WHERE project_id = $1::uuid AND artifact_kind = $2 AND artifact_code = $3`,
		projectID, kind, normCode, newVersion)
	return fault.DB(err)
}

func (p *PostgresRepository) SetMockupLifecycle(ctx context.Context, projectID string, code string, lifecycleStatus string) (MockupArtifact, error) {
	var out MockupArtifact
	err := db.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		var rawContract []byte
		err := tx.QueryRow(ctx, `
			UPDATE mk_mockup_artifacts
			SET lifecycle_status = $3, version = version + 1, updated_at = now()
			WHERE project_id = $1::uuid AND code = $2
			RETURNING id::text, project_id::text, code, title, asset_kind, lifecycle_status,
			          figcraft_path, figcraft_page, figcraft_node_id, external_url,
			          ui_state_contract, version, updated_at`,
			projectID, code, lifecycleStatus,
		).Scan(&out.ID, &out.ProjectID, &out.Code, &out.Title, &out.AssetKind, &out.LifecycleStatus,
			&out.FigcraftPath, &out.FigcraftPage, &out.FigcraftNodeID, &out.ExternalURL,
			&rawContract, &out.Version, &out.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return fault.New(fault.Missing, "Mockup not found: "+code)
		}
		if err != nil {
			return fault.DB(err)
		}
		if out.FigcraftNodeID != "" {
			out.FigcraftURI = "figcraft://node/" + out.FigcraftNodeID
		}
		out.UIStateContract = map[string]string{}
		_ = json.Unmarshal(rawContract, &out.UIStateContract)
		if err = markApprovalStaleTx(ctx, tx, projectID, ApprovalKindMockup, code, out.Version); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO mk_agent_audit_logs (project_id, api_key_prefix, actor_label, action_or_tool, entity_code, outcome_status, summary)
			VALUES ($1::uuid, '', 'member', 'mockup.lifecycle', $2, $3, $4)`,
			projectID, out.Code, lifecycleStatus, "Updated mockup lifecycle to "+lifecycleStatus)
		return fault.DB(err)
	})
	return out, err
}

func (p *PostgresRepository) MigrateDesignLinks(ctx context.Context, projectID string, in MigrateDesignLinksInput) (DesignMigrationResult, error) {
	res := DesignMigrationResult{
		DryRun:         in.DryRun,
		Applied:        false,
		MatchedMockups: []string{},
		AffectedTasks:  []string{},
		Conflicts:      []DesignMigrationConflict{},
		UpdatedMockups: []MockupArtifact{},
	}
	err := db.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id::text, project_id::text, code, title, asset_kind, lifecycle_status,
			       figcraft_path, figcraft_page, figcraft_node_id, external_url,
			       ui_state_contract, version, updated_at
			FROM mk_mockup_artifacts
			WHERE project_id = $1::uuid AND lifecycle_status = 'ACTIVE'
			ORDER BY code FOR UPDATE`, projectID)
		if err != nil {
			return fault.DB(err)
		}
		allActive := []MockupArtifact{}
		for rows.Next() {
			var mk MockupArtifact
			var rawC []byte
			if err = rows.Scan(&mk.ID, &mk.ProjectID, &mk.Code, &mk.Title, &mk.AssetKind, &mk.LifecycleStatus,
				&mk.FigcraftPath, &mk.FigcraftPage, &mk.FigcraftNodeID, &mk.ExternalURL,
				&rawC, &mk.Version, &mk.UpdatedAt); err != nil {
				rows.Close()
				return fault.DB(err)
			}
			mk.UIStateContract = map[string]string{}
			_ = json.Unmarshal(rawC, &mk.UIStateContract)
			allActive = append(allActive, mk)
		}
		rows.Close()
		if err = rows.Err(); err != nil {
			return fault.DB(err)
		}

		candidates := []MockupArtifact{}
		for _, mk := range allActive {
			if in.OldFigcraftPath != "" {
				if strings.EqualFold(strings.TrimSpace(mk.FigcraftPath), in.OldFigcraftPath) {
					candidates = append(candidates, mk)
				}
			} else {
				if _, okCode := in.NodeMappings[mk.Code]; okCode {
					candidates = append(candidates, mk)
				} else if mk.FigcraftNodeID != "" {
					if _, okNode := in.NodeMappings[mk.FigcraftNodeID]; okNode {
						candidates = append(candidates, mk)
					}
				}
			}
		}
		if len(candidates) == 0 {
			res.Conflicts = append(res.Conflicts, DesignMigrationConflict{
				EntityType: "MOCKUP",
				EntityCode: in.OldFigcraftPath,
				Code:       "NO_MATCHING_MOCKUPS",
				Reason:     "Tidak ada mockup ACTIVE yang cocok dengan path/pemetaan yang diberikan.",
			})
			return nil
		}

		resolvedNode := map[string]string{}
		matchedSet := map[string]struct{}{}
		for _, mk := range candidates {
			res.MatchedMockups = append(res.MatchedMockups, mk.Code)
			matchedSet[mk.Code] = struct{}{}
			newNode := strings.TrimSpace(in.NodeMappings[mk.Code])
			if newNode == "" && mk.FigcraftNodeID != "" {
				newNode = strings.TrimSpace(in.NodeMappings[mk.FigcraftNodeID])
			}
			if newNode == "" {
				res.Conflicts = append(res.Conflicts, DesignMigrationConflict{
					EntityType: "MOCKUP",
					EntityCode: mk.Code,
					Code:       "MISSING_NODE_MAPPING",
					Reason:     fmt.Sprintf("Node tujuan FigCraft belum dipetakan untuk %s (node lama: %s).", mk.Code, orDash(mk.FigcraftNodeID)),
				})
			} else {
				resolvedNode[mk.Code] = newNode
			}
			if expVer, check := in.ExpectedMockupVersions[mk.Code]; check && expVer > 0 && mk.Version != expVer {
				res.Conflicts = append(res.Conflicts, DesignMigrationConflict{
					EntityType: "MOCKUP",
					EntityCode: mk.Code,
					Code:       "VERSION_CONFLICT",
					Reason:     fmt.Sprintf("Versi mockup %s berubah (diharapkan v%d, server v%d).", mk.Code, expVer, mk.Version),
				})
			}
		}

		tasks, err := p.loadTasks(ctx, tx, projectID)
		if err != nil {
			return err
		}
		for _, t := range tasks {
			linked := false
			for _, mc := range t.MockupCodes {
				if _, hit := matchedSet[mc]; hit {
					linked = true
					break
				}
			}
			if !linked {
				continue
			}
			res.AffectedTasks = append(res.AffectedTasks, t.Code)
			if expVer, check := in.ExpectedTaskVersions[t.Code]; check && expVer > 0 && t.Version != expVer {
				res.Conflicts = append(res.Conflicts, DesignMigrationConflict{
					EntityType: "TASK",
					EntityCode: t.Code,
					Code:       "VERSION_CONFLICT",
					Reason:     fmt.Sprintf("Versi kartu %s berubah sebelum migrasi (diharapkan v%d, server v%d).", t.Code, expVer, t.Version),
				})
			}
		}
		sort.Strings(res.AffectedTasks)

		if in.DryRun || len(res.Conflicts) > 0 {
			return nil
		}

		for _, mk := range candidates {
			newNode := resolvedNode[mk.Code]
			if err = tx.QueryRow(ctx, `
				UPDATE mk_mockup_artifacts
				SET figcraft_path = $2, figcraft_node_id = $3, version = version + 1, updated_at = now()
				WHERE id = $1::uuid
				RETURNING version, updated_at`,
				mk.ID, in.NewFigcraftPath, newNode,
			).Scan(&mk.Version, &mk.UpdatedAt); err != nil {
				return fault.DB(err)
			}
			mk.FigcraftPath = in.NewFigcraftPath
			mk.FigcraftNodeID = newNode
			if newNode != "" {
				mk.FigcraftURI = "figcraft://node/" + newNode
			}
			if err = markApprovalStaleTx(ctx, tx, projectID, ApprovalKindMockup, mk.Code, mk.Version); err != nil {
				return err
			}
			res.UpdatedMockups = append(res.UpdatedMockups, mk)
		}
		res.Applied = true
		_, err = tx.Exec(ctx, `
			INSERT INTO mk_agent_audit_logs (project_id, api_key_prefix, actor_label, action_or_tool, entity_code, outcome_status, summary)
			VALUES ($1::uuid, $2, $3, 'mockup.migrate', $4, 'MIGRATED', $5)`,
			projectID, in.APIKeyPrefix, in.ActorLabel, fmt.Sprintf("%d mockups", len(res.UpdatedMockups)), "Migrated FigCraft links to "+in.NewFigcraftPath)
		return fault.DB(err)
	})
	return res, err
}

func (p *PostgresRepository) ApproveArtifact(ctx context.Context, projectID string, in ApproveArtifactInput) (ArtifactApproval, error) {
	var out ArtifactApproval
	err := db.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		var currentVer int
		var qErr error
		switch in.ArtifactKind {
		case ApprovalKindDocument:
			qErr = tx.QueryRow(ctx, `SELECT current_version FROM mk_spec_documents WHERE project_id = $1::uuid AND slug = $2`, projectID, in.ArtifactCode).Scan(&currentVer)
		case ApprovalKindMockup:
			qErr = tx.QueryRow(ctx, `SELECT version FROM mk_mockup_artifacts WHERE project_id = $1::uuid AND code = $2`, projectID, in.ArtifactCode).Scan(&currentVer)
		case ApprovalKindERD:
			qErr = tx.QueryRow(ctx, `SELECT version FROM mk_erd_entities WHERE project_id = $1::uuid AND code = $2`, projectID, in.ArtifactCode).Scan(&currentVer)
		default:
			return fault.New(fault.Invalid, "Unsupported artifact kind")
		}
		if errors.Is(qErr, pgx.ErrNoRows) {
			return fault.New(fault.Missing, fmt.Sprintf("%s %s not found", in.ArtifactKind, in.ArtifactCode))
		}
		if qErr != nil {
			return fault.DB(qErr)
		}
		if in.ExpectedVersion > 0 && in.ExpectedVersion != currentVer {
			return fault.New(fault.Duplicate, fmt.Sprintf("Artifact %s %s is at v%d, expected v%d", in.ArtifactKind, in.ArtifactCode, currentVer, in.ExpectedVersion))
		}
		var approverPtr *string
		if strings.TrimSpace(in.ApproverUserID) != "" {
			approverPtr = &in.ApproverUserID
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO mk_artifact_approvals (project_id, artifact_kind, artifact_code, approved_version, current_version, status, approver_user_id, approver_label, note)
			VALUES ($1::uuid, $2, $3, $4, $4, 'APPROVED', $5::uuid, $6, $7)
			ON CONFLICT (project_id, artifact_kind, artifact_code) DO UPDATE
			SET approved_version = EXCLUDED.approved_version,
			    current_version = EXCLUDED.current_version,
			    status = 'APPROVED',
			    approver_user_id = EXCLUDED.approver_user_id,
			    approver_label = EXCLUDED.approver_label,
			    note = EXCLUDED.note,
			    updated_at = now()
			RETURNING id::text, project_id::text, artifact_kind, artifact_code,
			          approved_version, current_version, status,
			          COALESCE(approver_user_id::text, ''), approver_label, note,
			          created_at, updated_at`,
			projectID, in.ArtifactKind, in.ArtifactCode, currentVer, approverPtr, in.ApproverLabel, in.Note,
		).Scan(&out.ID, &out.ProjectID, &out.ArtifactKind, &out.ArtifactCode,
			&out.ApprovedVersion, &out.CurrentVersion, &out.Status,
			&out.ApproverUserID, &out.ApproverLabel, &out.Note,
			&out.CreatedAt, &out.UpdatedAt); err != nil {
			return fault.DB(err)
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO mk_agent_audit_logs (project_id, api_key_prefix, actor_label, action_or_tool, entity_code, outcome_status, summary)
			VALUES ($1::uuid, '', $2, 'artifact.approve', $3, 'APPROVED', $4)`,
			projectID, in.ApproverLabel, in.ArtifactKind+":"+in.ArtifactCode, fmt.Sprintf("Approved v%d", currentVer))
		return fault.DB(err)
	})
	return out, err
}

func (p *PostgresRepository) BulkEditTasks(ctx context.Context, projectID string, in BulkEditTasksInput) (BulkEditResult, error) {
	res := BulkEditResult{
		DryRun:       in.DryRun,
		Mode:         in.Mode,
		Items:        make([]BulkEditItemResult, 0, len(in.Items)),
		UpdatedTasks: []Task{},
	}
	err := db.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		// Lock project row to serialize bulk updates cleanly against concurrent edits.
		var pid string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM mk_projects WHERE id = $1::uuid FOR UPDATE`, projectID).Scan(&pid); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fault.New(fault.Missing, "Project not found")
			}
			return fault.DB(err)
		}
		tasks, err := p.loadTasks(ctx, tx, projectID)
		if err != nil {
			return err
		}
		byCode := make(map[string]Task, len(tasks))
		for _, t := range tasks {
			byCode[t.Code] = t
		}

		staged := make([]Task, 0, len(in.Items))
		seen := map[string]struct{}{}
		for _, item := range in.Items {
			code := strings.ToUpper(strings.TrimSpace(item.TaskCode))
			if _, dup := seen[code]; dup {
				res.ConflictCount++
				res.Items = append(res.Items, BulkEditItemResult{
					TaskCode: code,
					Ok:       false,
					Code:     "DUPLICATE_ITEM",
					Reason:   "Kartu muncul lebih dari satu kali dalam batch edit massal.",
				})
				continue
			}
			seen[code] = struct{}{}
			cur, found := byCode[code]
			next, errRes := validateBulkItem(item, cur, found)
			if errRes != nil {
				res.ConflictCount++
				res.Items = append(res.Items, *errRes)
				continue
			}
			staged = append(staged, next)
			res.Items = append(res.Items, BulkEditItemResult{
				TaskCode:      cur.Code,
				Ok:            true,
				Applied:       false,
				ServerVersion: cur.Version,
			})
		}

		if in.DryRun {
			return nil
		}
		if in.Mode == BulkModeAtomic && res.ConflictCount > 0 {
			res.RolledBack = true
			return nil
		}

		appliedByCode := map[string]Task{}
		for _, next := range staged {
			lblB, _ := json.Marshal(next.Labels)
			var assigneePtr *string
			if strings.TrimSpace(next.AssigneeUserID) != "" {
				assigneePtr = &next.AssigneeUserID
			}
			if err = tx.QueryRow(ctx, `
				UPDATE mk_tasks
				SET priority = $2, sprint_code = $3, epic_code = $4,
				    assignee_user_id = $5::uuid, assignee_label = $6,
				    story_points = $7, labels = $8::jsonb,
				    version = version + 1, updated_at = now()
				WHERE id = $1::uuid
				RETURNING version, updated_at`,
				next.ID, next.Priority, next.SprintCode, next.EpicCode,
				assigneePtr, next.AssigneeLabel, next.StoryPoints, string(lblB),
			).Scan(&next.Version, &next.UpdatedAt); err != nil {
				return fault.DB(err)
			}
			appliedByCode[next.Code] = next
			res.UpdatedTasks = append(res.UpdatedTasks, next)
			res.AppliedCount++
		}
		for i := range res.Items {
			if updated, ok := appliedByCode[res.Items[i].TaskCode]; ok {
				res.Items[i].Applied = true
				res.Items[i].ServerVersion = updated.Version
			}
		}
		slices.SortFunc(res.UpdatedTasks, func(a, b Task) int { return strings.Compare(a.Code, b.Code) })
		if res.AppliedCount > 0 {
			_, err = tx.Exec(ctx, `
				INSERT INTO mk_agent_audit_logs (project_id, api_key_prefix, actor_label, action_or_tool, entity_code, outcome_status, summary)
				VALUES ($1::uuid, $2, $3, 'tasks.bulk_edit', $4, $5, $6)`,
				projectID, in.APIKeyPrefix, in.ActorLabel, fmt.Sprintf("%d tasks", res.AppliedCount), in.Mode, fmt.Sprintf("Applied %d bulk edits (%d conflicts)", res.AppliedCount, res.ConflictCount))
			return fault.DB(err)
		}
		return nil
	})
	return res, err
}
