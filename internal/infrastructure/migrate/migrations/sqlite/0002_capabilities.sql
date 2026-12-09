-- Builtin capability catalog (ported from Postgres migrations 0005-0009).
-- Seed builtin capabilities
INSERT INTO capabilities (id, name, description, category, builtin, enabled, version, executor_type, handler, contract_schema, params_schema, defaults, config_schema, allowed_overrides)
VALUES
('11111111-1111-1111-1111-111111111101', 'echo', 'Imprime mensagem no log/saída', 'util', TRUE, TRUE, 1, 'template', 'echo',
 '{"type":"object","required":["message"],"properties":{"message":{"type":"string","description":"Mensagem a ser impressa"}}}',
 '{"type":"object","required":["message"],"properties":{"message":{"type":"string"}}}',
 '{"message":"hello"}',
 '{"type":"object","properties":{"prefix":{"type":"string","default":""}}}',
 '{"prefix":{"type":"boolean"}}'),

('11111111-1111-1111-1111-111111111102', 'alert', 'Dispara alerta/notification no ambiente gráfico', 'notification', TRUE, TRUE, 1, 'template', 'alert',
 '{"type":"object","properties":{"title":{"type":"string"},"message":{"type":"string"},"urgency":{"type":"string","enum":["low","normal","critical"]}}}',
 '{"type":"object","required":["message"],"properties":{"title":{"type":"string","default":"Quewe"},"message":{"type":"string"},"urgency":{"type":"string","enum":["low","normal","critical"],"default":"normal"}}}',
 '{"title":"Quewe","urgency":"normal"}',
 '{"type":"object","properties":{"use_notify_send":{"type":"boolean","default":true},"timeout_seconds":{"type":"integer","default":30}}}',
 '{"use_notify_send":{"type":"boolean"},"timeout_seconds":{"type":"boolean"}}'),

('11111111-1111-1111-1111-111111111103', 'curl', 'Requisição HTTP controlada', 'http', TRUE, TRUE, 1, 'template', 'curl',
 '{"type":"object","required":["url"],"properties":{"url":{"type":"string"},"method":{"type":"string","enum":["GET","POST","PUT","DELETE","PATCH"],"default":"GET"},"headers":{"type":"object"},"body":{"type":"string"},"timeout_seconds":{"type":"integer","default":30}}}',
 '{"type":"object","required":["url"],"properties":{"url":{"type":"string"},"method":{"type":"string","enum":["GET","POST","PUT","DELETE","PATCH"],"default":"GET"},"headers":{"type":"object"},"body":{"type":"string"},"timeout_seconds":{"type":"integer","default":30}}}',
 '{"method":"GET","timeout_seconds":30}',
 '{"type":"object","properties":{"allow_http":{"type":"boolean","default":false},"allowlist_hosts":{"type":"array","items":{"type":"string"}},"timeout_seconds":{"type":"integer","default":30}}}',
 '{"allow_http":{"type":"boolean"},"allowlist_hosts":{"type":"boolean"},"timeout_seconds":{"type":"boolean"}}'),

('11111111-1111-1111-1111-111111111104', 'bash', 'Execução shell controlada (template restrito)', 'shell', TRUE, TRUE, 1, 'template', 'bash',
 '{"type":"object","required":["command"],"properties":{"command":{"type":"string","description":"Comando a executar (controlado pelo template/allowlist)"}}}',
 '{"type":"object","required":["command"],"properties":{"command":{"type":"string"}}}',
 '{}',
 '{"type":"object","properties":{"allowlist":{"type":"array","items":{"type":"string"}},"workdir":{"type":"string"},"env":{"type":"object"},"timeout_seconds":{"type":"integer","default":60}}}',
 '{"allowlist":{"type":"boolean"},"workdir":{"type":"boolean"},"env":{"type":"boolean"},"timeout_seconds":{"type":"boolean"}}')
ON CONFLICT (name) DO NOTHING;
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
    }',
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
    }',
    '{"gateway_ws_url":"ws://127.0.0.1:4097","gateway_http_url":"http://127.0.0.1:4099","timeout_seconds":30}',
    '{"type":"object","properties":{"gateway_ws_url":{"type":"string"},"gateway_http_url":{"type":"string"},"auth_token":{"type":"string"},"default_agent":{"type":"string"}}}',
    '{"gateway_ws_url":{"type":"boolean"},"gateway_http_url":{"type":"boolean"},"auth_token":{"type":"boolean"},"default_agent":{"type":"boolean"}}'
) ON CONFLICT (name) DO NOTHING;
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
    }',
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
    }',
    '{"action":"send_message"}',
    '{
      "type":"object",
      "properties":{
        "bot_token_ref":{"type":"string","description":"Nome da env var que contém o token do bot (segredo por referência)"},
        "default_chat_id":{"oneOf":[{"type":"integer"},{"type":"string"}],"description":"chat_id padrão quando omitido no payload"},
        "parse_mode_default":{"type":"string","enum":["MarkdownV2","HTML","Markdown"]},
        "disable_notification_default":{"type":"boolean","default":false},
        "timeout_seconds":{"type":"integer","default":30}
      }
    }',
    '{"bot_token_ref":{"type":"boolean"},"default_chat_id":{"type":"boolean"},"parse_mode_default":{"type":"boolean"},"disable_notification_default":{"type":"boolean"},"timeout_seconds":{"type":"boolean"}}'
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
    }',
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
    }',
    '{"timeout_seconds":30}',
    '{
      "type":"object",
      "properties":{
        "base_url":{"type":"string","description":"URL base do raggai (default http://127.0.0.1:3000)"},
        "default_domain":{"type":"string"},
        "timeout_seconds":{"type":"integer","default":30}
      }
    }',
    '{"base_url":{"type":"boolean"},"default_domain":{"type":"boolean"},"timeout_seconds":{"type":"boolean"}}'
) ON CONFLICT (name) DO NOTHING;

