# Office built-in capabilities (fase 1)

Capabilities **builtin** do worker, curadas no catálogo do servidor (server-curated). O cliente/tarefa não cria capabilities; seleciona uma do catálogo e envia `payload` conforme `contract_schema`.

Escopo (fase 1 + extensão): `office.gateway`, `office.raggai`, `office.telegram`, `office.opencode` (integração direta com o opencode server). Fora de escopo: `voice`, `kokoro`.

> Implementação: seeds em `migrations/0005_capabilities.up.sql`/`0006_*`/`0007_office_builtin_capabilities.up.sql`/`0008_office_opencode_capability.up.sql`; handlers no worker (`cmd/quewe/worker_cmd.go`).

## Modelo (resumo)

- **Catálogo (server):** `capabilities` define nome, versão, `executor_type`/`handler`, `contract_schema` (payload da task), `params_schema`, `defaults`, `config_schema`, `allowed_overrides`.
- **Config por worker:** `worker_capability_configs` + sync (`/api/v1/capabilities/sync`) entrega `defaults/params/overrides` ao worker, que persiste em `~/.config/quewe/capabilities.<worker_id>.json`.
- **Execução:** worker consome mensagem, despacha por `capability`/handler builtin e faz ACK/NACK com resultado.
- **Roteamento:** tarefa mira `target.capability`; broker entrega a worker com a capability registrada.

## Segredos e configuração (convenção do worker)

- **Segredos por referência, nunca no payload/log.** Campos de config `*_ref` (ex.: `auth_token_ref`, `bot_token_ref`) indicam o **nome da variável de ambiente** no host do worker que contém o segredo. O handler resolve em runtime: `valor = os.Getenv(ref)`.
- **Precedência de configuração efetiva (merge):** `defaults` (catálogo) ← `params` (config do worker, sync) ← `overrides` (worker) ← `payload` da task. O payload tem precedência final para campos da operação; segredos e endpoints-base devem vir preferencialmente da config do worker.
- **Limites:** respeitar `timeout_seconds`; resultados grandes referenciar por URI/artefato (não inflar inline). Sem shell arbitrário vindo do cliente — ações tipadas/allowlisted.

---

## `office.telegram` — notificação via Telegram Bot API

**Objetivo:** enviar mensagem ao usuário (ex.: tarefa final de um `task_group` para notificar conclusão). O worker chama a Bot API direto (`POST https://api.telegram.org/bot<token>/sendMessage`), independente do processo `telegram-go`.

- **Handler:** `office.telegram`
- **Ação:** `send_message`

### Config do worker (`config_schema`)
| Campo | Tipo | Descrição |
|---|---|---|
| `bot_token_ref` | string | Nome da env var com o token do bot (ex.: `TELEGRAM_BOT_TOKEN`). **Obrigatório** na prática. |
| `default_chat_id` | int/string | `chat_id` padrão quando omitido no payload (ex.: dono/notificação padrão). |
| `parse_mode_default` | enum | `MarkdownV2` \| `HTML` \| `Markdown` |
| `disable_notification_default` | bool | Envio silencioso por padrão. |
| `timeout_seconds` | int | Default 30. |

### Payload da task (`contract_schema`)
```json
{
  "action": "send_message",
  "chat_id": 123456789,
  "text": "Pipeline concluído com sucesso.",
  "parse_mode": "Markdown",
  "disable_notification": false,
  "message_thread_id": 10,
  "reply_to_message_id": 99
}
```
- `action` (obrigatório), `text` (obrigatório, 1..4096).
- `chat_id`: obrigatório no payload **ou** via `default_chat_id` da config; senão a execução falha.
- Demais campos opcionais; `parse_mode`/`disable_notification` caem nos defaults da config se ausentes.

### Resultado
```json
{ "ok": true, "action": "send_message", "message_id": 321, "chat_id": 123456789 }
```
Em erro: nack `handler_error` com mensagem da Bot API (sem expor token). O token nunca é logado.

### Exemplo de task (notificação final de grupo)
```json
{
  "name": "notify-group-done",
  "type": "oneshot",
  "target": { "capability": "office.telegram" },
  "payload": {
    "action": "send_message",
    "text": "Todas as tarefas do grupo finalizaram."
  }
}
```
> Requer que o worker tenha `bot_token_ref` configurado e (se não passado no payload) `default_chat_id`.

---

## `office.raggai` — memória híbrida (HTTP `:3000`)

**Objetivo:** consultar/operar o serviço raggai (busca híbrida, registros, grafo, snapshots) via API HTTP.

