-- +goose Up
ALTER TABLE mk_mockup_artifacts
  ADD COLUMN lifecycle_status text NOT NULL DEFAULT 'ACTIVE'
    CHECK (lifecycle_status IN ('ACTIVE', 'ARCHIVED'));

ALTER TABLE mk_projects
  ADD COLUMN policy_profile text NOT NULL DEFAULT 'GENERAL'
    CHECK (policy_profile IN ('GENERAL', 'SOLO_STRICT', 'STAGED_APPROVAL')),
  ADD COLUMN batch_policy jsonb NOT NULL
    DEFAULT '{"maxSp":21,"maxLightTasks":4,"maxHeavyTasks":1,"heavySpThreshold":8,"lightLabels":["light","chore"],"requireEstimate":false}'::jsonb;

CREATE TABLE mk_artifact_approvals (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  project_id uuid NOT NULL REFERENCES mk_projects(id) ON DELETE CASCADE,
  artifact_kind text NOT NULL CHECK (artifact_kind IN ('DOCUMENT', 'MOCKUP', 'ERD')),
  artifact_code text NOT NULL CHECK (char_length(artifact_code) BETWEEN 1 AND 80),
  approved_version integer NOT NULL CHECK (approved_version >= 1),
  current_version integer NOT NULL CHECK (current_version >= 1),
  status text NOT NULL DEFAULT 'APPROVED' CHECK (status IN ('APPROVED', 'STALE', 'REVOKED')),
  approver_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
  approver_label text NOT NULL CHECK (char_length(approver_label) BETWEEN 1 AND 120),
  note text NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
  created_at timestamptz(3) NOT NULL DEFAULT now(),
  updated_at timestamptz(3) NOT NULL DEFAULT now(),
  UNIQUE (project_id, artifact_kind, artifact_code)
);

CREATE INDEX mk_artifact_approvals_project_idx
  ON mk_artifact_approvals(project_id, artifact_kind, artifact_code);

-- Supabase public schema Data API lockdown (Go backend connects as DB owner/service role)
ALTER TABLE mk_artifact_approvals ENABLE ROW LEVEL SECURITY;

-- +goose Down
DROP TABLE mk_artifact_approvals;
ALTER TABLE mk_projects
  DROP COLUMN batch_policy,
  DROP COLUMN policy_profile;
ALTER TABLE mk_mockup_artifacts
  DROP COLUMN lifecycle_status;
