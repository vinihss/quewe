-- SQLite schema for single-binary deployments.
-- Types: TEXT for IDs/timestamps/JSON, INTEGER for booleans.
-- Timestamps are stored in UTC by the application (modernc.org/sqlite _time_format=sqlite).

CREATE TABLE IF NOT EXISTS principals (
    id TEXT PRIMARY KEY,
    kind TEXT NOT NULL,
    name TEXT NOT NULL,
    token_hash TEXT,
    active INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_principals_token_hash
    ON principals(token_hash) WHERE token_hash IS NOT NULL;

CREATE TABLE IF NOT EXISTS tasks (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL REFERENCES principals(id),
    name TEXT NOT NULL,
    type TEXT NOT NULL,
    description TEXT,
    payload TEXT CHECK (payload IS NULL OR json_valid(payload)),
    target_capability TEXT NOT NULL,
    target_worker_id TEXT,
    timeout_seconds INTEGER NOT NULL,
    max_retries INTEGER NOT NULL,
    priority INTEGER NOT NULL,
    enabled INTEGER NOT NULL DEFAULT 1,
    deleted_at TIMESTAMP,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (owner_id, name)
);
CREATE INDEX IF NOT EXISTS idx_tasks_owner_created ON tasks(owner_id, created_at DESC);

CREATE TABLE IF NOT EXISTS task_schedules (
    task_id TEXT PRIMARY KEY REFERENCES tasks(id) ON DELETE CASCADE,
    type TEXT NOT NULL,
    expression TEXT,
    timezone TEXT,
    run_at TIMESTAMP,
    next_run_at TIMESTAMP,
    last_run_at TIMESTAMP,
    misfire_policy TEXT,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_task_schedules_due ON task_schedules(next_run_at) WHERE next_run_at IS NOT NULL;

CREATE TABLE IF NOT EXISTS executions (
    id TEXT PRIMARY KEY,
    task_id TEXT NOT NULL REFERENCES tasks(id),
    owner_id TEXT NOT NULL REFERENCES principals(id),
    scheduled_for TIMESTAMP,
    status TEXT NOT NULL,
    attempt INTEGER NOT NULL DEFAULT 1,
    max_attempts INTEGER NOT NULL DEFAULT 1,
    worker_id TEXT,
    started_at TIMESTAMP,
    finished_at TIMESTAMP,
    cancel_requested_at TIMESTAMP,
    redrive_count INTEGER NOT NULL DEFAULT 0,
    result_ref TEXT,
    error_code TEXT,
    error_message TEXT,
    available_at TIMESTAMP,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (task_id, scheduled_for)
);
CREATE INDEX IF NOT EXISTS idx_executions_task_created ON executions(task_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_executions_owner_created ON executions(owner_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_executions_status ON executions(status);

CREATE TABLE IF NOT EXISTS queue_messages (
    id TEXT PRIMARY KEY,
    execution_id TEXT NOT NULL,
    queue TEXT NOT NULL,
    capability TEXT NOT NULL,
    priority INTEGER NOT NULL DEFAULT 0 CHECK (priority BETWEEN 0 AND 9),
    available_at TIMESTAMP NOT NULL,
    status TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','reserved','completed','dead_letter')),
    attempts INTEGER NOT NULL DEFAULT 0,
    reserved_by TEXT,
    lease_expires_at TIMESTAMP,
    lease_generation INTEGER NOT NULL DEFAULT 0,
    trace_context TEXT CHECK (trace_context IS NULL OR json_valid(trace_context)),
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (execution_id)
);
CREATE INDEX IF NOT EXISTS idx_queue_ready ON queue_messages (status, available_at);
CREATE INDEX IF NOT EXISTS idx_queue_reserved ON queue_messages (status, lease_expires_at);
CREATE INDEX IF NOT EXISTS idx_queue_capability ON queue_messages (capability, status, available_at);

CREATE TABLE IF NOT EXISTS workers (
    worker_id TEXT PRIMARY KEY,
    hostname TEXT,
    version TEXT,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','draining','offline')),
    concurrency INTEGER NOT NULL DEFAULT 1,
    last_heartbeat_at TIMESTAMP,
    registered_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    metadata TEXT CHECK (metadata IS NULL OR json_valid(metadata))
);

CREATE TABLE IF NOT EXISTS worker_capabilities (
    worker_id TEXT NOT NULL REFERENCES workers(worker_id) ON DELETE CASCADE,
    capability TEXT NOT NULL,
    PRIMARY KEY (worker_id, capability)
);

CREATE TABLE IF NOT EXISTS task_groups (
    id TEXT PRIMARY KEY,
    parent_execution_id TEXT NOT NULL,
    policy TEXT NOT NULL CHECK (policy IN ('all_completed','all_settled','minimum_success','first_success')),
    min_success INTEGER NOT NULL DEFAULT 0,
    deadline TIMESTAMP,
    status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open','completed','completed_partial','failed','cancelled')),
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_task_groups_parent ON task_groups (parent_execution_id);
CREATE INDEX IF NOT EXISTS idx_task_groups_status ON task_groups (status);

CREATE TABLE IF NOT EXISTS group_members (
    group_id TEXT NOT NULL REFERENCES task_groups(id) ON DELETE CASCADE,
    execution_id TEXT NOT NULL REFERENCES executions(id),
    required INTEGER NOT NULL DEFAULT 1,
    joined_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (group_id, execution_id)
);
CREATE INDEX IF NOT EXISTS idx_group_members_execution ON group_members (execution_id);

CREATE TABLE IF NOT EXISTS capabilities (
    id TEXT PRIMARY KEY,
    name TEXT UNIQUE NOT NULL,
    description TEXT,
    category TEXT,
    builtin INTEGER NOT NULL DEFAULT 0,
    enabled INTEGER NOT NULL DEFAULT 1,
    version INTEGER NOT NULL DEFAULT 1,
    executor_type TEXT NOT NULL DEFAULT 'template',
    handler TEXT,
    contract_schema TEXT CHECK (contract_schema IS NULL OR json_valid(contract_schema)),
    params_schema TEXT CHECK (params_schema IS NULL OR json_valid(params_schema)),
    defaults TEXT CHECK (defaults IS NULL OR json_valid(defaults)),
    config_schema TEXT CHECK (config_schema IS NULL OR json_valid(config_schema)),
    overrides TEXT CHECK (overrides IS NULL OR json_valid(overrides)),
    allowed_overrides TEXT CHECK (allowed_overrides IS NULL OR json_valid(allowed_overrides)),
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_capabilities_name ON capabilities (name);
CREATE INDEX IF NOT EXISTS idx_capabilities_enabled ON capabilities (enabled) WHERE enabled = 1;

CREATE TABLE IF NOT EXISTS worker_capability_configs (
    worker_id TEXT NOT NULL REFERENCES workers(worker_id) ON DELETE CASCADE,
    capability_name TEXT NOT NULL,
    contract_version INTEGER NOT NULL DEFAULT 1,
    enabled INTEGER NOT NULL DEFAULT 1,
    params TEXT CHECK (params IS NULL OR json_valid(params)),
    overrides TEXT CHECK (overrides IS NULL OR json_valid(overrides)),
    synced_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (worker_id, capability_name)
);
CREATE INDEX IF NOT EXISTS idx_worker_cap_configs_cap ON worker_capability_configs (capability_name);
