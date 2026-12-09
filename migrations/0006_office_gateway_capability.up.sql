-- Builtin template capability: communicate with office-agent gateway (WS/HTTP)
INSERT INTO capabilities (
    id, name, description, category, builtin, enabled, version, executor_type, handler,
    contract_schema, params_schema, defaults, config_schema, allowed_overrides
) VALUES (
    '11111111-1111-1111-1111-111111111105',
    'office.gateway',
    'Comunica com o office-agent gateway (WS/HTTP): health, sessões, envio de mensagens e comandos',
    'integration',
    TRUE, TRUE, 1, 'template', 'office.gateway',
    '{
      "type":"object",
      "required":["action"],
      "properties":{
        "action":{"type":"string","enum":["health","ping","session_list","session_create","session_destroy","send_message","commands_list","command_invoke"],"description":"Operação no gateway"},
        "gateway_ws_url":{"type":"string","description":"URL WS do gateway (default ws://127.0.0.1:4097)"},
        "gateway_http_url":{"type":"string","description":"URL HTTP do gateway (default http://127.0.0.1:4098)"},
        "auth_token":{"type":"string","description":"Token de autenticação do gateway"},
        "title":{"type":"string","description":"Título da sessão (session_create)"},
        "agent":{"type":"string","description":"Agente (session_create/send_message/command_invoke)"},
        "session_id":{"type":"string","description":"ID da sessão"},
        "client_id":{"type":"string","description":"Filtro de client_id (session_list)"},
        "text":{"type":"string","description":"Texto da mensagem (send_message)"},
        "name":{"type":"string","description":"Nome do comando (command_invoke)"},
        "args":{"type":"string","description":"Argumentos do comando (command_invoke)"},
        "timeout_seconds":{"type":"integer","description":"Timeout da operação (s)","default":30}
      }
    }'::jsonb,
    '{
      "type":"object",
      "required":["action"],
      "properties":{
        "action":{"type":"string","enum":["health","ping","session_list","session_create","session_destroy","send_message","commands_list","command_invoke"]},
        "gateway_ws_url":{"type":"string"},
        "gateway_http_url":{"type":"string"},
        "auth_token":{"type":"string"},
        "title":{"type":"string"},
        "agent":{"type":"string"},
        "session_id":{"type":"string"},
        "client_id":{"type":"string"},
        "text":{"type":"string"},
        "name":{"type":"string"},
        "args":{"type":"string"},
        "timeout_seconds":{"type":"integer","default":30}
      }
    }'::jsonb,
    '{"gateway_ws_url":"ws://127.0.0.1:4097","gateway_http_url":"http://127.0.0.1:4099","timeout_seconds":30}'::jsonb,
    '{"type":"object","properties":{"gateway_ws_url":{"type":"string"},"gateway_http_url":{"type":"string"},"auth_token":{"type":"string"},"default_agent":{"type":"string"}}}'::jsonb,
    '{"gateway_ws_url":{"type":"boolean"},"gateway_http_url":{"type":"boolean"},"auth_token":{"type":"boolean"},"default_agent":{"type":"boolean"}}'::jsonb
) ON CONFLICT (name) DO NOTHING;
