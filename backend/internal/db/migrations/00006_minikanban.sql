-- +goose Up
CREATE TABLE mk_projects (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  owner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  code text NOT NULL CHECK (code ~ '^[A-Z0-9-]{2,20}$'),
  name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 140),
  description text NOT NULL DEFAULT '' CHECK (char_length(description) <= 1000),
  wip_limit integer NOT NULL DEFAULT 3 CHECK (wip_limit BETWEEN 1 AND 50),
  next_task_seq integer NOT NULL DEFAULT 1 CHECK (next_task_seq >= 1),
  next_adr_seq integer NOT NULL DEFAULT 1 CHECK (next_adr_seq >= 1),
  created_at timestamptz(3) NOT NULL DEFAULT now(),
  updated_at timestamptz(3) NOT NULL DEFAULT now(),
  UNIQUE (owner_user_id, code)
);
CREATE INDEX mk_projects_owner_user_id_idx ON mk_projects(owner_user_id);

CREATE TABLE mk_api_keys (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  project_id uuid NOT NULL REFERENCES mk_projects(id) ON DELETE CASCADE,
  created_by_user_id uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
  key_prefix text NOT NULL UNIQUE CHECK (key_prefix ~ '^mk_live_[a-zA-Z0-9]{8}$'),
  secret_hash text NOT NULL,
  scopes jsonb NOT NULL DEFAULT '["read:specs","read:tasks"]'::jsonb,
  expires_at timestamptz(3),
  revoked_at timestamptz(3),
  last_used_at timestamptz(3),
  created_at timestamptz(3) NOT NULL DEFAULT now()
);
CREATE INDEX mk_api_keys_project_id_idx ON mk_api_keys(project_id);
CREATE INDEX mk_api_keys_created_by_user_id_idx ON mk_api_keys(created_by_user_id);
CREATE INDEX mk_api_keys_active_prefix_idx ON mk_api_keys(key_prefix) WHERE revoked_at IS NULL;

CREATE TABLE mk_spec_documents (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  project_id uuid NOT NULL REFERENCES mk_projects(id) ON DELETE CASCADE,
  doc_type text NOT NULL CHECK (doc_type IN ('PRD', 'SRS', 'OVERVIEW')),
  slug text NOT NULL CHECK (slug ~ '^[a-z0-9-]{2,80}$'),
  title text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 200),
  current_version integer NOT NULL DEFAULT 1 CHECK (current_version >= 1),
  content_md text NOT NULL CHECK (char_length(content_md) <= 32000),
  created_at timestamptz(3) NOT NULL DEFAULT now(),
  updated_at timestamptz(3) NOT NULL DEFAULT now(),
  UNIQUE (project_id, slug)
);
CREATE INDEX mk_spec_documents_project_id_idx ON mk_spec_documents(project_id);

CREATE TABLE mk_spec_versions (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  spec_document_id uuid NOT NULL REFERENCES mk_spec_documents(id) ON DELETE CASCADE,
  version integer NOT NULL CHECK (version >= 1),
  content_md text NOT NULL,
  change_summary text NOT NULL,
  actor_label text NOT NULL,
  created_at timestamptz(3) NOT NULL DEFAULT now(),
  UNIQUE (spec_document_id, version)
);
CREATE INDEX mk_spec_versions_doc_id_idx ON mk_spec_versions(spec_document_id);

CREATE TABLE mk_requirement_nodes (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  project_id uuid NOT NULL REFERENCES mk_projects(id) ON DELETE CASCADE,
  code text NOT NULL CHECK (code ~ '^FR-[A-Z0-9]+-[0-9]{3,4}$'),
  title text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 200),
  priority text NOT NULL CHECK (priority IN ('P0', 'P1', 'P2')),
  status text NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'DEPRECATED')),
  invariants_md text NOT NULL DEFAULT '' CHECK (char_length(invariants_md) <= 8000),
  gherkin_ac text NOT NULL CHECK (char_length(gherkin_ac) BETWEEN 1 AND 16000),
  version integer NOT NULL DEFAULT 1 CHECK (version >= 1),
  updated_at timestamptz(3) NOT NULL DEFAULT now(),
  UNIQUE (project_id, code)
);
CREATE INDEX mk_requirement_nodes_project_id_idx ON mk_requirement_nodes(project_id);

