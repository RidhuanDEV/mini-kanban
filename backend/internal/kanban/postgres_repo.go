package kanban

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"minikanban/backend/internal/db"
	"minikanban/backend/internal/fault"
)

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (p *PostgresRepository) ListProjects(ctx context.Context, userID string) ([]Project, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT id::text, owner_user_id::text, code, name, description, wip_limit,
		       figcraft_dir, require_figcraft_on_ui, repo_url, default_branch,
		       default_dod_template, lease_ttl_minutes, custom_labels,
		       created_at, updated_at,
		       (SELECT count(*) FROM mk_tasks t WHERE t.project_id = mk_projects.id),
		       (SELECT count(*) FROM mk_adrs a WHERE a.project_id = mk_projects.id AND a.status = 'ACCEPTED'),
		       (SELECT count(*) FROM mk_tasks t WHERE t.project_id = mk_projects.id AND (t.drift_status <> 'CLEAN' OR t.status = 'BLOCKED'))
		FROM mk_projects
		WHERE EXISTS (
			SELECT 1 FROM mk_project_members m
			WHERE m.project_id = mk_projects.id AND m.user_id = $1::uuid
		)
		ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, fault.DB(err)
	}
	defer rows.Close()
	out := []Project{}
	for rows.Next() {
		var item Project
		var dodB, labelsB []byte
		if err = rows.Scan(&item.ID, &item.OwnerUserID, &item.Code, &item.Name, &item.Description, &item.WipLimit,
			&item.FigcraftDir, &item.RequireFigcraftOnUI, &item.RepoURL, &item.DefaultBranch,
			&dodB, &item.LeaseTTLMinutes, &labelsB,
			&item.CreatedAt, &item.UpdatedAt, &item.TaskCount, &item.ActiveADRs, &item.DriftCount); err != nil {
			return nil, fault.DB(err)
		}
		item.DefaultDodTemplate = []string{}
		item.CustomLabels = []string{}
		_ = json.Unmarshal(dodB, &item.DefaultDodTemplate)
		_ = json.Unmarshal(labelsB, &item.CustomLabels)
		out = append(out, item)
	}
	return out, fault.DB(rows.Err())
}

func (p *PostgresRepository) CreateProject(ctx context.Context, ownerUserID string, in CreateProjectInput) (Project, error) {
	var created Project
	reqUI := true
	if in.RequireFigcraftOnUI != nil {
		reqUI = *in.RequireFigcraftOnUI
	}
	dodTpl := in.DefaultDodTemplate
	if dodTpl == nil {
		dodTpl = []string{}
	}
	labels := in.CustomLabels
	if labels == nil {
		labels = []string{}
	}
	dodB, _ := json.Marshal(dodTpl)
	labelsB, _ := json.Marshal(labels)
	err := db.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		var outDodB, outLabelsB []byte
		err := tx.QueryRow(ctx, `
			INSERT INTO mk_projects (owner_user_id, code, name, description, wip_limit, figcraft_dir, require_figcraft_on_ui, repo_url, default_branch, default_dod_template, lease_ttl_minutes, custom_labels)
			VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10::jsonb, $11, $12::jsonb)
			RETURNING id::text, owner_user_id::text, code, name, description, wip_limit, figcraft_dir, require_figcraft_on_ui, repo_url, default_branch, default_dod_template, lease_ttl_minutes, custom_labels, created_at, updated_at`,
			ownerUserID, in.Code, in.Name, in.Description, in.WipLimit, in.FigcraftDir, reqUI, in.RepoURL, in.DefaultBranch, string(dodB), in.LeaseTTLMinutes, string(labelsB),
		).Scan(&created.ID, &created.OwnerUserID, &created.Code, &created.Name, &created.Description, &created.WipLimit,
			&created.FigcraftDir, &created.RequireFigcraftOnUI, &created.RepoURL, &created.DefaultBranch,
			&outDodB, &created.LeaseTTLMinutes, &outLabelsB, &created.CreatedAt, &created.UpdatedAt)
		if err != nil {
			return fault.DB(err)
		}
		created.DefaultDodTemplate = []string{}
		created.CustomLabels = []string{}
		_ = json.Unmarshal(outDodB, &created.DefaultDodTemplate)
		_ = json.Unmarshal(outLabelsB, &created.CustomLabels)
		if _, err = tx.Exec(ctx, `
			INSERT INTO mk_project_members (project_id, user_id, member_role)
			VALUES ($1::uuid, $2::uuid, 'OWNER')
			ON CONFLICT (project_id, user_id) DO NOTHING`, created.ID, ownerUserID); err != nil {
			return fault.DB(err)
		}
		for _, doc := range []struct{ kind, slug, title, body string }{
			{kind: "PRD", slug: "prd", title: "Product Requirements Document — " + in.Name, body: "# PRD — " + in.Name + "\n\nDefinisikan masalah, batas MVP, dan metrik keberhasilan proyek di sini."},
			{kind: "SRS", slug: "srs", title: "Software Requirements Specification — " + in.Name, body: "# SRS — " + in.Name + "\n\nDaftar kebutuhan fungsional atomik (FR-*) dan kriteria Gherkin."},
		} {
			var docID string
			if err = tx.QueryRow(ctx, `
				INSERT INTO mk_spec_documents (project_id, doc_type, slug, title, current_version, content_md)
				VALUES ($1::uuid, $2, $3, $4, 1, $5)
				RETURNING id::text`, created.ID, doc.kind, doc.slug, doc.title, doc.body).Scan(&docID); err != nil {
				return fault.DB(err)
			}
			if _, err = tx.Exec(ctx, `
				INSERT INTO mk_spec_versions (spec_document_id, version, content_md, change_summary, actor_label)
				VALUES ($1::uuid, 1, $2, 'Initial bootstrap document', 'owner')`, docID, doc.body); err != nil {
				return fault.DB(err)
			}
		}
		return nil
	})
	return created, err
}

func (p *PostgresRepository) GetWorkbench(ctx context.Context, userID string, projectID string) (ProjectWorkbench, error) {
	var role string
	err := p.pool.QueryRow(ctx, `
		SELECT member_role FROM mk_project_members
		WHERE project_id = $1::uuid AND user_id = $2::uuid`, projectID, userID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return ProjectWorkbench{}, fault.New(fault.Missing, "Project not found")
	}
	if err != nil {
		return ProjectWorkbench{}, fault.DB(err)
	}
	wb, err := p.GetWorkbenchForProject(ctx, projectID)
	if err != nil {
		return ProjectWorkbench{}, err
	}
	wb.ViewerRole = role
	return wb, nil
}

