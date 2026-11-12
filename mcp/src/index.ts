#!/usr/bin/env bun
import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
import { z } from "zod";

const BASE_URL = (process.env.QUEWE_URL || "http://localhost:8087").replace(/\/+$/, "");
const PRINCIPAL = process.env.QUEWE_PRINCIPAL || "owner-1";
const TOKEN = process.env.QUEWE_API_TOKEN || process.env.QUEWE_TOKEN || "";

async function api(method: string, path: string, body?: unknown) {
  const headers: Record<string, string> = { "Content-Type": "application/json" };
  if (PRINCIPAL) headers["X-Debug-Principal-Id"] = PRINCIPAL;
  if (TOKEN) headers["Authorization"] = `Bearer ${TOKEN}`;
  const res = await fetch(`${BASE_URL}${path}`, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const text = await res.text();
  let data: any = text;
  try { data = text ? JSON.parse(text) : null; } catch {}
  if (!res.ok) {
    const msg = data?.error?.message || data?.error?.code || text || `${res.status}`;
    throw new Error(`quewe ${method} ${path} failed (${res.status}): ${msg}`);
  }
  return data;
}

function ok(data: any) {
  return { content: [{ type: "text" as const, text: typeof data === "string" ? data : JSON.stringify(data, null, 2) }] };
}

const server = new McpServer({ name: "quewe-mcp", version: "0.1.0" });

server.tool(
  "quewe_health",
  "Check quewe service health.",
  {},
  async () => ok(await api("GET", "/healthz"))
);

server.tool(
  "quewe_list_tasks",
  "List tasks. Optional limit and cursor for pagination.",
  { limit: z.number().int().positive().optional(), cursor: z.string().optional() },
  async ({ limit, cursor }) => {
    const q = new URLSearchParams();
    if (limit) q.set("limit", String(limit));
    if (cursor) q.set("cursor", cursor);
    const qs = q.toString();
    return ok(await api("GET", `/api/v1/tasks${qs ? `?${qs}` : ""}`));
  }
);

server.tool(
  "quewe_get_task",
  "Get a task by id.",
  { id: z.string() },
  async ({ id }) => ok(await api("GET", `/api/v1/tasks/${encodeURIComponent(id)}`))
);

server.tool(
  "quewe_create_task",
  "Create/schedule a task. For oneshot provide run_at (RFC3339). payload/target/execution_policy/schedule can be passed for full control; convenience fields build a simple oneshot.",
  {
    name: z.string(),
    type: z.string().optional().default("oneshot"),
    capability: z.string().optional(),
    target: z.record(z.any()).optional(),
    payload: z.record(z.any()).optional(),
    execution_policy: z.record(z.any()).optional(),
    schedule: z.record(z.any()).optional(),
    run_at: z.string().optional(),
    enabled: z.boolean().optional(),
    description: z.string().optional(),
  },
  async ({ name, type, capability, target, payload, execution_policy, schedule, run_at, enabled, description }) => {
    const body: any = {
      name,
      type: type || "oneshot",
      target: target || (capability ? { capability } : undefined),
      payload: payload ?? {},
      execution_policy: execution_policy || { timeout_seconds: 300, max_retries: 0, priority: 5 },
      schedule: schedule || (run_at ? { type: "once", run_at, misfire_policy: "run_once" } : { type: "once" }),
      enabled: enabled ?? true,
    };
    if (description) body.description = description;
    if (!body.target || !body.target.capability) throw new Error("capability (or target.capability) is required");
    return ok(await api("POST", "/api/v1/tasks", body));
  }
);

server.tool(
  "quewe_list_executions",
  "List executions.",
  {},
  async () => ok(await api("GET", "/api/v1/executions"))
);

server.tool(
  "quewe_get_execution",
  "Get an execution by id (status, result_ref, error).",
  { id: z.string() },
  async ({ id }) => ok(await api("GET", `/api/v1/executions/${encodeURIComponent(id)}`))
);

server.tool(
  "quewe_list_workers",
  "List registered workers and their capabilities/status.",
  {},
  async () => ok(await api("GET", "/api/v1/workers"))
);

server.tool(
  "quewe_list_capabilities",
  "List capability catalog (contracts/schemas).",
  {},
  async () => ok(await api("GET", "/api/v1/capabilities"))
);

server.tool(
  "quewe_get_capability",
  "Get a capability by name.",
  { name: z.string() },
  async ({ name }) => ok(await api("GET", `/api/v1/capabilities/${encodeURIComponent(name)}`))
);

server.tool(
  "quewe_create_group",
  "Create a task group (join) over member executions. Policies: all_completed, all_settled, minimum_success, first_success.",
  {
    parent_execution_id: z.string(),
    policy: z.enum(["all_completed", "all_settled", "minimum_success", "first_success"]),
    member_execution_ids: z.array(z.string()).min(1),
    min_success: z.number().int().optional(),
    required: z.record(z.boolean()).optional(),
  },
  async ({ parent_execution_id, policy, member_execution_ids, min_success, required }) => {
    const body: any = { parent_execution_id, policy, member_execution_ids };
    if (min_success !== undefined) body.min_success = min_success;
    if (required) body.required = required;
    return ok(await api("POST", "/api/v1/groups", body));
  }
);

server.tool(
  "quewe_get_group",
  "Get a task group by id (status and members).",
  { id: z.string() },
  async ({ id }) => ok(await api("GET", `/api/v1/groups/${encodeURIComponent(id)}`))
);

server.tool(
  "quewe_evaluate_group",
  "Evaluate a task group and return its derived status.",
  { id: z.string() },
  async ({ id }) => ok(await api("POST", `/api/v1/groups/${encodeURIComponent(id)}/evaluate`, {}))
);

const transport = new StdioServerTransport();
await server.connect(transport);
