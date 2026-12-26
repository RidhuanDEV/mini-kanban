-- +goose Up
ALTER TABLE mk_projects
  ADD COLUMN next_epic_seq integer NOT NULL DEFAULT 1 CHECK (next_epic_seq >= 1),
  ADD COLUMN next_sprint_seq integer NOT NULL DEFAULT 1 CHECK (next_sprint_seq >= 1);

CREATE TABLE mk_epics (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  project_id uuid NOT NULL REFERENCES mk_projects(id) ON DELETE CASCADE,
  code text NOT NULL CHECK (code ~ '^EPIC-[0-9]{1,4}$'),
  title text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 200),
  description_md text NOT NULL DEFAULT '' CHECK (char_length(description_md) <= 8000),
  status text NOT NULL DEFAULT 'OPEN'
    CHECK (status IN ('OPEN', 'IN_PROGRESS', 'DONE', 'CANCELLED')),
  priority text NOT NULL DEFAULT 'P1' CHECK (priority IN ('P0', 'P1', 'P2')),
  created_at timestamptz(3) NOT NULL DEFAULT now(),
  updated_at timestamptz(3) NOT NULL DEFAULT now(),
  UNIQUE (project_id, code)
);
CREATE INDEX mk_epics_project_id_idx ON mk_epics(project_id);

CREATE TABLE mk_sprints (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  project_id uuid NOT NULL REFERENCES mk_projects(id) ON DELETE CASCADE,
  code text NOT NULL CHECK (code ~ '^SPRINT-[0-9]{1,4}$'),
  name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 140),
  goal_md text NOT NULL DEFAULT '' CHECK (char_length(goal_md) <= 4000),
  status text NOT NULL DEFAULT 'PLANNING'
    CHECK (status IN ('PLANNING', 'ACTIVE', 'CLOSED')),
  start_date text NOT NULL DEFAULT '' CHECK (char_length(start_date) <= 20),
  end_date text NOT NULL DEFAULT '' CHECK (char_length(end_date) <= 20),
  capacity_points integer NOT NULL DEFAULT 20 CHECK (capacity_points BETWEEN 0 AND 500),
  retro_summary_md text NOT NULL DEFAULT '' CHECK (char_length(retro_summary_md) <= 8000),
  retro_actions jsonb NOT NULL DEFAULT '[]'::jsonb,
  created_at timestamptz(3) NOT NULL DEFAULT now(),
  updated_at timestamptz(3) NOT NULL DEFAULT now(),
  UNIQUE (project_id, code)
);
CREATE INDEX mk_sprints_project_id_idx ON mk_sprints(project_id);
CREATE UNIQUE INDEX mk_sprints_one_active_idx ON mk_sprints(project_id) WHERE status = 'ACTIVE';

CREATE TABLE mk_erd_entities (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  project_id uuid NOT NULL REFERENCES mk_projects(id) ON DELETE CASCADE,
  code text NOT NULL CHECK (code ~ '^ERD-[A-Z0-9_-]{2,40}$'),
  table_name text NOT NULL CHECK (table_name ~ '^[a-z][a-z0-9_]{1,62}$'),
  description_md text NOT NULL DEFAULT '' CHECK (char_length(description_md) <= 4000),
  rls_enabled boolean NOT NULL DEFAULT true,
  columns jsonb NOT NULL DEFAULT '[]'::jsonb,
  indexes jsonb NOT NULL DEFAULT '[]'::jsonb,
  relations jsonb NOT NULL DEFAULT '[]'::jsonb,
  pos_x integer NOT NULL DEFAULT 40,
  pos_y integer NOT NULL DEFAULT 40,
  version integer NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_at timestamptz(3) NOT NULL DEFAULT now(),
  updated_at timestamptz(3) NOT NULL DEFAULT now(),
  UNIQUE (project_id, code)
);
CREATE INDEX mk_erd_entities_project_id_idx ON mk_erd_entities(project_id);

