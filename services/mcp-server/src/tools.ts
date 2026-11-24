import { apiJSON, type FactoryConfig } from "./client.js";

export type ToolResult = { content: { type: "text"; text: string }[] };

function text(obj: unknown): ToolResult {
  return {
    content: [{ type: "text", text: typeof obj === "string" ? obj : JSON.stringify(obj, null, 2) }],
  };
}

export async function factoryCreateTask(
  cfg: FactoryConfig,
  args: { title: string; body?: string; repo?: string; type?: string },
): Promise<ToolResult> {
  if (!args.title?.trim()) throw new Error("title is required");
  const task = await apiJSON(cfg, "POST", "/v1/tasks", {
    title: args.title,
    body: args.body || "",
    repo_full_name: args.repo || "",
    type: args.type || "chore",
    source: "mcp",
  });
  return text(task);
}

export async function factoryTaskStatus(cfg: FactoryConfig, args: { task_id: string }): Promise<ToolResult> {
  if (!args.task_id) throw new Error("task_id is required");
  const task = await apiJSON(cfg, "GET", `/v1/tasks/${args.task_id}`);
  return text(task);
}

export async function factoryListTasks(cfg: FactoryConfig): Promise<ToolResult> {
  const out = await apiJSON(cfg, "GET", "/v1/tasks");
  return text(out);
}

export async function factoryInbox(cfg: FactoryConfig): Promise<ToolResult> {
  const out = await apiJSON(cfg, "GET", "/v1/inbox");
  return text(out);
}

export async function factoryAnswerGate(
  cfg: FactoryConfig,
  args: { gate_id: string; decision: string; comment?: string },
): Promise<ToolResult> {
  if (!args.gate_id || !args.decision) throw new Error("gate_id and decision are required");
  const out = await apiJSON(cfg, "POST", `/v1/gates/${args.gate_id}/answer`, {
    decision: args.decision,
    comment: args.comment || "",
    actor: "mcp",
  });
  return text(out);
}

export async function factoryCancel(cfg: FactoryConfig, args: { task_id: string }): Promise<ToolResult> {
  if (!args.task_id) throw new Error("task_id is required");
  const out = await apiJSON(cfg, "POST", `/v1/tasks/${args.task_id}/cancel`, {});
  return text(out);
}

export async function factoryTailRun(cfg: FactoryConfig, args: { task_id: string }): Promise<ToolResult> {
  if (!args.task_id) throw new Error("task_id is required");
  const out = await apiJSON(cfg, "GET", `/v1/tasks/${args.task_id}/events`);
  return text(out);
}