CREATE TABLE mk_adrs (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  project_id uuid NOT NULL REFERENCES mk_projects(id) ON DELETE CASCADE,
  code text NOT NULL CHECK (code ~ '^ADR-[0-9]{3,4}$'),
  title text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 220),
  status text NOT NULL DEFAULT 'DRAFT'
    CHECK (status IN ('DRAFT', 'PROPOSED', 'ACCEPTED', 'SUPERSEDED', 'DEPRECATED', 'REJECTED')),
  version integer NOT NULL DEFAULT 1 CHECK (version >= 1),
  supersedes_adr_id uuid REFERENCES mk_adrs(id) ON DELETE SET NULL,
  superseded_by_adr_id uuid REFERENCES mk_adrs(id) ON DELETE SET NULL,
  context_md text NOT NULL CHECK (char_length(context_md) <= 12000),
  options_considered jsonb NOT NULL DEFAULT '[]'::jsonb,
  decision_md text NOT NULL CHECK (char_length(decision_md) <= 12000),
  consequences_md text NOT NULL CHECK (char_length(consequences_md) <= 12000),
  approved_by_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
  approved_at timestamptz(3),
  created_at timestamptz(3) NOT NULL DEFAULT now(),
  updated_at timestamptz(3) NOT NULL DEFAULT now(),
  UNIQUE (project_id, code),
  CHECK (supersedes_adr_id IS NULL OR supersedes_adr_id <> id)
);
CREATE INDEX mk_adrs_project_id_idx ON mk_adrs(project_id);
CREATE INDEX mk_adrs_supersedes_id_idx ON mk_adrs(supersedes_adr_id);
CREATE INDEX mk_adrs_superseded_by_id_idx ON mk_adrs(superseded_by_adr_id);
CREATE INDEX mk_adrs_approved_by_idx ON mk_adrs(approved_by_user_id);
CREATE INDEX mk_adrs_project_accepted_idx ON mk_adrs(project_id, code) WHERE status = 'ACCEPTED';

CREATE TABLE mk_adr_impact_reports (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  project_id uuid NOT NULL REFERENCES mk_projects(id) ON DELETE CASCADE,
  old_adr_id uuid NOT NULL REFERENCES mk_adrs(id) ON DELETE RESTRICT,
  new_adr_id uuid NOT NULL REFERENCES mk_adrs(id) ON DELETE RESTRICT,
  idempotency_key text NOT NULL,
  impact_summary jsonb NOT NULL,
  created_at timestamptz(3) NOT NULL DEFAULT now(),
  UNIQUE (project_id, idempotency_key)
);
CREATE INDEX mk_adr_impact_reports_project_id_idx ON mk_adr_impact_reports(project_id);
CREATE INDEX mk_adr_impact_reports_old_adr_idx ON mk_adr_impact_reports(old_adr_id);
CREATE INDEX mk_adr_impact_reports_new_adr_idx ON mk_adr_impact_reports(new_adr_id);

CREATE TABLE mk_mockup_artifacts (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  project_id uuid NOT NULL REFERENCES mk_projects(id) ON DELETE CASCADE,
  code text NOT NULL CHECK (code ~ '^MOCK-[0-9]{3,4}$'),
  title text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 200),
  asset_kind text NOT NULL DEFAULT 'FIGCRAFT_LOCAL'
    CHECK (asset_kind IN ('FIGCRAFT_LOCAL', 'FIGCRAFT_SNAPSHOT_DB', 'EXTERNAL_FIGMA')),
  figcraft_path text NOT NULL DEFAULT '',
  figcraft_page text NOT NULL DEFAULT '',
  figcraft_node_id text NOT NULL DEFAULT '',
  external_url text NOT NULL DEFAULT '',
  ui_state_contract jsonb NOT NULL DEFAULT '{}'::jsonb,
  version integer NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_at timestamptz(3) NOT NULL DEFAULT now(),
  updated_at timestamptz(3) NOT NULL DEFAULT now(),
  UNIQUE (project_id, code)
);
CREATE INDEX mk_mockup_artifacts_project_id_idx ON mk_mockup_artifacts(project_id);