- **Handler:** `office.raggai`
- **Base URL default:** `http://127.0.0.1:3000` (`config.base_url`).

### Config do worker
| Campo | Tipo | Descrição |
|---|---|---|
| `base_url` | string | URL base do raggai. |
| `default_domain` | string | Domínio padrão quando omitido. |
| `timeout_seconds` | int | Default 30. |

### Ações e mapeamento HTTP
| `action` | Método/endpoint | Campos relevantes (payload) |
|---|---|---|
| `status` | `GET /api/status?domain=&all=` | `domain?`, `all?` |
| `domains` | `GET /api/domains` | — |
| `search` | `POST /api/search` | `query?` ou `keywords[]` (um obrigatório), `limit?`, `domains?[]` |
| `records` | `GET /api/records` | `domain?`, `limit?`, `offset?`, `type?`, `q?` |
| `memorize` | `POST /api/memorize` | `rawText` ou `text` (obrig.), `domain?`, `type?`, `path?`, `id?`, `meta?`, `entity?`, `relation?`, `target?` |
| `graph` | `GET /api/graph?domain=` | `domain?` |
| `graph.audit` | `GET /api/graph/audit?domain=` | `domain?` |
| `snapshot.list` | `GET /api/snapshots` | — |
| `snapshot.create` | `POST /api/snapshot` | `description?` |
| `rollback` | `POST /api/rollback` | `version_id` (**obrigatório**) |

- `domain` do payload ausente → `default_domain` da config (quando aplicável).
- `memorize` persiste texto no vetor (e opcionalmente fato estruturado no grafo quando `entity/relation/target` informados) no `domain` indicado/ativo — útil como **registro de coordenação** (ex.: domínio dedicado com documento por grupo contendo IDs de execuções, status e `result_ref`).
- **Resultado:** JSON retornado pelo raggai (passthrough) envelopado como `{ "action": "<action>", "data": <resposta> }`.
- **Fora desta fase:** `/api/graph/export` (escreve em path no host do raggai; requer política de path/allowlist).

### Exemplo
```json
{ "action": "search", "query": "graph extraction pipeline", "limit": 5, "domains": ["raggai","global"] }
```
```json
{ "action": "memorize", "domain": "quewe-orchestration", "type": "note", "path": "groups/<group_id>", "rawText": "group_id=... members=[exec1,exec2] status=pending" }
```

---

## `office.gateway` — office-agent gateway (HTTP/WS)

**Objetivo:** operações de saúde, sessões, comandos e mensagens no gateway (WS `:4097`, HTTP `:4098`).

- **Handler:** `office.gateway` (formalizado; compatível com nomes de ação antigos).

### Config do worker
| Campo | Tipo | Descrição |
|---|---|---|
| `gateway_ws_url` | string | Default `ws://127.0.0.1:4097`. |
| `gateway_http_url` | string | Default `http://127.0.0.1:4098` (`/health`). |
| `auth_token_ref` | string | Nome da env var com o token do gateway (usado na auth WS). |
| `default_agent` | string | Agente default para `message.send`/invocações. |
| `timeout_seconds` | int | Default 30. |

### Ações
| `action` (canônico) | Aliases aceitos | Transporte | Payload principal |
|---|---|---|---|
| `health` | — | HTTP `GET /health` | — |
| `ping` | — | WS `ping` | — |
| `session.list` | `session_list` | WS | `client_id?` |
| `session.create` | `session_create` | WS | `title` (obrig.), `agent?`, `model? {providerID,modelID}` |
| `session.destroy` | `session_destroy` | WS | `session_id` (obrig.) |
| `commands.list` | `commands_list` | WS | — |
| `command.invoke` | `command_invoke` | WS | `name` (obrig.), `args?`, `session_id?`, `agent?`, `model?` |
| `message.send` | `send_message` | WS | `session_id` (obrig.), `agent` (obrig./default), `text` ou `parts[]` (obrig.) |

- Se `text` for informado sem `parts`, normaliza para `parts:[{type:"text","text":...}]`.
- **Auth:** ações WS exigem token resolvido via `auth_token_ref` (config). `health` não exige.
- **Fora desta fase (interativo/stream):** `permission.respond`, consumo de `event/permission.asked`.
- **Resultado:** resposta correlacionada do gateway normalizada (ex.: `{response:{type,...}}` ou dado equivalente).