-- 3) Formalize office.gateway: align action names (session.* / commands.* / message.send),
--    use auth_token_ref (secret by ref), and update defaults/config schema. Bump version.
UPDATE capabilities SET
  version = max(version, 1) + 1,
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
  }',
  params_schema = '{
    "type":"object","required":["action"],
    "properties":{
      "action":{"type":"string"},
      "client_id":{"type":"string"},"session_id":{"type":"string"},"title":{"type":"string"},
      "agent":{"type":"string"},"model":{"type":"object"},"name":{"type":"string"},"args":{"type":"string"},
      "text":{"type":"string"},"parts":{"type":"array"},"timeout_seconds":{"type":"integer"}
    }
  }',
  defaults = '{"gateway_ws_url":"ws://127.0.0.1:4097","gateway_http_url":"http://127.0.0.1:4098","timeout_seconds":30}',
  config_schema = '{
    "type":"object",
    "properties":{
      "gateway_ws_url":{"type":"string","description":"URL WS do gateway"},
      "gateway_http_url":{"type":"string","description":"URL HTTP do gateway"},
      "auth_token_ref":{"type":"string","description":"Nome da env var com o token do gateway (segredo por referência)"},
      "default_agent":{"type":"string"},
      "timeout_seconds":{"type":"integer","default":30}
    }
  }',
  allowed_overrides = '{"gateway_ws_url":{"type":"boolean"},"gateway_http_url":{"type":"boolean"},"auth_token_ref":{"type":"boolean"},"default_agent":{"type":"boolean"},"timeout_seconds":{"type":"boolean"}}',
  updated_at = CURRENT_TIMESTAMP
WHERE name = 'office.gateway' AND builtin = TRUE;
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
    }',
    '{
      "type":"object","required":["action"],
      "properties":{
        "action":{"type":"string"},"session_id":{"type":"string"},"title":{"type":"string"},
        "limit":{"type":"integer"},"text":{"type":"string"},"parts":{"type":"array"},
        "agent":{"type":"string"},"model":{"type":"object"},"no_reply":{"type":"boolean"},"timeout_seconds":{"type":"integer"}
      }
    }',
    '{"base_url":"http://127.0.0.1:4096","username":"opencode","timeout_seconds":30}',
    '{
      "type":"object",
      "properties":{
        "base_url":{"type":"string","description":"URL base do opencode server"},
        "username":{"type":"string","description":"Usuário basic auth (default opencode)"},
        "username_ref":{"type":"string","description":"Env var com usuário basic auth"},
        "password_ref":{"type":"string","description":"Env var com senha basic auth (segredo por referência)"},
        "timeout_seconds":{"type":"integer","default":30}
      }
    }',
    '{"base_url":{"type":"boolean"},"username":{"type":"boolean"},"username_ref":{"type":"boolean"},"password_ref":{"type":"boolean"},"timeout_seconds":{"type":"boolean"}}'
) ON CONFLICT (name) DO NOTHING;
-- Extend office.raggai with write/coordination action (memorize) for domain-specific control records.
UPDATE capabilities SET
  version = max(version, 1) + 1,
  description = 'Consulta/gestão da memória híbrida raggai (HTTP API: search, records, memorize, graph, snapshots).',
  contract_schema = '{
    "type":"object",
    "required":["action"],
    "properties":{
      "action":{"type":"string","enum":["status","domains","search","records","graph","graph.audit","snapshot.list","snapshot.create","rollback","memorize"]},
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
      "version_id":{"type":"string"},
      "rawText":{"type":"string","description":"Texto a memorizar (memorize)"},
      "text":{"type":"string","description":"Alias de rawText (memorize)"},
      "entity":{"type":"string"},
      "relation":{"type":"string"},
      "target":{"type":"string"},
      "path":{"type":"string"},
      "id":{"type":"string"},
      "meta":{"type":"object"}
    },
    "allOf":[
      {"if":{"properties":{"action":{"const":"search"}}},"then":{"anyOf":[{"required":["query"]},{"required":["keywords"]}]}},
      {"if":{"properties":{"action":{"const":"rollback"}}},"then":{"required":["version_id"]}},
      {"if":{"properties":{"action":{"const":"memorize"}}},"then":{"anyOf":[{"required":["rawText"]},{"required":["text"]}]}}
    ],
    "additionalProperties":false
  }',
  params_schema = '{
    "type":"object",
    "required":["action"],
    "properties":{
      "action":{"type":"string","enum":["status","domains","search","records","graph","graph.audit","snapshot.list","snapshot.create","rollback","memorize"]},
      "domain":{"type":"string"},"all":{"type":"boolean"},"query":{"type":"string"},
      "keywords":{"type":"array","items":{"type":"string"}},"domains":{"type":"array","items":{"type":"string"}},
      "limit":{"type":"integer"},"offset":{"type":"integer"},"type":{"type":"string"},"q":{"type":"string"},
      "description":{"type":"string"},"version_id":{"type":"string"},
      "rawText":{"type":"string"},"text":{"type":"string"},"entity":{"type":"string"},"relation":{"type":"string"},
      "target":{"type":"string"},"path":{"type":"string"},"id":{"type":"string"},"meta":{"type":"object"}
    }
  }',
  updated_at = CURRENT_TIMESTAMP
WHERE name = 'office.raggai' AND builtin = TRUE;