CREATE TABLE mk_api_contracts (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  project_id uuid NOT NULL REFERENCES mk_projects(id) ON DELETE CASCADE,
  code text NOT NULL CHECK (code ~ '^API-[A-Z0-9-]{2,40}$'),
  method text NOT NULL CHECK (method IN ('GET', 'POST', 'PUT', 'PATCH', 'DELETE')),
  path text NOT NULL CHECK (char_length(path) BETWEEN 1 AND 200),
  summary text NOT NULL CHECK (char_length(summary) BETWEEN 1 AND 240),
  auth_policy text NOT NULL DEFAULT 'SESSION' CHECK (char_length(auth_policy) <= 120),
  request_schema_md text NOT NULL DEFAULT '' CHECK (char_length(request_schema_md) <= 8000),
  response_schema_md text NOT NULL DEFAULT '' CHECK (char_length(response_schema_md) <= 8000),
  error_codes jsonb NOT NULL DEFAULT '[]'::jsonb,
  fr_codes jsonb NOT NULL DEFAULT '[]'::jsonb,
  erd_codes jsonb NOT NULL DEFAULT '[]'::jsonb,
  version integer NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_at timestamptz(3) NOT NULL DEFAULT now(),
  updated_at timestamptz(3) NOT NULL DEFAULT now(),
  UNIQUE (project_id, code)
);
CREATE INDEX mk_api_contracts_project_id_idx ON mk_api_contracts(project_id);

ALTER TABLE mk_tasks
  ADD COLUMN epic_code text NOT NULL DEFAULT '' CHECK (char_length(epic_code) <= 32),
  ADD COLUMN sprint_code text NOT NULL DEFAULT '' CHECK (char_length(sprint_code) <= 32),
  ADD COLUMN story_points integer NOT NULL DEFAULT 0 CHECK (story_points BETWEEN 0 AND 100),
  ADD COLUMN depends_on_codes jsonb NOT NULL DEFAULT '[]'::jsonb,
  ADD COLUMN erd_codes jsonb NOT NULL DEFAULT '[]'::jsonb,
  ADD COLUMN api_codes jsonb NOT NULL DEFAULT '[]'::jsonb,
  ADD COLUMN dod_checklist jsonb NOT NULL DEFAULT '[]'::jsonb,
  ADD COLUMN started_at timestamptz(3),
  ADD COLUMN completed_at timestamptz(3);

CREATE INDEX mk_tasks_project_sprint_idx ON mk_tasks(project_id, sprint_code)
  WHERE sprint_code <> '';
CREATE INDEX mk_tasks_project_epic_idx ON mk_tasks(project_id, epic_code)
  WHERE epic_code <> '';

-- Supabase public schema Data API lockdown (Go backend connects as DB owner/service role)
ALTER TABLE mk_epics ENABLE ROW LEVEL SECURITY;
ALTER TABLE mk_sprints ENABLE ROW LEVEL SECURITY;
ALTER TABLE mk_erd_entities ENABLE ROW LEVEL SECURITY;
ALTER TABLE mk_api_contracts ENABLE ROW LEVEL SECURITY;

-- +goose Down
DROP INDEX mk_tasks_project_epic_idx;
DROP INDEX mk_tasks_project_sprint_idx;
ALTER TABLE mk_tasks
  DROP COLUMN completed_at,
  DROP COLUMN started_at,
  DROP COLUMN dod_checklist,
  DROP COLUMN api_codes,
  DROP COLUMN erd_codes,
  DROP COLUMN depends_on_codes,
  DROP COLUMN story_points,
  DROP COLUMN sprint_code,
  DROP COLUMN epic_code;
DROP TABLE mk_api_contracts;
DROP TABLE mk_erd_entities;
DROP INDEX mk_sprints_one_active_idx;
DROP TABLE mk_sprints;
DROP TABLE mk_epics;
ALTER TABLE mk_projects
  DROP COLUMN next_sprint_seq,
  DROP COLUMN next_epic_seq;
