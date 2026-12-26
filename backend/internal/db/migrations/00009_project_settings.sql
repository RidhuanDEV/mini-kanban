-- +goose Up
ALTER TABLE mk_projects
  ADD COLUMN figcraft_dir text NOT NULL DEFAULT '' CHECK (char_length(figcraft_dir) <= 300),
  ADD COLUMN require_figcraft_on_ui boolean NOT NULL DEFAULT true,
  ADD COLUMN repo_url text NOT NULL DEFAULT '' CHECK (char_length(repo_url) <= 300),
  ADD COLUMN default_branch text NOT NULL DEFAULT 'main' CHECK (char_length(default_branch) <= 80),
  ADD COLUMN default_dod_template jsonb NOT NULL DEFAULT '[]'::jsonb,
  ADD COLUMN lease_ttl_minutes integer NOT NULL DEFAULT 30 CHECK (lease_ttl_minutes BETWEEN 5 AND 240),
  ADD COLUMN custom_labels jsonb NOT NULL DEFAULT '[]'::jsonb;

-- +goose Down
ALTER TABLE mk_projects
  DROP COLUMN IF EXISTS custom_labels,
  DROP COLUMN IF EXISTS lease_ttl_minutes,
  DROP COLUMN IF EXISTS default_dod_template,
  DROP COLUMN IF EXISTS default_branch,
  DROP COLUMN IF EXISTS repo_url,
  DROP COLUMN IF EXISTS require_figcraft_on_ui,
  DROP COLUMN IF EXISTS figcraft_dir;
