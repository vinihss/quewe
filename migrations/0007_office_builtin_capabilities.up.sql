-- Phase 1 office built-in capabilities (server-curated): telegram notifications + raggai.
-- Formalizes office.gateway schema/actions to match worker handler.

-- 1) office.telegram: notify user/chat via Telegram Bot API (sendMessage)
INSERT INTO capabilities (
    id, name, description, category, builtin, enabled, version, executor_type, handler,
    contract_schema, params_schema, defaults, config_schema, allowed_overrides
) VALUES (
    '11111111-1111-1111-1111-111111111106',
    'office.telegram',
    'Notificação via Telegram Bot API (sendMessage). Usada como tarefa final de grupos para avisar o usuário.',
    'integration',
    TRUE, TRUE, 1, 'template', 'office.telegram',
    '{
      "type":"object",
      "required":["action","text"],
      "properties":{
        "action":{"type":"string","enum":["send_message"],"description":"Operação Telegram"},
        "chat_id":{"oneOf":[{"type":"integer"},{"type":"string"}],"description":"Chat/usuário destino (ou default_chat_id na config do worker)"},
        "text":{"type":"string","minLength":1,"maxLength":4096,"description":"Texto da mensagem"},
        "parse_mode":{"type":"string","enum":["MarkdownV2","HTML","Markdown"],"description":"Modo de parse"},
        "disable_notification":{"type":"boolean","description":"Enviar silenciosamente"},
        "message_thread_id":{"type":"integer","description":"Thread/tópico (opcional)"},
        "reply_to_message_id":{"type":"integer","description":"Responder mensagem (opcional)"}
      },
      "additionalProperties":false
    }'::jsonb,
    '{
      "type":"object",
      "required":["action"],
      "properties":{
        "action":{"type":"string","enum":["send_message"]},
        "chat_id":{"oneOf":[{"type":"integer"},{"type":"string"}]},
        "text":{"type":"string"},
        "parse_mode":{"type":"string"},
        "disable_notification":{"type":"boolean"},
        "message_thread_id":{"type":"integer"},
        "reply_to_message_id":{"type":"integer"}
      }
    }'::jsonb,
    '{"action":"send_message"}'::jsonb,
    '{
      "type":"object",
      "properties":{
        "bot_token_ref":{"type":"string","description":"Nome da env var que contém o token do bot (segredo por referência)"},
        "default_chat_id":{"oneOf":[{"type":"integer"},{"type":"string"}],"description":"chat_id padrão quando omitido no payload"},
        "parse_mode_default":{"type":"string","enum":["MarkdownV2","HTML","Markdown"]},
        "disable_notification_default":{"type":"boolean","default":false},
        "timeout_seconds":{"type":"integer","default":30}
      }
    }'::jsonb,
    '{"bot_token_ref":{"type":"boolean"},"default_chat_id":{"type":"boolean"},"parse_mode_default":{"type":"boolean"},"disable_notification_default":{"type":"boolean"},"timeout_seconds":{"type":"boolean"}}'::jsonb
) ON CONFLICT (name) DO NOTHING;

-- 2) office.raggai: hybrid RAG memory service (HTTP API)
INSERT INTO capabilities (
    id, name, description, category, builtin, enabled, version, executor_type, handler,
    contract_schema, params_schema, defaults, config_schema, allowed_overrides
) VALUES (
    '11111111-1111-1111-1111-111111111107',
    'office.raggai',
    'Consulta/gestão da memória híbrida raggai (HTTP API: search, records, graph, snapshots).',
    'knowledge',
    TRUE, TRUE, 1, 'template', 'office.raggai',
    '{
      "type":"object",
      "required":["action"],
      "properties":{
        "action":{"type":"string","enum":["status","domains","search","records","graph","graph.audit","snapshot.list","snapshot.create","rollback"]},
        "domain":{"type":"string"},
        "all":{"type":"boolean"},
        "query":{"type":"string"},
        "keywords":{"type":"array","items":{"type":"string"}},
        "domains":{"type":"array","items":{"type":"string"}},
        "limit":{"type":"integer","minimum":1,"maximum":200},
        "offset":{"type":"integer","minimum":0},
        "type":{"type":"string"},
        "q":{"type":"string"},
        "description":{"type":"string"},
        "version_id":{"type":"string"}
      },
      "allOf":[
        {"if":{"properties":{"action":{"const":"search"}}},"then":{"anyOf":[{"required":["query"]},{"required":["keywords"]}]}},
        {"if":{"properties":{"action":{"const":"rollback"}}},"then":{"required":["version_id"]}}
      ],
      "additionalProperties":false
    }'::jsonb,
    '{
      "type":"object",
      "required":["action"],
      "properties":{
        "action":{"type":"string","enum":["status","domains","search","records","graph","graph.audit","snapshot.list","snapshot.create","rollback"]},
        "domain":{"type":"string"},"all":{"type":"boolean"},"query":{"type":"string"},
        "keywords":{"type":"array","items":{"type":"string"}},"domains":{"type":"array","items":{"type":"string"}},
        "limit":{"type":"integer"},"offset":{"type":"integer"},"type":{"type":"string"},"q":{"type":"string"},
        "description":{"type":"string"},"version_id":{"type":"string"}
      }
    }'::jsonb,
    '{"timeout_seconds":30}'::jsonb,
    '{
      "type":"object",
      "properties":{
        "base_url":{"type":"string","description":"URL base do raggai (default http://127.0.0.1:3000)"},
        "default_domain":{"type":"string"},
        "timeout_seconds":{"type":"integer","default":30}
      }
    }'::jsonb,
    '{"base_url":{"type":"boolean"},"default_domain":{"type":"boolean"},"timeout_seconds":{"type":"boolean"}}'::jsonb
) ON CONFLICT (name) DO NOTHING;