CREATE TABLE mk_tasks (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  project_id uuid NOT NULL REFERENCES mk_projects(id) ON DELETE CASCADE,
  code text NOT NULL CHECK (code ~ '^TASK-[0-9]{1,6}$'),
  task_type text NOT NULL DEFAULT 'FEATURE'
    CHECK (task_type IN ('FEATURE', 'BUG', 'REFACTOR', 'DESIGN', 'CHORE')),
  title text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 240),
  description_md text NOT NULL DEFAULT '' CHECK (char_length(description_md) <= 12000),
  acceptance_criteria_md text NOT NULL DEFAULT '' CHECK (char_length(acceptance_criteria_md) <= 12000),
  status text NOT NULL DEFAULT 'BACKLOG'
    CHECK (status IN ('BACKLOG', 'READY', 'IN_PROGRESS', 'BLOCKED', 'IN_REVIEW', 'DONE', 'CANCELLED')),
  priority text NOT NULL DEFAULT 'P1' CHECK (priority IN ('P0', 'P1', 'P2')),
  drift_status text NOT NULL DEFAULT 'CLEAN'
    CHECK (drift_status IN ('CLEAN', 'ADR_OUTDATED', 'SPEC_UPDATED', 'MOCKUP_UPDATED')),
  blocked_reason text NOT NULL DEFAULT '',
  version integer NOT NULL DEFAULT 1 CHECK (version >= 1),
  claimed_by_agent text NOT NULL DEFAULT '',
  claimed_api_key_id uuid REFERENCES mk_api_keys(id) ON DELETE SET NULL,
  lease_expires_at timestamptz(3),
  source_impact_report_id uuid REFERENCES mk_adr_impact_reports(id) ON DELETE SET NULL,
  fr_codes jsonb NOT NULL DEFAULT '[]'::jsonb,
  adr_codes jsonb NOT NULL DEFAULT '[]'::jsonb,
  mockup_codes jsonb NOT NULL DEFAULT '[]'::jsonb,
  touched_files jsonb NOT NULL DEFAULT '[]'::jsonb,
  verification_summary text NOT NULL DEFAULT '',
  git_commit_sha text NOT NULL DEFAULT '',
  created_at timestamptz(3) NOT NULL DEFAULT now(),
  updated_at timestamptz(3) NOT NULL DEFAULT now(),
  UNIQUE (project_id, code)
);
CREATE INDEX mk_tasks_project_status_idx ON mk_tasks(project_id, status, created_at);
CREATE INDEX mk_tasks_claimed_key_idx ON mk_tasks(claimed_api_key_id);
CREATE INDEX mk_tasks_impact_report_idx ON mk_tasks(source_impact_report_id);
CREATE INDEX mk_tasks_active_leases_idx ON mk_tasks(project_id, lease_expires_at)
  WHERE status = 'IN_PROGRESS' AND lease_expires_at IS NOT NULL;

CREATE TABLE mk_agent_audit_logs (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  project_id uuid NOT NULL REFERENCES mk_projects(id) ON DELETE CASCADE,
  api_key_prefix text NOT NULL DEFAULT '',
  actor_label text NOT NULL,
  action_or_tool text NOT NULL,
  entity_code text NOT NULL,
  outcome_status text NOT NULL,
  summary text NOT NULL DEFAULT '',
  created_at timestamptz(3) NOT NULL DEFAULT now()
);
CREATE INDEX mk_agent_audit_logs_project_created_idx ON mk_agent_audit_logs(project_id, created_at DESC);

-- Supabase public schema Data API lockdown (Go backend connects as DB owner/service role)
ALTER TABLE mk_projects ENABLE ROW LEVEL SECURITY;
ALTER TABLE mk_api_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE mk_spec_documents ENABLE ROW LEVEL SECURITY;
ALTER TABLE mk_spec_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE mk_requirement_nodes ENABLE ROW LEVEL SECURITY;
ALTER TABLE mk_adrs ENABLE ROW LEVEL SECURITY;
ALTER TABLE mk_adr_impact_reports ENABLE ROW LEVEL SECURITY;
ALTER TABLE mk_mockup_artifacts ENABLE ROW LEVEL SECURITY;
ALTER TABLE mk_tasks ENABLE ROW LEVEL SECURITY;
ALTER TABLE mk_agent_audit_logs ENABLE ROW LEVEL SECURITY;

-- +goose Down
DROP TABLE mk_agent_audit_logs;
DROP TABLE mk_tasks;
DROP TABLE mk_mockup_artifacts;
DROP TABLE mk_adr_impact_reports;
DROP TABLE mk_adrs;
DROP TABLE mk_requirement_nodes;
DROP TABLE mk_spec_versions;
DROP TABLE mk_spec_documents;
DROP TABLE mk_api_keys;
DROP TABLE mk_projects;
