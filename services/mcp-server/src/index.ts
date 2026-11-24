#!/usr/bin/env node
import { Server } from "@modelcontextprotocol/sdk/server/index.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
import {
  CallToolRequestSchema,
  ListToolsRequestSchema,
} from "@modelcontextprotocol/sdk/types.js";

import { loadConfig } from "./client.js";
import * as tools from "./tools.js";

const TOOL_DEFS = [
  {
    name: "factory_create_task",
    description: "Create a factory task (opens a tracked engineering run; never merges).",
    inputSchema: {
      type: "object",
      properties: {
        title: { type: "string" },
        body: { type: "string" },
        repo: { type: "string", description: "owner/name" },
        type: { type: "string" },
      },
      required: ["title"],
    },
  },
  {
    name: "factory_task_status",
    description: "Get status of a factory task by id.",
    inputSchema: {
      type: "object",
      properties: { task_id: { type: "string" } },
      required: ["task_id"],
    },
  },
  {
    name: "factory_list_tasks",
    description: "List recent factory tasks.",
    inputSchema: { type: "object", properties: {} },
  },
  {
    name: "factory_inbox",
    description: "List open gates and NeedsHuman items waiting on you.",
    inputSchema: { type: "object", properties: {} },
  },
  {
    name: "factory_answer_gate",
    description: "Answer an open gate (plan/ask_human/budget/outcome_review).",
    inputSchema: {
      type: "object",
      properties: {
        gate_id: { type: "string" },
        decision: { type: "string" },
        comment: { type: "string" },
      },
      required: ["gate_id", "decision"],
    },
  },
  {
    name: "factory_cancel",
    description: "Cancel a factory task.",
    inputSchema: {
      type: "object",
      properties: { task_id: { type: "string" } },
      required: ["task_id"],
    },
  },
  {
    name: "factory_tail_run",
    description: "Tail recent task events / run summary.",
    inputSchema: {
      type: "object",
      properties: { task_id: { type: "string" } },
      required: ["task_id"],
    },
  },
] as const;

async function main() {
  const cfg = loadConfig();
  const server = new Server(
    { name: "factory", version: "0.1.0" },
    { capabilities: { tools: {} } },
  );

  server.setRequestHandler(ListToolsRequestSchema, async () => ({
    tools: TOOL_DEFS.map((t) => ({
      name: t.name,
      description: t.description,
      inputSchema: t.inputSchema,
    })),
  }));

  server.setRequestHandler(CallToolRequestSchema, async (req) => {
    const name = req.params.name;
    const args = (req.params.arguments || {}) as Record<string, string>;
    try {
      switch (name) {
        case "factory_create_task":
          return await tools.factoryCreateTask(cfg, args as never);
        case "factory_task_status":
          return await tools.factoryTaskStatus(cfg, args as never);
        case "factory_list_tasks":
          return await tools.factoryListTasks(cfg);
        case "factory_inbox":
          return await tools.factoryInbox(cfg);
        case "factory_answer_gate":
          return await tools.factoryAnswerGate(cfg, args as never);
        case "factory_cancel":
          return await tools.factoryCancel(cfg, args as never);
        case "factory_tail_run":
          return await tools.factoryTailRun(cfg, args as never);
        default:
          throw new Error(`unknown tool: ${name}`);
      }
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      return { content: [{ type: "text", text: `Error: ${message}` }], isError: true };
    }
  });

  const transport = new StdioServerTransport();
  await server.connect(transport);
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
