-- +goose Up
ALTER TABLE mk_projects
  ADD COLUMN column_config jsonb NOT NULL DEFAULT '[]'::jsonb;

CREATE TABLE mk_automation_rules (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  project_id uuid NOT NULL REFERENCES mk_projects(id) ON DELETE CASCADE,
  name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
  enabled boolean NOT NULL DEFAULT true,
  trigger_event text NOT NULL CHECK (trigger_event IN ('TASK_MOVED', 'TASK_CREATED', 'TASK_BLOCKED', 'LABEL_ADDED')),
  condition_json jsonb NOT NULL DEFAULT '{}'::jsonb,
  action_json jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz(3) NOT NULL DEFAULT now(),
  updated_at timestamptz(3) NOT NULL DEFAULT now()
);
CREATE INDEX mk_automation_rules_project_idx ON mk_automation_rules(project_id, created_at ASC);

CREATE TABLE mk_automation_runs (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  project_id uuid NOT NULL REFERENCES mk_projects(id) ON DELETE CASCADE,
  rule_id uuid REFERENCES mk_automation_rules(id) ON DELETE SET NULL,
  rule_name text NOT NULL CHECK (char_length(rule_name) BETWEEN 1 AND 120),
  trigger_event text NOT NULL CHECK (char_length(trigger_event) BETWEEN 1 AND 40),
  entity_code text NOT NULL CHECK (char_length(entity_code) BETWEEN 1 AND 32),
  status text NOT NULL CHECK (status IN ('APPLIED', 'SIMULATED', 'LOOP_STOPPED', 'BLOCKED_HUMAN_GATE')),
  detail text NOT NULL DEFAULT '' CHECK (char_length(detail) <= 500),
  created_at timestamptz(3) NOT NULL DEFAULT now()
);
CREATE INDEX mk_automation_runs_project_created_idx ON mk_automation_runs(project_id, created_at DESC);

-- Supabase public schema Data API lockdown (Go backend connects as DB owner/service role)
ALTER TABLE mk_automation_rules ENABLE ROW LEVEL SECURITY;
ALTER TABLE mk_automation_runs ENABLE ROW LEVEL SECURITY;

-- +goose Down
DROP TABLE mk_automation_runs;
DROP TABLE mk_automation_rules;
ALTER TABLE mk_projects
  DROP COLUMN column_config;