### Exemplo
```json
{ "action": "session.create", "title": "tarefa-agendada", "agent": "office/office-assistant" }
```
```json
{ "action": "message.send", "session_id": "<id>", "agent": "office/office-assistant", "text": "Resuma o status." }
```

---

## Operação e segurança

- **Princípio do menor privilégio:** worker roda com usuário/permissões mínimos; timeouts obrigatórios.
- **Sem segredos em payload/prompts/logs:** usar `*_token_ref` e config do worker; logs não devem imprimir tokens/valores resolvidos.
- **Allowlist implícita:** handlers chamam apenas endpoints/hosts configurados por capability (base URLs) e operações nomeadas — nunca shell arbitrário.
- **Idempotência:** entrega at-least-once; `send_message` (Telegram) e `message.send` (gateway) podem ter efeito duplicado em retry — projetar fluxos/consumidores cientes disso (chaves de idempotência quando aplicável).
- **Resultados:** manter respostas enxutas; artefatos grandes por referência.

## `office.opencode` — integração direta com o opencode server (HTTP)

**Objetivo:** operar diretamente o opencode server (`opencode serve`, HTTP API, default `:4096`) sem passar pelo office-gateway — útil para info/saúde, inspeção e operações de sessão/mensagem via request/response.

- **Handler:** `office.opencode`
- **Base URL default:** `http://127.0.0.1:4096` (`config.base_url`).
- **Auth:** Basic Auth (`username` + `password`). Senha por referência (`password_ref` → env var no host do worker); usuário via `username`/`username_ref` (default `opencode`). Segredos nunca em payload/log.
- **API:** endpoints sob `/api/*` (ex.: `/api/info`, `/api/session`, `/api/session/{id}/message`, `/api/session/{id}/prompt`).

### Config do worker (`config_schema`)
| Campo | Tipo | Descrição |
|---|---|---|
| `base_url` | string | URL base do opencode server. |
| `username` | string | Usuário basic auth (default `opencode`). |
| `username_ref` | string | Env var com o usuário (alternativa). |
| `password_ref` | string | **Nome da env var** com a senha basic auth (segredo por referência). |
| `timeout_seconds` | int | Default 30. |

### Ações e mapeamento HTTP
| `action` | Método/endpoint | Campos relevantes (payload) |
|---|---|---|
| `health` \| `info` | `GET /api/info` | — |
| `session.list` | `GET /api/session` | `limit?` |
| `session.get` | `GET /api/session/{id}` | `session_id` (obrig.) |
| `session.create` | `POST /api/session` | `title?` |
| `session.delete` | `DELETE /api/session/{id}` | `session_id` (obrig.) |
| `session.messages` | `GET /api/session/{id}/message` | `session_id` (obrig.), `limit?` |
| `session.prompt` | `POST /api/session/{id}/prompt` | `session_id` (obrig.), `text` ou `parts[]` (obrig.), `agent?`, `model?`, `no_reply?` |
| `session.abort` | `POST /api/session/{id}/abort` | `session_id` (obrig.) |

- Se apenas `text` for informado em `session.prompt`, normaliza para `parts:[{type:"text","text":...}]`.
- **Resultado:** `{ "action": "<action>", "status_code": <http>, "url": "<endpoint>", "data": <resposta JSON|texto> }`. Em erro HTTP (>=400) retorna com `error` e falha a execução.
- **Modelo síncrono:** o handler faz request/response; `session.prompt` pode aguardar o processamento conforme o comportamento do endpoint/timeout do worker. Não há consumo de stream SSE nesta fase.

### Exemplo
```json
{ "action": "info" }
```
```json
{ "action": "session.create", "title": "tarefa-quewe" }
```
```json
{ "action": "session.prompt", "session_id": "<id>", "text": "Resuma o status." }
```
> Requer que o worker tenha `password_ref` (ex.: `OPENCODE_SERVER_PASSWORD`) configurado quando o servidor exigir basic auth.

---

## Evolução / pendências conhecidas

- `office.telegram`: outras ações (ex.: `sendDocument`) e destino por `username`/resolução de chat conforme necessidade.
- `office.raggai`: `graph.export` com política de path/allowlist.
- `office.gateway`: automação de permissões e streaming/long-running com renovação de lease explícita.
- `office.opencode`: variantes de prompt assíncrono (`prompt_async`), streaming de eventos/SSE, permissões e demais rotas `/api/*` conforme necessidade; alinhar paths caso a versão do opencode server difira.
- Validação de payload contra `contract_schema` no worker (hoje validação estrutural básica no handler; schema é a fonte de verdade do catálogo).
