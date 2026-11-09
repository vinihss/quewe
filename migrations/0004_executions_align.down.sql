-- Down migration: drop columns added by 0004_executions_align.up.sql.
-- Note: dropping columns is destructive; use with care.

ALTER TABLE executions DROP COLUMN IF EXISTS available_at;
ALTER TABLE executions DROP COLUMN IF EXISTS error_message;
ALTER TABLE executions DROP COLUMN IF EXISTS error_code;
ALTER TABLE executions DROP COLUMN IF EXISTS result_ref;
ALTER TABLE executions DROP COLUMN IF EXISTS redrive_count;
ALTER TABLE executions DROP COLUMN IF EXISTS cancel_requested_at;
ALTER TABLE executions DROP COLUMN IF EXISTS finished_at;
ALTER TABLE executions DROP COLUMN IF EXISTS started_at;
ALTER TABLE executions DROP COLUMN IF EXISTS worker_id;
ALTER TABLE executions DROP COLUMN IF EXISTS max_attempts;
