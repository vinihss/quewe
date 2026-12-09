-- Capability catalog (server-defined capabilities with contracts/templates)
CREATE TABLE IF NOT EXISTS capabilities (
    id UUID PRIMARY KEY,
    name TEXT UNIQUE NOT NULL,
    description TEXT,
    category TEXT,
    builtin BOOLEAN NOT NULL DEFAULT FALSE,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    version INT NOT NULL DEFAULT 1,
    executor_type TEXT NOT NULL DEFAULT 'template',
    handler TEXT,
    contract_schema JSONB,
    params_schema JSONB,
    defaults JSONB,
    config_schema JSONB,
    overrides JSONB,
    allowed_overrides JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_capabilities_name ON capabilities (name);
CREATE INDEX IF NOT EXISTS idx_capabilities_enabled ON capabilities (enabled) WHERE enabled = TRUE;

-- Per-worker capability configuration (sync state + local overrides)
CREATE TABLE IF NOT EXISTS worker_capability_configs (
    worker_id TEXT NOT NULL REFERENCES workers(worker_id) ON DELETE CASCADE,
    capability_name TEXT NOT NULL,
    contract_version INT NOT NULL DEFAULT 1,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    params JSONB,
    overrides JSONB,
    synced_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (worker_id, capability_name)
);

CREATE INDEX IF NOT EXISTS idx_worker_cap_configs_cap ON worker_capability_configs (capability_name);

-- Seed builtin capabilities
INSERT INTO capabilities (id, name, description, category, builtin, enabled, version, executor_type, handler, contract_schema, params_schema, defaults, config_schema, allowed_overrides)
VALUES
('11111111-1111-1111-1111-111111111101', 'echo', 'Imprime mensagem no log/saída', 'util', TRUE, TRUE, 1, 'template', 'echo',
 '{"type":"object","required":["message"],"properties":{"message":{"type":"string","description":"Mensagem a ser impressa"}}}'::jsonb,
 '{"type":"object","required":["message"],"properties":{"message":{"type":"string"}}}'::jsonb,
 '{"message":"hello"}'::jsonb,
 '{"type":"object","properties":{"prefix":{"type":"string","default":""}}}'::jsonb,
 '{"prefix":{"type":"boolean"}}'::jsonb),

('11111111-1111-1111-1111-111111111102', 'alert', 'Dispara alerta/notification no ambiente gráfico', 'notification', TRUE, TRUE, 1, 'template', 'alert',
 '{"type":"object","properties":{"title":{"type":"string"},"message":{"type":"string"},"urgency":{"type":"string","enum":["low","normal","critical"]}}}'::jsonb,
 '{"type":"object","required":["message"],"properties":{"title":{"type":"string","default":"Quewe"},"message":{"type":"string"},"urgency":{"type":"string","enum":["low","normal","critical"],"default":"normal"}}}'::jsonb,
 '{"title":"Quewe","urgency":"normal"}'::jsonb,
 '{"type":"object","properties":{"use_notify_send":{"type":"boolean","default":true},"timeout_seconds":{"type":"integer","default":30}}}'::jsonb,
 '{"use_notify_send":{"type":"boolean"},"timeout_seconds":{"type":"boolean"}}'::jsonb),

('11111111-1111-1111-1111-111111111103', 'curl', 'Requisição HTTP controlada', 'http', TRUE, TRUE, 1, 'template', 'curl',
 '{"type":"object","required":["url"],"properties":{"url":{"type":"string"},"method":{"type":"string","enum":["GET","POST","PUT","DELETE","PATCH"],"default":"GET"},"headers":{"type":"object"},"body":{"type":"string"},"timeout_seconds":{"type":"integer","default":30}}}'::jsonb,
 '{"type":"object","required":["url"],"properties":{"url":{"type":"string"},"method":{"type":"string","enum":["GET","POST","PUT","DELETE","PATCH"],"default":"GET"},"headers":{"type":"object"},"body":{"type":"string"},"timeout_seconds":{"type":"integer","default":30}}}'::jsonb,
 '{"method":"GET","timeout_seconds":30}'::jsonb,
 '{"type":"object","properties":{"allow_http":{"type":"boolean","default":false},"allowlist_hosts":{"type":"array","items":{"type":"string"}},"timeout_seconds":{"type":"integer","default":30}}}'::jsonb,
 '{"allow_http":{"type":"boolean"},"allowlist_hosts":{"type":"boolean"},"timeout_seconds":{"type":"boolean"}}'::jsonb),

('11111111-1111-1111-1111-111111111104', 'bash', 'Execução shell controlada (template restrito)', 'shell', TRUE, TRUE, 1, 'template', 'bash',
 '{"type":"object","required":["command"],"properties":{"command":{"type":"string","description":"Comando a executar (controlado pelo template/allowlist)"}}}'::jsonb,
 '{"type":"object","required":["command"],"properties":{"command":{"type":"string"}}}'::jsonb,
 '{}'::jsonb,
 '{"type":"object","properties":{"allowlist":{"type":"array","items":{"type":"string"}},"workdir":{"type":"string"},"env":{"type":"object"},"timeout_seconds":{"type":"integer","default":60}}}'::jsonb,
 '{"allowlist":{"type":"boolean"},"workdir":{"type":"boolean"},"env":{"type":"boolean"},"timeout_seconds":{"type":"boolean"}}'::jsonb)
ON CONFLICT (name) DO NOTHING;