func (p *PostgresRepository) UpdateProjectSettings(ctx context.Context, projectID string, in UpdateProjectSettingsInput) (Project, error) {
	var out Project
	err := db.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		var dodB, labelsB []byte
		if err := tx.QueryRow(ctx, `
			SELECT id::text, owner_user_id::text, code, name, description, wip_limit,
			       figcraft_dir, require_figcraft_on_ui, repo_url, default_branch,
			       default_dod_template, lease_ttl_minutes, custom_labels,
			       created_at, updated_at
			FROM mk_projects WHERE id = $1::uuid FOR UPDATE`, projectID,
		).Scan(&out.ID, &out.OwnerUserID, &out.Code, &out.Name, &out.Description, &out.WipLimit,
			&out.FigcraftDir, &out.RequireFigcraftOnUI, &out.RepoURL, &out.DefaultBranch,
			&dodB, &out.LeaseTTLMinutes, &labelsB, &out.CreatedAt, &out.UpdatedAt); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fault.New(fault.Missing, "Project not found")
			}
			return fault.DB(err)
		}
		out.DefaultDodTemplate = []string{}
		out.CustomLabels = []string{}
		_ = json.Unmarshal(dodB, &out.DefaultDodTemplate)
		_ = json.Unmarshal(labelsB, &out.CustomLabels)
		if in.UpdateName {
			out.Name = in.Name
		}
		if in.UpdateDescription {
			out.Description = in.Description
		}
		if in.UpdateWipLimit {
			out.WipLimit = in.WipLimit
		}
		if in.UpdateFigcraftDir {
			out.FigcraftDir = in.FigcraftDir
		}
		if in.UpdateRequireFigcraftOnUI {
			out.RequireFigcraftOnUI = in.RequireFigcraftOnUI
		}
		if in.UpdateRepoURL {
			out.RepoURL = in.RepoURL
		}
		if in.UpdateDefaultBranch {
			out.DefaultBranch = in.DefaultBranch
		}
		if in.UpdateDefaultDodTemplate {
			out.DefaultDodTemplate = in.DefaultDodTemplate
			if out.DefaultDodTemplate == nil {
				out.DefaultDodTemplate = []string{}
			}
		}
		if in.UpdateLeaseTTLMinutes {
			out.LeaseTTLMinutes = in.LeaseTTLMinutes
		}
		if in.UpdateCustomLabels {
			out.CustomLabels = in.CustomLabels
			if out.CustomLabels == nil {
				out.CustomLabels = []string{}
			}
		}
		newDodB, _ := json.Marshal(out.DefaultDodTemplate)
		newLabelsB, _ := json.Marshal(out.CustomLabels)
		if err := tx.QueryRow(ctx, `
			UPDATE mk_projects
			SET name = $2, description = $3, wip_limit = $4,
			    figcraft_dir = $5, require_figcraft_on_ui = $6,
			    repo_url = $7, default_branch = $8,
			    default_dod_template = $9::jsonb, lease_ttl_minutes = $10,
			    custom_labels = $11::jsonb, updated_at = now()
			WHERE id = $1::uuid
			RETURNING updated_at`,
			projectID, out.Name, out.Description, out.WipLimit,
			out.FigcraftDir, out.RequireFigcraftOnUI,
			out.RepoURL, out.DefaultBranch,
			string(newDodB), out.LeaseTTLMinutes, string(newLabelsB),
		).Scan(&out.UpdatedAt); err != nil {
			return fault.DB(err)
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO mk_agent_audit_logs (project_id, api_key_prefix, actor_label, action_or_tool, entity_code, outcome_status, summary)
			VALUES ($1::uuid, $2, $3, 'project.updateSettings', $4, 'UPDATED', 'Updated per-project settings')`,
			projectID, in.APIKeyPrefix, in.ActorLabel, out.Code)
		return fault.DB(err)
	})
	return out, err
}

func (p *PostgresRepository) GetWorkbenchForProject(ctx context.Context, projectID string) (ProjectWorkbench, error) {
	var wb ProjectWorkbench
	var dodB, labelsB []byte
	err := p.pool.QueryRow(ctx, `
		SELECT id::text, owner_user_id::text, code, name, description, wip_limit,
		       figcraft_dir, require_figcraft_on_ui, repo_url, default_branch,
		       default_dod_template, lease_ttl_minutes, custom_labels,
		       created_at, updated_at,
		       (SELECT count(*) FROM mk_tasks t WHERE t.project_id = mk_projects.id),
		       (SELECT count(*) FROM mk_adrs a WHERE a.project_id = mk_projects.id AND a.status = 'ACCEPTED'),
		       (SELECT count(*) FROM mk_tasks t WHERE t.project_id = mk_projects.id AND (t.drift_status <> 'CLEAN' OR t.status = 'BLOCKED'))
		FROM mk_projects WHERE id = $1::uuid`, projectID,
	).Scan(&wb.Project.ID, &wb.Project.OwnerUserID, &wb.Project.Code, &wb.Project.Name, &wb.Project.Description, &wb.Project.WipLimit,
		&wb.Project.FigcraftDir, &wb.Project.RequireFigcraftOnUI, &wb.Project.RepoURL, &wb.Project.DefaultBranch,
		&dodB, &wb.Project.LeaseTTLMinutes, &labelsB,
		&wb.Project.CreatedAt, &wb.Project.UpdatedAt, &wb.Project.TaskCount, &wb.Project.ActiveADRs, &wb.Project.DriftCount)
	if errors.Is(err, pgx.ErrNoRows) {
		return ProjectWorkbench{}, fault.New(fault.Missing, "Project not found")
	}
	if err != nil {
		return ProjectWorkbench{}, fault.DB(err)
	}
	wb.Project.DefaultDodTemplate = []string{}
	wb.Project.CustomLabels = []string{}
	_ = json.Unmarshal(dodB, &wb.Project.DefaultDodTemplate)
	_ = json.Unmarshal(labelsB, &wb.Project.CustomLabels)

	wb.Members = []ProjectMember{}
	memRows, err := p.pool.Query(ctx, `
		SELECT m.project_id::text, m.user_id::text, u.email, m.member_role, m.created_at, m.updated_at
		FROM mk_project_members m
		JOIN users u ON u.id = m.user_id
		WHERE m.project_id = $1::uuid
		ORDER BY CASE m.member_role WHEN 'OWNER' THEN 0 WHEN 'ADMIN' THEN 1 WHEN 'MEMBER' THEN 2 ELSE 3 END, u.email`, projectID)
	if err != nil {
		return ProjectWorkbench{}, fault.DB(err)
	}
	for memRows.Next() {
		var mem ProjectMember
		if err = memRows.Scan(&mem.ProjectID, &mem.UserID, &mem.Email, &mem.MemberRole, &mem.CreatedAt, &mem.UpdatedAt); err != nil {
			memRows.Close()
			return ProjectWorkbench{}, fault.DB(err)
		}
		wb.Members = append(wb.Members, mem)
	}
	memRows.Close()

	wb.Documents = []SpecDocument{}
	docRows, err := p.pool.Query(ctx, `SELECT id::text, project_id::text, doc_type, slug, title, current_version, content_md, updated_at FROM mk_spec_documents WHERE project_id = $1::uuid ORDER BY slug`, projectID)
	if err != nil {
		return ProjectWorkbench{}, fault.DB(err)
	}
	for docRows.Next() {
		var d SpecDocument
		if err = docRows.Scan(&d.ID, &d.ProjectID, &d.DocType, &d.Slug, &d.Title, &d.CurrentVersion, &d.ContentMd, &d.UpdatedAt); err != nil {
			docRows.Close()
			return ProjectWorkbench{}, fault.DB(err)
		}
		wb.Documents = append(wb.Documents, d)
	}
	docRows.Close()

	wb.Requirements = []RequirementNode{}
	reqRows, err := p.pool.Query(ctx, `SELECT id::text, project_id::text, code, title, priority, status, invariants_md, gherkin_ac, version, updated_at FROM mk_requirement_nodes WHERE project_id = $1::uuid ORDER BY code`, projectID)
	if err != nil {
		return ProjectWorkbench{}, fault.DB(err)
	}
	for reqRows.Next() {
		var r RequirementNode
		if err = reqRows.Scan(&r.ID, &r.ProjectID, &r.Code, &r.Title, &r.Priority, &r.Status, &r.InvariantsMd, &r.GherkinAc, &r.Version, &r.UpdatedAt); err != nil {
			reqRows.Close()
			return ProjectWorkbench{}, fault.DB(err)
		}
		wb.Requirements = append(wb.Requirements, r)
	}
	reqRows.Close()

	wb.ADRs = []ADR{}
	adrRows, err := p.pool.Query(ctx, `SELECT id::text, project_id::text, code, title, status, version, COALESCE(supersedes_adr_id::text,''), COALESCE(superseded_by_adr_id::text,''), context_md, options_considered, decision_md, consequences_md, updated_at FROM mk_adrs WHERE project_id = $1::uuid ORDER BY code DESC`, projectID)
	if err != nil {
		return ProjectWorkbench{}, fault.DB(err)
	}
	for adrRows.Next() {
		var a ADR
		var rawOpts []byte
		if err = adrRows.Scan(&a.ID, &a.ProjectID, &a.Code, &a.Title, &a.Status, &a.Version, &a.SupersedesAdrID, &a.SupersededByAdrID, &a.ContextMd, &rawOpts, &a.DecisionMd, &a.ConsequencesMd, &a.UpdatedAt); err != nil {
			adrRows.Close()
			return ProjectWorkbench{}, fault.DB(err)
		}
		a.OptionsConsidered = []ADROption{}
		_ = json.Unmarshal(rawOpts, &a.OptionsConsidered)
		wb.ADRs = append(wb.ADRs, a)
	}
	adrRows.Close()

	wb.Mockups = []MockupArtifact{}
	mockRows, err := p.pool.Query(ctx, `SELECT id::text, project_id::text, code, title, asset_kind, figcraft_path, figcraft_page, figcraft_node_id, external_url, ui_state_contract, version, updated_at FROM mk_mockup_artifacts WHERE project_id = $1::uuid ORDER BY code`, projectID)
	if err != nil {
		return ProjectWorkbench{}, fault.DB(err)
	}
	for mockRows.Next() {
		var mk MockupArtifact
		var rawContract []byte
		if err = mockRows.Scan(&mk.ID, &mk.ProjectID, &mk.Code, &mk.Title, &mk.AssetKind, &mk.FigcraftPath, &mk.FigcraftPage, &mk.FigcraftNodeID, &mk.ExternalURL, &rawContract, &mk.Version, &mk.UpdatedAt); err != nil {
			mockRows.Close()
			return ProjectWorkbench{}, fault.DB(err)
		}
		if mk.FigcraftNodeID != "" {
			mk.FigcraftURI = "figcraft://node/" + mk.FigcraftNodeID
		}
		mk.UIStateContract = map[string]string{}
		_ = json.Unmarshal(rawContract, &mk.UIStateContract)
		wb.Mockups = append(wb.Mockups, mk)
	}
	mockRows.Close()

	wb.Tasks, err = p.loadTasks(ctx, p.pool, projectID)
	if err != nil {
		return ProjectWorkbench{}, err
	}
	if err = p.loadScrumAndSpecs(ctx, &wb); err != nil {
		return ProjectWorkbench{}, err
	}
	wb.Metrics = computeSprintMetrics(wb)
	wb.RTM = computeRTM(wb)

	wb.APIKeys = []APIKeyView{}
	keyRows, err := p.pool.Query(ctx, `SELECT id::text, project_id::text, name, key_prefix, scopes, expires_at, revoked_at, last_used_at, created_at FROM mk_api_keys WHERE project_id = $1::uuid ORDER BY created_at DESC`, projectID)
	if err != nil {
		return ProjectWorkbench{}, fault.DB(err)
	}
	for keyRows.Next() {
		var k APIKeyView
		var rawScopes []byte
		if err = keyRows.Scan(&k.ID, &k.ProjectID, &k.Name, &k.KeyPrefix, &rawScopes, &k.ExpiresAt, &k.RevokedAt, &k.LastUsedAt, &k.CreatedAt); err != nil {
			keyRows.Close()
			return ProjectWorkbench{}, fault.DB(err)
		}
		k.Scopes = []string{}
		_ = json.Unmarshal(rawScopes, &k.Scopes)
		wb.APIKeys = append(wb.APIKeys, k)
	}
	keyRows.Close()

	wb.AuditLogs = []AgentAuditEntry{}
	audRows, err := p.pool.Query(ctx, `SELECT id, project_id::text, api_key_prefix, actor_label, action_or_tool, entity_code, outcome_status, summary, created_at FROM mk_agent_audit_logs WHERE project_id = $1::uuid ORDER BY created_at DESC LIMIT 50`, projectID)
	if err != nil {
		return ProjectWorkbench{}, fault.DB(err)
	}
	for audRows.Next() {
		var e AgentAuditEntry
		if err = audRows.Scan(&e.ID, &e.ProjectID, &e.APIKeyPrefix, &e.ActorLabel, &e.ActionOrTool, &e.EntityCode, &e.OutcomeStatus, &e.Summary, &e.CreatedAt); err != nil {
			audRows.Close()
			return ProjectWorkbench{}, fault.DB(err)
		}
		wb.AuditLogs = append(wb.AuditLogs, e)
	}
	audRows.Close()
	return wb, nil
}

type queryRunner interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func (p *PostgresRepository) loadTasks(ctx context.Context, q queryRunner, projectID string) ([]Task, error) {
	rows, err := q.Query(ctx, `
		SELECT id::text, project_id::text, code, task_type, title, description_md, acceptance_criteria_md,
		       status, priority, drift_status, blocked_reason, version, claimed_by_agent, lease_expires_at,
		       COALESCE(assignee_user_id::text,''), assignee_label,
		       epic_code, sprint_code, story_points, depends_on_codes, erd_codes, api_codes, dod_checklist, started_at, completed_at,
		       fr_codes, adr_codes, mockup_codes, labels, touched_files, verification_summary, git_commit_sha, updated_at
		FROM mk_tasks WHERE project_id = $1::uuid ORDER BY created_at ASC`, projectID)
	if err != nil {
		return nil, fault.DB(err)
	}
	defer rows.Close()
	out := []Task{}
	for rows.Next() {
		var t Task
		var depB, erdB, apiB, dodB, frB, adrB, mockB, lblB, fileB []byte
		if err = rows.Scan(&t.ID, &t.ProjectID, &t.Code, &t.TaskType, &t.Title, &t.DescriptionMd, &t.AcceptanceCriteriaMd, &t.Status, &t.Priority, &t.DriftStatus, &t.BlockedReason, &t.Version, &t.ClaimedByAgent, &t.LeaseExpiresAt, &t.AssigneeUserID, &t.AssigneeLabel, &t.EpicCode, &t.SprintCode, &t.StoryPoints, &depB, &erdB, &apiB, &dodB, &t.StartedAt, &t.CompletedAt, &frB, &adrB, &mockB, &lblB, &fileB, &t.VerificationSummary, &t.GitCommitSha, &t.UpdatedAt); err != nil {
			return nil, fault.DB(err)
		}
		t.DependsOnCodes, t.ErdCodes, t.ApiCodes, t.DodChecklist = []string{}, []string{}, []string{}, []ChecklistItem{}
		t.FrCodes, t.AdrCodes, t.MockupCodes, t.Labels, t.TouchedFiles = []string{}, []string{}, []string{}, []string{}, []string{}
		_ = json.Unmarshal(depB, &t.DependsOnCodes)
		_ = json.Unmarshal(erdB, &t.ErdCodes)
		_ = json.Unmarshal(apiB, &t.ApiCodes)
		_ = json.Unmarshal(dodB, &t.DodChecklist)
		_ = json.Unmarshal(frB, &t.FrCodes)
		_ = json.Unmarshal(adrB, &t.AdrCodes)
		_ = json.Unmarshal(mockB, &t.MockupCodes)
		_ = json.Unmarshal(lblB, &t.Labels)
		_ = json.Unmarshal(fileB, &t.TouchedFiles)
		out = append(out, t)
	}
	return out, fault.DB(rows.Err())
}

func (p *PostgresRepository) UpsertDocument(ctx context.Context, projectID string, in UpsertDocInput) (SpecDocument, error) {
	var out SpecDocument
	err := db.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		var currentVer int
		var docID string
		err := tx.QueryRow(ctx, `SELECT id::text, current_version FROM mk_spec_documents WHERE project_id = $1::uuid AND slug = $2 FOR UPDATE`, projectID, in.Slug).Scan(&docID, &currentVer)
		if errors.Is(err, pgx.ErrNoRows) {
			if err = tx.QueryRow(ctx, `
				INSERT INTO mk_spec_documents (project_id, doc_type, slug, title, current_version, content_md)
				VALUES ($1::uuid, $2, $3, $4, 1, $5)
				RETURNING id::text, project_id::text, doc_type, slug, title, current_version, content_md, updated_at`,
				projectID, in.DocType, in.Slug, in.Title, in.ContentMd,
			).Scan(&out.ID, &out.ProjectID, &out.DocType, &out.Slug, &out.Title, &out.CurrentVersion, &out.ContentMd, &out.UpdatedAt); err != nil {
				return fault.DB(err)
			}
			_, err = tx.Exec(ctx, `INSERT INTO mk_spec_versions (spec_document_id, version, content_md, change_summary, actor_label) VALUES ($1::uuid, 1, $2, $3, $4)`, out.ID, in.ContentMd, in.ChangeSummary, in.ActorLabel)
			return fault.DB(err)
		}
		if err != nil {
			return fault.DB(err)
		}
		if in.ExpectedVersion > 0 && currentVer != in.ExpectedVersion {
			return fault.New(fault.Duplicate, fmt.Sprintf("Version conflict: server is at v%d", currentVer))
		}
		nextVer := currentVer + 1
		if err = tx.QueryRow(ctx, `
			UPDATE mk_spec_documents
			SET doc_type = $3, title = $4, content_md = $5, current_version = $6, updated_at = now()
			WHERE id = $1::uuid AND project_id = $2::uuid
			RETURNING id::text, project_id::text, doc_type, slug, title, current_version, content_md, updated_at`,
			docID, projectID, in.DocType, in.Title, in.ContentMd, nextVer,
		).Scan(&out.ID, &out.ProjectID, &out.DocType, &out.Slug, &out.Title, &out.CurrentVersion, &out.ContentMd, &out.UpdatedAt); err != nil {
			return fault.DB(err)
		}
		_, err = tx.Exec(ctx, `INSERT INTO mk_spec_versions (spec_document_id, version, content_md, change_summary, actor_label) VALUES ($1::uuid, $2, $3, $4, $5)`, out.ID, nextVer, in.ContentMd, in.ChangeSummary, in.ActorLabel)
		return fault.DB(err)
	})
	return out, err
}

func (p *PostgresRepository) UpsertRequirement(ctx context.Context, projectID string, in UpsertRequirementInput) (RequirementNode, error) {
	var out RequirementNode
	err := p.pool.QueryRow(ctx, `
		INSERT INTO mk_requirement_nodes (project_id, code, title, priority, invariants_md, gherkin_ac)
		VALUES ($1::uuid, $2, $3, $4, $5, $6)
		ON CONFLICT (project_id, code) DO UPDATE
		SET title = EXCLUDED.title, priority = EXCLUDED.priority, invariants_md = EXCLUDED.invariants_md,
		    gherkin_ac = EXCLUDED.gherkin_ac, version = mk_requirement_nodes.version + 1, updated_at = now()
		RETURNING id::text, project_id::text, code, title, priority, status, invariants_md, gherkin_ac, version, updated_at`,
		projectID, in.Code, in.Title, in.Priority, in.InvariantsMd, in.GherkinAc,
	).Scan(&out.ID, &out.ProjectID, &out.Code, &out.Title, &out.Priority, &out.Status, &out.InvariantsMd, &out.GherkinAc, &out.Version, &out.UpdatedAt)
	return out, fault.DB(err)
}

func (p *PostgresRepository) UpsertMockup(ctx context.Context, projectID string, in UpsertMockupInput) (MockupArtifact, error) {
	var out MockupArtifact
	contractJSON, _ := json.Marshal(in.UIStateContract)
	err := p.pool.QueryRow(ctx, `
		INSERT INTO mk_mockup_artifacts (project_id, code, title, asset_kind, figcraft_path, figcraft_page, figcraft_node_id, external_url, ui_state_contract)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9::jsonb)
		ON CONFLICT (project_id, code) DO UPDATE
		SET title = EXCLUDED.title, asset_kind = EXCLUDED.asset_kind, figcraft_path = EXCLUDED.figcraft_path,
		    figcraft_page = EXCLUDED.figcraft_page, figcraft_node_id = EXCLUDED.figcraft_node_id,
		    external_url = EXCLUDED.external_url, ui_state_contract = EXCLUDED.ui_state_contract,
		    version = mk_mockup_artifacts.version + 1, updated_at = now()
		RETURNING id::text, project_id::text, code, title, asset_kind, figcraft_path, figcraft_page, figcraft_node_id, external_url, version, updated_at`,
		projectID, in.Code, in.Title, in.AssetKind, in.FigcraftPath, in.FigcraftPage, in.FigcraftNodeID, in.ExternalURL, string(contractJSON),
	).Scan(&out.ID, &out.ProjectID, &out.Code, &out.Title, &out.AssetKind, &out.FigcraftPath, &out.FigcraftPage, &out.FigcraftNodeID, &out.ExternalURL, &out.Version, &out.UpdatedAt)
	if out.FigcraftNodeID != "" {
		out.FigcraftURI = "figcraft://node/" + out.FigcraftNodeID
	}
	out.UIStateContract = in.UIStateContract
	return out, fault.DB(err)
}

func (p *PostgresRepository) CreateADR(ctx context.Context, projectID string, in CreateADRInput) (ADR, error) {
	var out ADR
	err := db.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		var seq int
		if err := tx.QueryRow(ctx, `UPDATE mk_projects SET next_adr_seq = next_adr_seq + 1 WHERE id = $1::uuid RETURNING next_adr_seq - 1`, projectID).Scan(&seq); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fault.New(fault.Missing, "Project not found")
			}
			return fault.DB(err)
		}
		var supPtr *string
		if in.SupersedesAdrID != "" {
			var status string
			if err := tx.QueryRow(ctx, `SELECT status FROM mk_adrs WHERE id = $1::uuid AND project_id = $2::uuid`, in.SupersedesAdrID, projectID).Scan(&status); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return fault.New(fault.Missing, "Target superseded ADR not found")
				}
				return fault.DB(err)
			}
			if status != "ACCEPTED" {
				return fault.New(fault.Duplicate, "Only an ACCEPTED ADR can be superseded")
			}
			supPtr = &in.SupersedesAdrID
		}
		optsJSON, _ := json.Marshal(in.OptionsConsidered)
		code := fmt.Sprintf("ADR-%03d", seq)
		if err := tx.QueryRow(ctx, `
			INSERT INTO mk_adrs (project_id, code, title, status, supersedes_adr_id, context_md, options_considered, decision_md, consequences_md)
			VALUES ($1::uuid, $2, $3, $4, $5::uuid, $6, $7::jsonb, $8, $9)
			RETURNING id::text, project_id::text, code, title, status, version, COALESCE(supersedes_adr_id::text,''), COALESCE(superseded_by_adr_id::text,''), context_md, decision_md, consequences_md, updated_at`,
			projectID, code, in.Title, in.Status, supPtr, in.ContextMd, string(optsJSON), in.DecisionMd, in.ConsequencesMd,
		).Scan(&out.ID, &out.ProjectID, &out.Code, &out.Title, &out.Status, &out.Version, &out.SupersedesAdrID, &out.SupersededByAdrID, &out.ContextMd, &out.DecisionMd, &out.ConsequencesMd, &out.UpdatedAt); err != nil {
			return fault.DB(err)
		}
		out.OptionsConsidered = in.OptionsConsidered
		return nil
	})
	return out, err
}

func (p *PostgresRepository) AcceptADRAndApplyImpact(ctx context.Context, projectID string, adrID string, approverUserID string, idempotencyKey string, actorLabel string, apiKeyPrefix string) (ADRAcceptOutcome, error) {
	var outcome ADRAcceptOutcome
	outcome.SpawnedTaskCodes = []string{}
	outcome.BlockedTaskCodes = []string{}
	err := db.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		var adr ADR
		var rawOpts []byte
		query := `SELECT id::text, project_id::text, code, title, status, version, COALESCE(supersedes_adr_id::text,''), context_md, options_considered, decision_md, consequences_md, updated_at FROM mk_adrs WHERE project_id = $1::uuid AND (id::text = $2 OR code = $2) FOR UPDATE`
		if err := tx.QueryRow(ctx, query, projectID, adrID).Scan(&adr.ID, &adr.ProjectID, &adr.Code, &adr.Title, &adr.Status, &adr.Version, &adr.SupersedesAdrID, &adr.ContextMd, &rawOpts, &adr.DecisionMd, &adr.ConsequencesMd, &adr.UpdatedAt); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fault.New(fault.Missing, "ADR not found")
			}
			return fault.DB(err)
		}
		_ = json.Unmarshal(rawOpts, &adr.OptionsConsidered)
		if idempotencyKey != "" {
			var reportID, oldADRCode string
			var rawImpact []byte
			rErr := tx.QueryRow(ctx, `
				SELECT r.id::text, o.code, r.impact_summary
				FROM mk_adr_impact_reports r
				JOIN mk_adrs o ON o.id = r.old_adr_id
				WHERE r.project_id = $1::uuid AND r.idempotency_key = $2`,
				projectID, idempotencyKey,
			).Scan(&reportID, &oldADRCode, &rawImpact)
			if rErr == nil {
				var preview ADRImpactPreview
				_ = json.Unmarshal(rawImpact, &preview)
				outcome.ADR = adr
				outcome.SupersededADRCode = oldADRCode
				outcome.Impact = preview
				rows, qErr := tx.Query(ctx, `SELECT code FROM mk_tasks WHERE source_impact_report_id = $1::uuid ORDER BY created_at ASC`, reportID)
				if qErr != nil {
					return fault.DB(qErr)
				}
				for rows.Next() {
					var code string
					if sErr := rows.Scan(&code); sErr != nil {
						rows.Close()
						return fault.DB(sErr)
					}
					outcome.SpawnedTaskCodes = append(outcome.SpawnedTaskCodes, code)
				}
				rows.Close()
				if err := rows.Err(); err != nil {
					return fault.DB(err)
				}
				for _, item := range preview.ImpactedTasks {
					if item.PlannedAct == "BLOCK_ACTIVE_WIP" {
						outcome.BlockedTaskCodes = append(outcome.BlockedTaskCodes, item.TaskCode)
					}
				}
				return nil
			}
			if !errors.Is(rErr, pgx.ErrNoRows) {
				return fault.DB(rErr)
			}
		}
		if adr.Status == "ACCEPTED" || adr.Status == "SUPERSEDED" {
			return fault.New(fault.Duplicate, "ADR is already finalized")
		}
		var reportID *string
		if adr.SupersedesAdrID != "" {
			var oldADR ADR
			if err := tx.QueryRow(ctx, `SELECT id::text, code, title, status FROM mk_adrs WHERE id = $1::uuid AND project_id = $2::uuid FOR UPDATE`, adr.SupersedesAdrID, projectID).Scan(&oldADR.ID, &oldADR.Code, &oldADR.Title, &oldADR.Status); err != nil {
				return fault.DB(err)
			}
			if oldADR.Status != "ACCEPTED" {
				return fault.New(fault.Duplicate, "Old ADR is already superseded or inactive")
			}
			tasks, err := p.loadTasks(ctx, tx, projectID)
			if err != nil {
				return err
			}
			preview := computeImpactPreview(adr, oldADR, tasks)
			outcome.Impact = preview
			outcome.SupersededADRCode = oldADR.Code
			if _, err = tx.Exec(ctx, `UPDATE mk_adrs SET status = 'SUPERSEDED', superseded_by_adr_id = $2::uuid, version = version + 1, updated_at = now() WHERE id = $1::uuid`, oldADR.ID, adr.ID); err != nil {
				return fault.DB(err)
			}
			previewJSON, _ := json.Marshal(preview)
			idem := idempotencyKey
			if idem == "" {
				idem = "accept-" + adr.ID
			}
			var rID string
			if err = tx.QueryRow(ctx, `INSERT INTO mk_adr_impact_reports (project_id, old_adr_id, new_adr_id, idempotency_key, impact_summary) VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5::jsonb) RETURNING id::text`, projectID, oldADR.ID, adr.ID, idem, string(previewJSON)).Scan(&rID); err != nil {
				return fault.DB(err)
			}
			reportID = &rID

			for _, existing := range tasks {
				if !slices.Contains(existing.AdrCodes, oldADR.Code) {
					continue
				}
				switch existing.Status {
				case "DONE", "IN_REVIEW":
					if _, err = tx.Exec(ctx, `UPDATE mk_tasks SET drift_status = 'ADR_OUTDATED', version = version + 1, updated_at = now() WHERE id = $1::uuid`, existing.ID); err != nil {
						return fault.DB(err)
					}
					var seq int
					if err = tx.QueryRow(ctx, `UPDATE mk_projects SET next_task_seq = next_task_seq + 1 WHERE id = $1::uuid RETURNING next_task_seq - 1`, projectID).Scan(&seq); err != nil {
						return fault.DB(err)
					}
					refCode := fmt.Sprintf("TASK-%d", seq)
					frB, _ := json.Marshal(existing.FrCodes)
					adrB, _ := json.Marshal(replaceCode(existing.AdrCodes, oldADR.Code, adr.Code))
					mockB, _ := json.Marshal(existing.MockupCodes)
					fileB, _ := json.Marshal(existing.TouchedFiles)
					title := fmt.Sprintf("Refactor %s: migrasi %s ke %s (%s)", existing.Code, oldADR.Code, adr.Code, adr.Title)
					desc := fmt.Sprintf("Tiket REFACTOR otomatis akibat perubahan ADR %s -> %s dari tiket %s.", oldADR.Code, adr.Code, existing.Code)
					ac := fmt.Sprintf("Patuhi %s dan bersihkan ketergantungan pada %s.", adr.Code, oldADR.Code)
					if _, err = tx.Exec(ctx, `
						INSERT INTO mk_tasks (project_id, code, task_type, title, description_md, acceptance_criteria_md, status, priority, source_impact_report_id, fr_codes, adr_codes, mockup_codes, touched_files)
						VALUES ($1::uuid, $2, 'REFACTOR', $3, $4, $5, 'BACKLOG', 'P0', $6::uuid, $7::jsonb, $8::jsonb, $9::jsonb, $10::jsonb)`,
						projectID, refCode, title, desc, ac, reportID, string(frB), string(adrB), string(mockB), string(fileB)); err != nil {
						return fault.DB(err)
					}
					outcome.SpawnedTaskCodes = append(outcome.SpawnedTaskCodes, refCode)
				case "IN_PROGRESS":
					reason := fmt.Sprintf("BLOCKED_BY_ADR_SUPERSESSION: %s digantikan oleh %s", oldADR.Code, adr.Code)
					if _, err = tx.Exec(ctx, `UPDATE mk_tasks SET status = 'BLOCKED', drift_status = 'ADR_OUTDATED', blocked_reason = $2, claimed_by_agent = '', lease_expires_at = NULL, version = version + 1, updated_at = now() WHERE id = $1::uuid`, existing.ID, reason); err != nil {
						return fault.DB(err)
					}
					outcome.BlockedTaskCodes = append(outcome.BlockedTaskCodes, existing.Code)
				case "BACKLOG", "READY":
					adrB, _ := json.Marshal(replaceCode(existing.AdrCodes, oldADR.Code, adr.Code))
					if _, err = tx.Exec(ctx, `UPDATE mk_tasks SET adr_codes = $2::jsonb, drift_status = 'SPEC_UPDATED', version = version + 1, updated_at = now() WHERE id = $1::uuid`, existing.ID, string(adrB)); err != nil {
						return fault.DB(err)
					}
				}
			}
		}
		var approverPtr *string
		if approverUserID != "" {
			approverPtr = &approverUserID
		}
		if err := tx.QueryRow(ctx, `UPDATE mk_adrs SET status = 'ACCEPTED', approved_by_user_id = $2::uuid, approved_at = now(), version = version + 1, updated_at = now() WHERE id = $1::uuid RETURNING version, updated_at`, adr.ID, approverPtr).Scan(&adr.Version, &adr.UpdatedAt); err != nil {
			return fault.DB(err)
		}
		adr.Status = "ACCEPTED"
		outcome.ADR = adr
		_, err := tx.Exec(ctx, `INSERT INTO mk_agent_audit_logs (project_id, api_key_prefix, actor_label, action_or_tool, entity_code, outcome_status, summary) VALUES ($1::uuid, $2, $3, 'adr.accept', $4, 'ACCEPTED', $5)`,
			projectID, apiKeyPrefix, actorLabel, adr.Code, fmt.Sprintf("Spawned %d refactor tasks, blocked %d WIP tasks", len(outcome.SpawnedTaskCodes), len(outcome.BlockedTaskCodes)))
		return fault.DB(err)
	})
	return outcome, err
}

func (p *PostgresRepository) CreateTask(ctx context.Context, projectID string, in CreateTaskInput, actorLabel string, apiKeyPrefix string) (Task, error) {
	var out Task
	err := db.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		var seq int
		if err := tx.QueryRow(ctx, `UPDATE mk_projects SET next_task_seq = next_task_seq + 1 WHERE id = $1::uuid RETURNING next_task_seq - 1`, projectID).Scan(&seq); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fault.New(fault.Missing, "Project not found")
			}
			return fault.DB(err)
		}
		code := fmt.Sprintf("TASK-%d", seq)
		frB, _ := json.Marshal(dedupStrings(in.FrCodes))
		adrB, _ := json.Marshal(dedupStrings(in.AdrCodes))
		mockB, _ := json.Marshal(dedupStrings(in.MockupCodes))
		lblB, _ := json.Marshal(dedupStrings(in.Labels))
		var assigneePtr *string
		if in.AssigneeUserID != "" {
			assigneePtr = &in.AssigneeUserID
		}
		depB, _ := json.Marshal(dedupStrings(in.DependsOnCodes))
		erdB, _ := json.Marshal(dedupStrings(in.ErdCodes))
		apiB, _ := json.Marshal(dedupStrings(in.ApiCodes))
		dodClean := cloneChecklist(in.DodChecklist)
		dodB, _ := json.Marshal(dodClean)
		if err := tx.QueryRow(ctx, `
			INSERT INTO mk_tasks (project_id, code, task_type, title, description_md, acceptance_criteria_md, status, priority, assignee_user_id, assignee_label, epic_code, sprint_code, story_points, depends_on_codes, erd_codes, api_codes, dod_checklist, fr_codes, adr_codes, mockup_codes, labels)
			VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9::uuid, $10, $11, $12, $13, $14::jsonb, $15::jsonb, $16::jsonb, $17::jsonb, $18::jsonb, $19::jsonb, $20::jsonb, $21::jsonb)
			RETURNING id::text, project_id::text, code, task_type, title, description_md, acceptance_criteria_md, status, priority, drift_status, version, COALESCE(assignee_user_id::text,''), assignee_label, epic_code, sprint_code, story_points, updated_at`,
			projectID, code, in.TaskType, in.Title, in.DescriptionMd, in.AcceptanceCriteriaMd, in.Status, in.Priority, assigneePtr, in.AssigneeLabel, in.EpicCode, in.SprintCode, in.StoryPoints, string(depB), string(erdB), string(apiB), string(dodB), string(frB), string(adrB), string(mockB), string(lblB),
		).Scan(&out.ID, &out.ProjectID, &out.Code, &out.TaskType, &out.Title, &out.DescriptionMd, &out.AcceptanceCriteriaMd, &out.Status, &out.Priority, &out.DriftStatus, &out.Version, &out.AssigneeUserID, &out.AssigneeLabel, &out.EpicCode, &out.SprintCode, &out.StoryPoints, &out.UpdatedAt); err != nil {
			return fault.DB(err)
		}
		out.DependsOnCodes = dedupStrings(in.DependsOnCodes)
		out.ErdCodes = dedupStrings(in.ErdCodes)
		out.ApiCodes = dedupStrings(in.ApiCodes)
		out.DodChecklist = dodClean
		out.FrCodes = dedupStrings(in.FrCodes)
		out.AdrCodes = dedupStrings(in.AdrCodes)
		out.MockupCodes = dedupStrings(in.MockupCodes)
		out.Labels = dedupStrings(in.Labels)
		out.TouchedFiles = []string{}
		_, err := tx.Exec(ctx, `INSERT INTO mk_agent_audit_logs (project_id, api_key_prefix, actor_label, action_or_tool, entity_code, outcome_status, summary) VALUES ($1::uuid, $2, $3, 'task.create', $4, $5, $6)`, projectID, apiKeyPrefix, actorLabel, code, in.Status, in.Title)
		return fault.DB(err)
	})
	return out, err
}

func (p *PostgresRepository) ClaimTaskLease(ctx context.Context, projectID string, taskCodeOrID string, agentLabel string, apiKeyID string, apiKeyPrefix string, leaseUntil time.Time) (Task, error) {
	var out Task
	err := db.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		var depB, erdB, apiB, dodB, frB, adrB, mockB, lblB, fileB []byte
		upper := strings.ToUpper(strings.TrimSpace(taskCodeOrID))
		err := tx.QueryRow(ctx, `
			SELECT id::text, project_id::text, code, task_type, title, description_md, acceptance_criteria_md,
			       status, priority, drift_status, blocked_reason, version, claimed_by_agent, lease_expires_at,
			       COALESCE(assignee_user_id::text,''), assignee_label,
			       epic_code, sprint_code, story_points, depends_on_codes, erd_codes, api_codes, dod_checklist, started_at, completed_at,
			       fr_codes, adr_codes, mockup_codes, labels, touched_files, verification_summary, git_commit_sha, updated_at
			FROM mk_tasks WHERE project_id = $1::uuid AND (id::text = $2 OR code = $3) FOR UPDATE`,
			projectID, taskCodeOrID, upper,
		).Scan(&out.ID, &out.ProjectID, &out.Code, &out.TaskType, &out.Title, &out.DescriptionMd, &out.AcceptanceCriteriaMd, &out.Status, &out.Priority, &out.DriftStatus, &out.BlockedReason, &out.Version, &out.ClaimedByAgent, &out.LeaseExpiresAt, &out.AssigneeUserID, &out.AssigneeLabel, &out.EpicCode, &out.SprintCode, &out.StoryPoints, &depB, &erdB, &apiB, &dodB, &out.StartedAt, &out.CompletedAt, &frB, &adrB, &mockB, &lblB, &fileB, &out.VerificationSummary, &out.GitCommitSha, &out.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return fault.New(fault.Missing, "Task not found")
		}
		if err != nil {
			return fault.DB(err)
		}
		now := time.Now().UTC()
		if out.Status == "BLOCKED" {
			return fault.New(fault.Duplicate, "Task is BLOCKED: "+out.BlockedReason)
		}
		if out.Status == "DONE" || out.Status == "CANCELLED" {
			return fault.New(fault.Duplicate, "Task is already completed")
		}
		if out.LeaseExpiresAt != nil && out.LeaseExpiresAt.After(now) && out.ClaimedByAgent != "" && out.ClaimedByAgent != agentLabel {
			return fault.New(fault.Duplicate, fmt.Sprintf("Task lease active by %s until %s", out.ClaimedByAgent, out.LeaseExpiresAt.Format(time.RFC3339)))
		}
		var keyPtr *string
		if apiKeyID != "" {
			keyPtr = &apiKeyID
		}
		if err = tx.QueryRow(ctx, `
			UPDATE mk_tasks SET status = 'IN_PROGRESS', claimed_by_agent = $2, claimed_api_key_id = $3::uuid, lease_expires_at = $4, started_at = COALESCE(started_at, now()), version = version + 1, updated_at = now()
			WHERE id = $1::uuid RETURNING status, claimed_by_agent, lease_expires_at, started_at, version, updated_at`,
			out.ID, agentLabel, keyPtr, leaseUntil.UTC(),
		).Scan(&out.Status, &out.ClaimedByAgent, &out.LeaseExpiresAt, &out.StartedAt, &out.Version, &out.UpdatedAt); err != nil {
			return fault.DB(err)
		}
		out.DependsOnCodes, out.ErdCodes, out.ApiCodes, out.DodChecklist = []string{}, []string{}, []string{}, []ChecklistItem{}
		out.Labels = []string{}
		_ = json.Unmarshal(depB, &out.DependsOnCodes)
		_ = json.Unmarshal(erdB, &out.ErdCodes)
		_ = json.Unmarshal(apiB, &out.ApiCodes)
		_ = json.Unmarshal(dodB, &out.DodChecklist)
		_ = json.Unmarshal(frB, &out.FrCodes)
		_ = json.Unmarshal(adrB, &out.AdrCodes)
		_ = json.Unmarshal(mockB, &out.MockupCodes)
		_ = json.Unmarshal(lblB, &out.Labels)
		_ = json.Unmarshal(fileB, &out.TouchedFiles)
		_, err = tx.Exec(ctx, `INSERT INTO mk_agent_audit_logs (project_id, api_key_prefix, actor_label, action_or_tool, entity_code, outcome_status, summary) VALUES ($1::uuid, $2, $3, 'claim_and_get_task_capsule', $4, 'IN_PROGRESS', 'Claimed 30m agent lease')`, projectID, apiKeyPrefix, agentLabel, out.Code)
		return fault.DB(err)
	})
	return out, err
}

func (p *PostgresRepository) TransitionTask(ctx context.Context, projectID string, taskCodeOrID string, in TransitionTaskInput) (Task, error) {
	var out Task
	err := db.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		var depB, erdB, apiB, dodB, frB, adrB, mockB, lblB, fileB []byte
		upper := strings.ToUpper(strings.TrimSpace(taskCodeOrID))
		err := tx.QueryRow(ctx, `
			SELECT id::text, project_id::text, code, task_type, title, description_md, acceptance_criteria_md,
			       status, priority, drift_status, blocked_reason, version, claimed_by_agent, lease_expires_at,
			       COALESCE(assignee_user_id::text,''), assignee_label,
			       epic_code, sprint_code, story_points, depends_on_codes, erd_codes, api_codes, dod_checklist, started_at, completed_at,
			       fr_codes, adr_codes, mockup_codes, labels, touched_files, verification_summary, git_commit_sha, updated_at
			FROM mk_tasks WHERE project_id = $1::uuid AND (id::text = $2 OR code = $3) FOR UPDATE`,
			projectID, taskCodeOrID, upper,
		).Scan(&out.ID, &out.ProjectID, &out.Code, &out.TaskType, &out.Title, &out.DescriptionMd, &out.AcceptanceCriteriaMd, &out.Status, &out.Priority, &out.DriftStatus, &out.BlockedReason, &out.Version, &out.ClaimedByAgent, &out.LeaseExpiresAt, &out.AssigneeUserID, &out.AssigneeLabel, &out.EpicCode, &out.SprintCode, &out.StoryPoints, &depB, &erdB, &apiB, &dodB, &out.StartedAt, &out.CompletedAt, &frB, &adrB, &mockB, &lblB, &fileB, &out.VerificationSummary, &out.GitCommitSha, &out.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return fault.New(fault.Missing, "Task not found")
		}
		if err != nil {
			return fault.DB(err)
		}
		if out.Status == "BLOCKED" && (in.Status == "IN_REVIEW" || in.Status == "DONE") {
			return fault.New(fault.Duplicate, "Task is BLOCKED by upstream ADR change: "+out.BlockedReason)
		}
		if in.ExpectedVersion > 0 && out.Version != in.ExpectedVersion {
			return fault.New(fault.Duplicate, fmt.Sprintf("Version conflict: task is at v%d", out.Version))
		}
		for _, code := range in.CompliedAdrCodes {
			var adrStatus string
			aErr := tx.QueryRow(ctx, `SELECT status FROM mk_adrs WHERE project_id = $1::uuid AND code = $2`, projectID, code).Scan(&adrStatus)
			if aErr == nil && adrStatus != "ACCEPTED" {
				return fault.New(fault.Invalid, fmt.Sprintf("Receipt cites non-active ADR %s (%s)", code, adrStatus))
			}
		}
		out.DependsOnCodes, out.ErdCodes, out.ApiCodes, out.DodChecklist = []string{}, []string{}, []string{}, []ChecklistItem{}
		out.Labels = []string{}
		_ = json.Unmarshal(depB, &out.DependsOnCodes)
		_ = json.Unmarshal(erdB, &out.ErdCodes)
		_ = json.Unmarshal(apiB, &out.ApiCodes)
		_ = json.Unmarshal(dodB, &out.DodChecklist)
		_ = json.Unmarshal(frB, &out.FrCodes)
		_ = json.Unmarshal(adrB, &out.AdrCodes)
		_ = json.Unmarshal(mockB, &out.MockupCodes)
		_ = json.Unmarshal(lblB, &out.Labels)
		_ = json.Unmarshal(fileB, &out.TouchedFiles)
		if len(in.TouchedFiles) > 0 {
			out.TouchedFiles = dedupStrings(in.TouchedFiles)
		}
		if len(in.CompliedAdrCodes) > 0 {
			out.AdrCodes = dedupStrings(append(out.AdrCodes, in.CompliedAdrCodes...))
		}
		if in.VerificationSummary != "" {
			out.VerificationSummary = in.VerificationSummary
		}
		if in.GitCommitSha != "" {
			out.GitCommitSha = in.GitCommitSha
		}
		blockedReason := ""
		if in.Status == "BLOCKED" {
			blockedReason = in.BlockedReason
		}
		drift := out.DriftStatus
		if in.Status == "DONE" {
			drift = "CLEAN"
		}
		var lease *time.Time = out.LeaseExpiresAt
		claimed := out.ClaimedByAgent
		if in.Status == "DONE" || in.Status == "IN_REVIEW" || in.Status == "READY" {
			lease = nil
			if in.Status == "READY" {
				claimed = ""
			}
		}
		if in.ClearAssignee {
			out.AssigneeUserID = ""
			out.AssigneeLabel = ""
		} else {
			if in.AssigneeUserID != "" {
				out.AssigneeUserID = in.AssigneeUserID
			}
			if in.AssigneeLabel != "" {
				out.AssigneeLabel = in.AssigneeLabel
			}
		}
		if in.UpdateEpicCode {
			out.EpicCode = in.EpicCode
		}
		if in.UpdateSprintCode {
			out.SprintCode = in.SprintCode
		}
		if in.UpdateStoryPoints {
			out.StoryPoints = in.StoryPoints
		}
		if in.UpdateDependsOn {
			out.DependsOnCodes = dedupStrings(in.DependsOnCodes)
		}
		if in.UpdateErdCodes {
			out.ErdCodes = dedupStrings(in.ErdCodes)
		}
		if in.UpdateApiCodes {
			out.ApiCodes = dedupStrings(in.ApiCodes)
		}
		if in.UpdateDodChecklist {
			out.DodChecklist = cloneChecklist(in.DodChecklist)
		}
		if in.UpdateTitle {
			out.Title = in.Title
		}
		if in.UpdateDescriptionMd {
			out.DescriptionMd = in.DescriptionMd
		}
		if in.UpdateAcceptanceCriteriaMd {
			out.AcceptanceCriteriaMd = in.AcceptanceCriteriaMd
		}
		if in.UpdateLabels {
			out.Labels = dedupStrings(in.Labels)
		}
		now := time.Now().UTC()
		if in.Status == "IN_PROGRESS" && out.StartedAt == nil {
			out.StartedAt = &now
		}
		if in.Status == "DONE" {
			if out.StartedAt == nil {
				out.StartedAt = &now
			}
			out.CompletedAt = &now
		}
		var assigneePtr *string
		if out.AssigneeUserID != "" {
			assigneePtr = &out.AssigneeUserID
		}
		newDepB, _ := json.Marshal(out.DependsOnCodes)
		newErdB, _ := json.Marshal(out.ErdCodes)
		newApiB, _ := json.Marshal(out.ApiCodes)
		newDodB, _ := json.Marshal(out.DodChecklist)
		newAdrB, _ := json.Marshal(out.AdrCodes)
		newLblB, _ := json.Marshal(out.Labels)
		newFileB, _ := json.Marshal(out.TouchedFiles)
		if err = tx.QueryRow(ctx, `
			UPDATE mk_tasks
			SET status = $2, blocked_reason = $3, drift_status = $4, claimed_by_agent = $5, lease_expires_at = $6,
			    assignee_user_id = $7::uuid, assignee_label = $8,
			    epic_code = $9, sprint_code = $10, story_points = $11,
			    depends_on_codes = $12::jsonb, erd_codes = $13::jsonb, api_codes = $14::jsonb, dod_checklist = $15::jsonb,
			    started_at = $16, completed_at = $17,
			    adr_codes = $18::jsonb, touched_files = $19::jsonb, verification_summary = $20, git_commit_sha = $21,
			    title = $22, description_md = $23, acceptance_criteria_md = $24, labels = $25::jsonb,
			    version = version + 1, updated_at = now()
			WHERE id = $1::uuid
			RETURNING status, blocked_reason, drift_status, claimed_by_agent, lease_expires_at, COALESCE(assignee_user_id::text,''), assignee_label, title, description_md, acceptance_criteria_md, version, updated_at`,
			out.ID, in.Status, blockedReason, drift, claimed, lease, assigneePtr, out.AssigneeLabel,
			out.EpicCode, out.SprintCode, out.StoryPoints,
			string(newDepB), string(newErdB), string(newApiB), string(newDodB),
			out.StartedAt, out.CompletedAt,
			string(newAdrB), string(newFileB), out.VerificationSummary, out.GitCommitSha,
			out.Title, out.DescriptionMd, out.AcceptanceCriteriaMd, string(newLblB),
		).Scan(&out.Status, &out.BlockedReason, &out.DriftStatus, &out.ClaimedByAgent, &out.LeaseExpiresAt, &out.AssigneeUserID, &out.AssigneeLabel, &out.Title, &out.DescriptionMd, &out.AcceptanceCriteriaMd, &out.Version, &out.UpdatedAt); err != nil {
			return fault.DB(err)
		}
		_, err = tx.Exec(ctx, `INSERT INTO mk_agent_audit_logs (project_id, api_key_prefix, actor_label, action_or_tool, entity_code, outcome_status, summary) VALUES ($1::uuid, $2, $3, 'update_task_progress', $4, $5, $6)`, projectID, in.APIKeyPrefix, in.ActorLabel, out.Code, in.Status, in.VerificationSummary)
		return fault.DB(err)
	})
	return out, err
}

func (p *PostgresRepository) CreateAPIKey(ctx context.Context, projectID string, creatorUserID string, name string, prefix string, secretHash string, scopes []string, expiresAt *time.Time) (APIKeyView, error) {
	var out APIKeyView
	scopesJSON, _ := json.Marshal(scopes)
	err := p.pool.QueryRow(ctx, `
		INSERT INTO mk_api_keys (project_id, created_by_user_id, name, key_prefix, secret_hash, scopes, expires_at)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6::jsonb, $7)
		RETURNING id::text, project_id::text, name, key_prefix, expires_at, created_at`,
		projectID, creatorUserID, name, prefix, secretHash, string(scopesJSON), expiresAt,
	).Scan(&out.ID, &out.ProjectID, &out.Name, &out.KeyPrefix, &out.ExpiresAt, &out.CreatedAt)
	out.Scopes = scopes
	return out, fault.DB(err)
}

func (p *PostgresRepository) RevokeAPIKey(ctx context.Context, projectID string, keyID string) error {
	tag, err := p.pool.Exec(ctx, `UPDATE mk_api_keys SET revoked_at = COALESCE(revoked_at, now()) WHERE project_id = $1::uuid AND id = $2::uuid`, projectID, keyID)
	if err != nil {
		return fault.DB(err)
	}
	if tag.RowsAffected() == 0 {
		return fault.New(fault.Missing, "API key not found")
	}
	return nil
}

func (p *PostgresRepository) FindAPIKeyByPrefix(ctx context.Context, prefix string) (*StoredAPIKey, error) {
	var item StoredAPIKey
	var rawScopes []byte
	err := p.pool.QueryRow(ctx, `
		SELECT id::text, project_id::text, name, key_prefix, secret_hash, scopes, expires_at, revoked_at, last_used_at, created_at
		FROM mk_api_keys WHERE key_prefix = $1`, prefix,
	).Scan(&item.View.ID, &item.View.ProjectID, &item.View.Name, &item.View.KeyPrefix, &item.SecretHash, &rawScopes, &item.View.ExpiresAt, &item.View.RevokedAt, &item.View.LastUsedAt, &item.View.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fault.New(fault.Unauthorized, "Invalid or revoked MCP API key")
	}
	if err != nil {
		return nil, fault.DB(err)
	}
	_ = json.Unmarshal(rawScopes, &item.View.Scopes)
	return &item, nil
}

func (p *PostgresRepository) TouchAPIKeyUsage(ctx context.Context, keyID string, now time.Time) error {
	_, err := p.pool.Exec(ctx, `UPDATE mk_api_keys SET last_used_at = $2 WHERE id = $1::uuid`, keyID, now.UTC())
	return fault.DB(err)
}

func (p *PostgresRepository) AppendAudit(ctx context.Context, entry AgentAuditEntry) error {
	_, err := p.pool.Exec(ctx, `INSERT INTO mk_agent_audit_logs (project_id, api_key_prefix, actor_label, action_or_tool, entity_code, outcome_status, summary) VALUES ($1::uuid, $2, $3, $4, $5, $6, $7)`,
		entry.ProjectID, entry.APIKeyPrefix, entry.ActorLabel, entry.ActionOrTool, entry.EntityCode, entry.OutcomeStatus, entry.Summary)
	return fault.DB(err)
}

func (p *PostgresRepository) GetMemberRole(ctx context.Context, projectID string, userID string) (string, error) {
	var role string
	err := p.pool.QueryRow(ctx, `SELECT member_role FROM mk_project_members WHERE project_id = $1::uuid AND user_id = $2::uuid`, projectID, userID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", fault.New(fault.Missing, "Project not found")
	}
	return role, fault.DB(err)
}

func (p *PostgresRepository) AddProjectMember(ctx context.Context, projectID string, email string, memberRole string) (ProjectMember, error) {
	var out ProjectMember
	cleanEmail := strings.ToLower(strings.TrimSpace(email))
	err := db.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		var userID, foundEmail string
		if err := tx.QueryRow(ctx, `SELECT id::text, email FROM users WHERE lower(email) = $1 AND deleted_at IS NULL`, cleanEmail).Scan(&userID, &foundEmail); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fault.New(fault.Missing, "User account not found for email: "+cleanEmail)
			}
			return fault.DB(err)
		}
		var existingRole string
		rErr := tx.QueryRow(ctx, `SELECT member_role FROM mk_project_members WHERE project_id = $1::uuid AND user_id = $2::uuid FOR UPDATE`, projectID, userID).Scan(&existingRole)
		if rErr == nil && existingRole == MemberRoleOwner && memberRole != MemberRoleOwner {
			return fault.New(fault.Invalid, "Cannot demote project OWNER")
		}
		if rErr != nil && !errors.Is(rErr, pgx.ErrNoRows) {
			return fault.DB(rErr)
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO mk_project_members (project_id, user_id, member_role)
			VALUES ($1::uuid, $2::uuid, $3)
			ON CONFLICT (project_id, user_id) DO UPDATE
			SET member_role = EXCLUDED.member_role, updated_at = now()
			RETURNING project_id::text, user_id::text, member_role, created_at, updated_at`,
			projectID, userID, memberRole,
		).Scan(&out.ProjectID, &out.UserID, &out.MemberRole, &out.CreatedAt, &out.UpdatedAt); err != nil {
			return fault.DB(err)
		}
		out.Email = foundEmail
		_, err := tx.Exec(ctx, `INSERT INTO mk_agent_audit_logs (project_id, api_key_prefix, actor_label, action_or_tool, entity_code, outcome_status, summary) VALUES ($1::uuid, '', 'owner', 'member.add', $2, $3, $4)`,
			projectID, foundEmail, memberRole, "Added or updated member "+foundEmail)
		return fault.DB(err)
	})
	return out, err
}

