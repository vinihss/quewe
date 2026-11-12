-- Revert phase 1 office builtins: remove telegram/raggai and restore office.gateway v1 shape (best-effort).

DELETE FROM capabilities WHERE name = 'office.telegram' AND builtin = TRUE;
DELETE FROM capabilities WHERE name = 'office.raggai' AND builtin = TRUE;

UPDATE capabilities SET
  version = GREATEST(version - 1, 1),
  description = 'Comunica com o office-agent gateway (WS/HTTP): health, sessões, envio de mensagens e comandos',
  contract_schema = '{
    "type":"object",
    "required":["action"],
    "properties":{
      "action":{"type":"string","enum":["health","ping","session_list","session_create","session_destroy","send_message","commands_list","command_invoke"],"description":"Operação no gateway"},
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
  params_schema = '{
    "type":"object",
    "required":["action"],
    "properties":{
      "action":{"type":"string","enum":["health","ping","session_list","session_create","session_destroy","send_message","commands_list","command_invoke"]},
      "gateway_ws_url":{"type":"string"},"gateway_http_url":{"type":"string"},"auth_token":{"type":"string"},
      "title":{"type":"string"},"agent":{"type":"string"},"session_id":{"type":"string"},"client_id":{"type":"string"},
      "text":{"type":"string"},"name":{"type":"string"},"args":{"type":"string"},"timeout_seconds":{"type":"integer","default":30}
    }
  }'::jsonb,
  defaults = '{"gateway_ws_url":"ws://127.0.0.1:4097","gateway_http_url":"http://127.0.0.1:4099","timeout_seconds":30}'::jsonb,
  config_schema = '{"type":"object","properties":{"gateway_ws_url":{"type":"string"},"gateway_http_url":{"type":"string"},"auth_token":{"type":"string"},"default_agent":{"type":"string"}}}'::jsonb,
  allowed_overrides = '{"gateway_ws_url":{"type":"boolean"},"gateway_http_url":{"type":"boolean"},"auth_token":{"type":"boolean"},"default_agent":{"type":"boolean"}}'::jsonb,
  updated_at = now()
WHERE name = 'office.gateway' AND builtin = TRUE;
