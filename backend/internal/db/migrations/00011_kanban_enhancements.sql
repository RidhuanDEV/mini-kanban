-- +goose Up
ALTER TABLE mk_projects
  ADD COLUMN order_version bigint NOT NULL DEFAULT 1 CHECK (order_version >= 1);

ALTER TABLE mk_tasks
  ADD COLUMN position bigint NOT NULL DEFAULT 0,
  ADD COLUMN reopen_count integer NOT NULL DEFAULT 0 CHECK (reopen_count >= 0),
  ADD COLUMN status_changed_at timestamptz(3) NOT NULL DEFAULT now(),
  ADD COLUMN reviewer_label text NOT NULL DEFAULT '' CHECK (char_length(reviewer_label) <= 120);

WITH ranked AS (
  SELECT id,
         row_number() OVER (PARTITION BY project_id, status ORDER BY created_at ASC, id ASC) * 1000 AS pos
  FROM mk_tasks
)
UPDATE mk_tasks t
SET position = r.pos,
    status_changed_at = COALESCE(t.updated_at, t.created_at, now())
FROM ranked r
WHERE t.id = r.id;

CREATE INDEX mk_tasks_project_status_pos_idx ON mk_tasks(project_id, status, position, id);

CREATE TABLE mk_idempotency_records (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  project_id uuid NOT NULL REFERENCES mk_projects(id) ON DELETE CASCADE,
  actor_scope text NOT NULL CHECK (char_length(actor_scope) BETWEEN 1 AND 160),
  operation text NOT NULL CHECK (char_length(operation) BETWEEN 1 AND 80),
  idempotency_key text NOT NULL CHECK (char_length(idempotency_key) BETWEEN 1 AND 120),
  payload_hash text NOT NULL CHECK (char_length(payload_hash) = 64),
  response_json jsonb NOT NULL,
  created_at timestamptz(3) NOT NULL DEFAULT now(),
  UNIQUE (project_id, actor_scope, operation, idempotency_key)
);
CREATE INDEX mk_idempotency_project_created_idx ON mk_idempotency_records(project_id, created_at DESC);

CREATE TABLE mk_task_comments (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  project_id uuid NOT NULL REFERENCES mk_projects(id) ON DELETE CASCADE,
  task_id uuid NOT NULL REFERENCES mk_tasks(id) ON DELETE CASCADE,
  author_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
  author_label text NOT NULL CHECK (char_length(author_label) BETWEEN 1 AND 120),
  kind text NOT NULL DEFAULT 'COMMENT'
    CHECK (kind IN ('COMMENT', 'REVISION_REQUEST', 'BLOCK_NOTE', 'REOPEN_NOTE', 'APPROVAL_NOTE')),
  body_md text NOT NULL CHECK (char_length(body_md) BETWEEN 1 AND 4000),
  mentions jsonb NOT NULL DEFAULT '[]'::jsonb,
  created_at timestamptz(3) NOT NULL DEFAULT now()
);
CREATE INDEX mk_task_comments_task_created_idx ON mk_task_comments(project_id, task_id, created_at ASC);

CREATE TABLE mk_task_status_events (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  project_id uuid NOT NULL REFERENCES mk_projects(id) ON DELETE CASCADE,
  task_id uuid NOT NULL REFERENCES mk_tasks(id) ON DELETE CASCADE,
  task_code text NOT NULL CHECK (char_length(task_code) BETWEEN 1 AND 32),
  from_status text NOT NULL CHECK (char_length(from_status) BETWEEN 1 AND 32),
  to_status text NOT NULL CHECK (char_length(to_status) BETWEEN 1 AND 32),
  reason text NOT NULL DEFAULT '' CHECK (char_length(reason) <= 500),
  actor_label text NOT NULL CHECK (char_length(actor_label) BETWEEN 1 AND 120),
  created_at timestamptz(3) NOT NULL DEFAULT now()
);
CREATE INDEX mk_task_status_events_project_created_idx ON mk_task_status_events(project_id, created_at DESC);
CREATE INDEX mk_task_status_events_task_idx ON mk_task_status_events(task_id, created_at ASC);

-- Supabase public schema Data API lockdown (Go backend connects as DB owner/service role)
ALTER TABLE mk_idempotency_records ENABLE ROW LEVEL SECURITY;
ALTER TABLE mk_task_comments ENABLE ROW LEVEL SECURITY;
ALTER TABLE mk_task_status_events ENABLE ROW LEVEL SECURITY;

-- +goose Down
DROP TABLE mk_task_status_events;
DROP TABLE mk_task_comments;
DROP TABLE mk_idempotency_records;
DROP INDEX mk_tasks_project_status_pos_idx;
ALTER TABLE mk_tasks
  DROP COLUMN reviewer_label,
  DROP COLUMN status_changed_at,
  DROP COLUMN reopen_count,
  DROP COLUMN position;
ALTER TABLE mk_projects
  DROP COLUMN order_version;
