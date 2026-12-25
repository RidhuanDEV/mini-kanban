-- +goose Up
CREATE TABLE mk_project_members (
  project_id uuid NOT NULL REFERENCES mk_projects(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  member_role text NOT NULL DEFAULT 'MEMBER'
    CHECK (member_role IN ('OWNER', 'ADMIN', 'MEMBER', 'VIEWER')),
  created_at timestamptz(3) NOT NULL DEFAULT now(),
  updated_at timestamptz(3) NOT NULL DEFAULT now(),
  PRIMARY KEY (project_id, user_id)
);
CREATE INDEX mk_project_members_user_id_idx ON mk_project_members(user_id);

INSERT INTO mk_project_members (project_id, user_id, member_role)
SELECT id, owner_user_id, 'OWNER'
FROM mk_projects
ON CONFLICT (project_id, user_id) DO NOTHING;

ALTER TABLE mk_tasks
  ADD COLUMN assignee_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
  ADD COLUMN assignee_label text NOT NULL DEFAULT '' CHECK (char_length(assignee_label) <= 120);

CREATE INDEX mk_tasks_project_assignee_idx ON mk_tasks(project_id, assignee_user_id)
  WHERE assignee_user_id IS NOT NULL;

CREATE TABLE mk_synced_commits (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  project_id uuid NOT NULL REFERENCES mk_projects(id) ON DELETE CASCADE,
  commit_sha text NOT NULL CHECK (char_length(commit_sha) BETWEEN 7 AND 64),
  author_label text NOT NULL DEFAULT '' CHECK (char_length(author_label) <= 120),
  message text NOT NULL CHECK (char_length(message) <= 1000),
  matched_task_codes jsonb NOT NULL DEFAULT '[]'::jsonb,
  synced_at timestamptz(3) NOT NULL DEFAULT now(),
  UNIQUE (project_id, commit_sha)
);
CREATE INDEX mk_synced_commits_project_synced_idx ON mk_synced_commits(project_id, synced_at DESC);

-- Supabase public schema Data API lockdown (Go backend connects as DB owner/service role)
ALTER TABLE mk_project_members ENABLE ROW LEVEL SECURITY;
ALTER TABLE mk_synced_commits ENABLE ROW LEVEL SECURITY;

-- +goose Down
DROP TABLE mk_synced_commits;
DROP INDEX mk_tasks_project_assignee_idx;
ALTER TABLE mk_tasks
  DROP COLUMN assignee_label,
  DROP COLUMN assignee_user_id;
DROP TABLE mk_project_members;
