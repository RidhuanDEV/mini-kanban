-- +goose Up
ALTER TABLE mk_tasks
  ADD COLUMN labels jsonb NOT NULL DEFAULT '[]'::jsonb;

-- +goose Down
ALTER TABLE mk_tasks
  DROP COLUMN IF EXISTS labels;