-- 3) Formalize office.gateway: align action names (session.* / commands.* / message.send),
--    use auth_token_ref (secret by ref), and update defaults/config schema. Bump version.
UPDATE capabilities SET
  version = GREATEST(version, 1) + 1,
  description = 'Comunica com o office-agent gateway (HTTP/WS): health, sessões, comandos e mensagens.',
  contract_schema = '{
    "type":"object",
    "required":["action"],
    "properties":{
      "action":{"type":"string","enum":["health","ping","session.list","session.create","session.destroy","commands.list","command.invoke","message.send"],"description":"Operação no gateway"},
      "client_id":{"type":"string"},
      "session_id":{"type":"string"},
      "title":{"type":"string"},
      "agent":{"type":"string"},
      "model":{"type":"object","properties":{"providerID":{"type":"string"},"modelID":{"type":"string"}},"required":["providerID","modelID"],"additionalProperties":false},
      "name":{"type":"string"},
      "args":{"type":"string"},
      "text":{"type":"string"},
      "parts":{"type":"array","items":{"type":"object","properties":{"type":{"type":"string"},"text":{"type":"string"}},"required":["type"]}},
      "timeout_seconds":{"type":"integer","default":30}
    },
    "allOf":[
      {"if":{"properties":{"action":{"const":"session.create"}}},"then":{"required":["title"]}},
      {"if":{"properties":{"action":{"enum":["session.destroy","message.send"]}}},"then":{"required":["session_id"]}},
      {"if":{"properties":{"action":{"const":"command.invoke"}}},"then":{"required":["name"]}},
      {"if":{"properties":{"action":{"const":"message.send"}}},"then":{"required":["agent"],"anyOf":[{"required":["text"]},{"required":["parts"]}]}}
    ],
    "additionalProperties":false
  }'::jsonb,
  params_schema = '{
    "type":"object","required":["action"],
    "properties":{
      "action":{"type":"string"},
      "client_id":{"type":"string"},"session_id":{"type":"string"},"title":{"type":"string"},
      "agent":{"type":"string"},"model":{"type":"object"},"name":{"type":"string"},"args":{"type":"string"},
      "text":{"type":"string"},"parts":{"type":"array"},"timeout_seconds":{"type":"integer"}
    }
  }'::jsonb,
  defaults = '{"gateway_ws_url":"ws://127.0.0.1:4097","gateway_http_url":"http://127.0.0.1:4098","timeout_seconds":30}'::jsonb,
  config_schema = '{
    "type":"object",
    "properties":{
      "gateway_ws_url":{"type":"string","description":"URL WS do gateway"},
      "gateway_http_url":{"type":"string","description":"URL HTTP do gateway"},
      "auth_token_ref":{"type":"string","description":"Nome da env var com o token do gateway (segredo por referência)"},
      "default_agent":{"type":"string"},
      "timeout_seconds":{"type":"integer","default":30}
    }
  }'::jsonb,
  allowed_overrides = '{"gateway_ws_url":{"type":"boolean"},"gateway_http_url":{"type":"boolean"},"auth_token_ref":{"type":"boolean"},"default_agent":{"type":"boolean"},"timeout_seconds":{"type":"boolean"}}'::jsonb,
  updated_at = now()
WHERE name = 'office.gateway' AND builtin = TRUE;
