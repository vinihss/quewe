# quewe-mcp

MCP (Model Context Protocol) stdio server for [quewe](../) so other agents can schedule/inspect tasks, executions, groups and capabilities via quewe's HTTP API.

## Tools

- `quewe_health` — service health
- `quewe_list_tasks` / `quewe_get_task` / `quewe_create_task` — tasks (create/schedule; supports full `payload/target/execution_policy/schedule` or convenience `capability`+`run_at`)
- `quewe_list_executions` / `quewe_get_execution` — executions (status, `result_ref`)
- `quewe_list_workers` — workers/capabilities status
- `quewe_list_capabilities` / `quewe_get_capability` — capability catalog/contracts
- `quewe_create_group` / `quewe_get_group` / `quewe_evaluate_group` — task groups/join (`all_completed`, `all_settled`, `minimum_success`, `first_success`)

## Configuration (env)

- `QUEWE_URL` — quewe base URL (default `http://localhost:8087`)
- `QUEWE_PRINCIPAL` — principal id sent as `X-Debug-Principal-Id` (default `owner-1`)
- `QUEWE_API_TOKEN` or `QUEWE_TOKEN` — optional Bearer token

## Run

```bash
cd services/quewe/mcp
bun install
bun run src/index.ts
```

## OpenCode MCP config example

Add to your OpenCode config (`mcp.servers`):

```json
{
  "mcp": {
    "servers": {
      "quewe": {
        "type": "local",
        "command": ["bun", "run", "/home/vinicius/opencode-skills-testing/services/quewe/mcp/src/index.ts"],
        "environment": {
          "QUEWE_URL": "http://localhost:8087",
          "QUEWE_PRINCIPAL": "owner-1"
        }
      }
    }
  }
}
```

Adjust the path and env to your environment. The server speaks MCP over stdio.