func (p *PostgresRepository) RemoveProjectMember(ctx context.Context, projectID string, userID string) error {
	return db.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT user_id::text, member_role FROM mk_project_members WHERE project_id = $1::uuid FOR UPDATE`, projectID)
		if err != nil {
			return fault.DB(err)
		}
		found := false
		targetRole := ""
		owners := 0
		for rows.Next() {
			var uid, role string
			if err = rows.Scan(&uid, &role); err != nil {
				rows.Close()
				return fault.DB(err)
			}
			if role == MemberRoleOwner {
				owners++
			}
			if uid == userID {
				found = true
				targetRole = role
			}
		}
		rows.Close()
		if err = rows.Err(); err != nil {
			return fault.DB(err)
		}
		if !found {
			return fault.New(fault.Missing, "Project member not found")
		}
		if targetRole == MemberRoleOwner && owners <= 1 {
			return fault.New(fault.Duplicate, "Cannot remove the last OWNER of the project")
		}
		if _, err = tx.Exec(ctx, `DELETE FROM mk_project_members WHERE project_id = $1::uuid AND user_id = $2::uuid`, projectID, userID); err != nil {
			return fault.DB(err)
		}
		_, err = tx.Exec(ctx, `INSERT INTO mk_agent_audit_logs (project_id, api_key_prefix, actor_label, action_or_tool, entity_code, outcome_status, summary) VALUES ($1::uuid, '', 'owner', 'member.remove', $2, 'REMOVED', 'Removed project member')`, projectID, userID)
		return fault.DB(err)
	})
}

func (p *PostgresRepository) SyncGitCommits(ctx context.Context, projectID string, commits []GitCommitInput, actorLabel string, apiKeyPrefix string) (GitSyncResult, error) {
	res := GitSyncResult{
		MatchedTaskCodes:    []string{},
		ADRComplianceAlerts: []GitADRAlert{},
		UpdatedTasks:        []Task{},
	}
	err := db.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		tasks, err := p.loadTasks(ctx, tx, projectID)
		if err != nil {
			return err
		}
		taskByCode := map[string]Task{}
		for _, t := range tasks {
			taskByCode[t.Code] = t
		}
		adrMap := map[string]ADR{}
		adrRows, err := tx.Query(ctx, `SELECT code, status FROM mk_adrs WHERE project_id = $1::uuid`, projectID)
		if err != nil {
			return fault.DB(err)
		}
		for adrRows.Next() {
			var a ADR
			if err = adrRows.Scan(&a.Code, &a.Status); err != nil {
				adrRows.Close()
				return fault.DB(err)
			}
			adrMap[a.Code] = a
		}
		adrRows.Close()
		if err = adrRows.Err(); err != nil {
			return fault.DB(err)
		}

		matchedSet := map[string]struct{}{}
		updatedByID := map[string]Task{}

		for _, c := range commits {
			sha := strings.ToLower(strings.TrimSpace(c.SHA))
			cleanFiles := dedupStrings(c.ChangedFiles)
			rawMatches := taskCodeMentionPattern.FindAllString(c.Message, -1)
			commitMatched := []string{}
			for _, rm := range rawMatches {
				code := strings.ToUpper(rm)
				if _, ok := taskByCode[code]; ok {
					commitMatched = append(commitMatched, code)
				}
			}
			commitMatched = dedupStrings(commitMatched)
			matchedJSON, _ := json.Marshal(commitMatched)

			tag, iErr := tx.Exec(ctx, `
				INSERT INTO mk_synced_commits (project_id, commit_sha, author_label, message, matched_task_codes)
				VALUES ($1::uuid, $2, $3, $4, $5::jsonb)
				ON CONFLICT (project_id, commit_sha) DO NOTHING`,
				projectID, sha, strings.TrimSpace(c.Author), strings.TrimSpace(c.Message), string(matchedJSON))
			if iErr != nil {
				return fault.DB(iErr)
			}
			if tag.RowsAffected() == 0 {
				res.SkippedDuplicates++
				continue
			}
			res.SyncedCommits++

			for _, code := range commitMatched {
				task := taskByCode[code]
				matchedSet[code] = struct{}{}
				if task.Status == "BLOCKED" {
					res.ADRComplianceAlerts = append(res.ADRComplianceAlerts, GitADRAlert{
						TaskCode:     task.Code,
						CommitSHA:    sha,
						ADRCode:      strings.Join(task.AdrCodes, ","),
						MatchedFiles: cleanFiles,
						Message:      "Commit references BLOCKED task: " + task.BlockedReason,
					})
					continue
				}
				task.GitCommitSha = sha
				if len(cleanFiles) > 0 {
					task.TouchedFiles = dedupStrings(append(task.TouchedFiles, cleanFiles...))
				}
				if task.AssigneeLabel == "" && strings.TrimSpace(c.Author) != "" {
					task.AssigneeLabel = strings.TrimSpace(c.Author)
				}
				fileB, _ := json.Marshal(task.TouchedFiles)
				if err = tx.QueryRow(ctx, `
					UPDATE mk_tasks
					SET git_commit_sha = $2, touched_files = $3::jsonb, assignee_label = $4, version = version + 1, updated_at = now()
					WHERE id = $1::uuid
					RETURNING version, updated_at`,
					task.ID, task.GitCommitSha, string(fileB), task.AssigneeLabel,
				).Scan(&task.Version, &task.UpdatedAt); err != nil {
					return fault.DB(err)
				}
				taskByCode[code] = task
				updatedByID[task.ID] = task
			}

			for _, task := range taskByCode {
				if len(cleanFiles) == 0 || (task.Status != "DONE" && task.Status != "IN_REVIEW") {
					continue
				}
				supCode := ""
				for _, ac := range task.AdrCodes {
					if a, ok := adrMap[ac]; ok && a.Status == "SUPERSEDED" {
						supCode = ac
						break
					}
				}
				if task.DriftStatus != "ADR_OUTDATED" && supCode == "" {
					continue
				}
				overlap := intersectStrings(task.TouchedFiles, cleanFiles)
				if len(overlap) > 0 {
					res.ADRComplianceAlerts = append(res.ADRComplianceAlerts, GitADRAlert{
						TaskCode:     task.Code,
						CommitSHA:    sha,
						ADRCode:      supCode,
						MatchedFiles: overlap,
						Message:      fmt.Sprintf("Commit %s touches files from outdated task %s", sha[:min(7, len(sha))], task.Code),
					})
				}
			}
		}

		for code := range matchedSet {
			res.MatchedTaskCodes = append(res.MatchedTaskCodes, code)
		}
		slices.Sort(res.MatchedTaskCodes)
		for _, t := range updatedByID {
			res.UpdatedTasks = append(res.UpdatedTasks, t)
		}
		slices.SortFunc(res.UpdatedTasks, func(a, b Task) int { return strings.Compare(a.Code, b.Code) })

		_, err = tx.Exec(ctx, `INSERT INTO mk_agent_audit_logs (project_id, api_key_prefix, actor_label, action_or_tool, entity_code, outcome_status, summary) VALUES ($1::uuid, $2, $3, 'sync_git_commits', $4, 'SYNCED', $5)`,
			projectID, apiKeyPrefix, actorLabel, fmt.Sprintf("%d commits", res.SyncedCommits), fmt.Sprintf("matched %d tasks, %d alerts", len(res.MatchedTaskCodes), len(res.ADRComplianceAlerts)))
		return fault.DB(err)
	})
	return res, err
}
