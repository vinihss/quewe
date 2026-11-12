-- Direct integration template: office.opencode (opencode serve HTTP API, server-curated).
-- Separate from office.gateway: talks directly to opencode server (default http://127.0.0.1:4096).

INSERT INTO capabilities (
    id, name, description, category, builtin, enabled, version, executor_type, handler,
    contract_schema, params_schema, defaults, config_schema, allowed_overrides
) VALUES (
    '11111111-1111-1111-1111-111111111108',
    'office.opencode',
    'Integração direta com o opencode server (HTTP API): info, sessões, mensagens e prompt (request/response).',
    'integration',
    TRUE, TRUE, 1, 'template', 'office.opencode',
    '{
      "type":"object",
      "required":["action"],
      "properties":{
        "action":{"type":"string","enum":["health","info","session.list","session.get","session.create","session.delete","session.messages","session.prompt","session.abort"],"description":"Operação no opencode server"},
        "session_id":{"type":"string","description":"ID da sessão (quando aplicável)"},
        "title":{"type":"string","description":"Título (session.create)"},
        "limit":{"type":"integer","minimum":1,"maximum":200,"description":"Limite (session.list/messages)"},
        "text":{"type":"string","description":"Texto do prompt (session.prompt)"},
        "parts":{"type":"array","items":{"type":"object"},"description":"Parts do prompt (session.prompt)"},
        "agent":{"type":"string"},
        "model":{"type":"object","properties":{"providerID":{"type":"string"},"modelID":{"type":"string"}},"additionalProperties":false},
        "no_reply":{"type":"boolean","description":"Se true, envia sem aguardar resposta do agente (quando suportado)"},
        "timeout_seconds":{"type":"integer","default":30}
      },
      "allOf":[
        {"if":{"properties":{"action":{"enum":["session.get","session.delete","session.messages","session.prompt","session.abort"]}}},"then":{"required":["session_id"]}},
        {"if":{"properties":{"action":{"const":"session.prompt"}}},"then":{"anyOf":[{"required":["text"]},{"required":["parts"]}]}}
      ],
      "additionalProperties":false
    }'::jsonb,
    '{
      "type":"object","required":["action"],
      "properties":{
        "action":{"type":"string"},"session_id":{"type":"string"},"title":{"type":"string"},
        "limit":{"type":"integer"},"text":{"type":"string"},"parts":{"type":"array"},
        "agent":{"type":"string"},"model":{"type":"object"},"no_reply":{"type":"boolean"},"timeout_seconds":{"type":"integer"}
      }
    }'::jsonb,
    '{"base_url":"http://127.0.0.1:4096","username":"opencode","timeout_seconds":30}'::jsonb,
    '{
      "type":"object",
      "properties":{
        "base_url":{"type":"string","description":"URL base do opencode server"},
        "username":{"type":"string","description":"Usuário basic auth (default opencode)"},
        "username_ref":{"type":"string","description":"Env var com usuário basic auth"},
        "password_ref":{"type":"string","description":"Env var com senha basic auth (segredo por referência)"},
        "timeout_seconds":{"type":"integer","default":30}
      }
    }'::jsonb,
    '{"base_url":{"type":"boolean"},"username":{"type":"boolean"},"username_ref":{"type":"boolean"},"password_ref":{"type":"boolean"},"timeout_seconds":{"type":"boolean"}}'::jsonb
) ON CONFLICT (name) DO NOTHING;
