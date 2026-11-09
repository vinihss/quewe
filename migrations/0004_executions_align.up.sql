-- Align executions table with the richer execution model used by the application.
-- Forward-only migration (see AGENTS.md). Safe to run on databases initialized from 0001.

ALTER TABLE executions ADD COLUMN IF NOT EXISTS max_attempts INT NOT NULL DEFAULT 1;
ALTER TABLE executions ADD COLUMN IF NOT EXISTS worker_id TEXT;
ALTER TABLE executions ADD COLUMN IF NOT EXISTS started_at TIMESTAMPTZ;
ALTER TABLE executions ADD COLUMN IF NOT EXISTS finished_at TIMESTAMPTZ;
ALTER TABLE executions ADD COLUMN IF NOT EXISTS cancel_requested_at TIMESTAMPTZ;
ALTER TABLE executions ADD COLUMN IF NOT EXISTS redrive_count INT NOT NULL DEFAULT 0;
ALTER TABLE executions ADD COLUMN IF NOT EXISTS result_ref TEXT;
ALTER TABLE executions ADD COLUMN IF NOT EXISTS error_code TEXT;
ALTER TABLE executions ADD COLUMN IF NOT EXISTS error_message TEXT;
-- Compatibility: some repository paths reference executions.available_at.
ALTER TABLE executions ADD COLUMN IF NOT EXISTS available_at TIMESTAMPTZ;
