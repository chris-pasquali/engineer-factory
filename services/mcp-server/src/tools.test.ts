import assert from "node:assert/strict";
import { createServer } from "node:http";
import { after, before, describe, it } from "node:test";

import type { FactoryConfig } from "./client.js";
import * as tools from "./tools.js";

describe("mcp tools against mock API", () => {
  let baseUrl = "";
  let server: ReturnType<typeof createServer>;
  const cfg = (): FactoryConfig => ({ baseUrl, token: "t" });

  before(async () => {
    const tasks: Record<string, unknown> = {};
    server = createServer(async (req, res) => {
      const url = new URL(req.url || "/", "http://127.0.0.1");
      const auth = req.headers.authorization || "";
      if (auth !== "Bearer t") {
        res.writeHead(401);
        res.end(`{"error":"unauthorized"}`);
        return;
      }
      if (req.method === "POST" && url.pathname === "/v1/tasks") {
        const chunks: Buffer[] = [];
        for await (const c of req) chunks.push(c as Buffer);
        const body = JSON.parse(Buffer.concat(chunks).toString() || "{}");
        const id = "task-1";
        tasks[id] = { id, title: body.title, status: "received", source: body.source };
        res.writeHead(201, { "Content-Type": "application/json" });
        res.end(JSON.stringify(tasks[id]));
        return;
      }
      if (req.method === "GET" && url.pathname === "/v1/tasks/task-1") {
        res.writeHead(200, { "Content-Type": "application/json" });
        res.end(JSON.stringify(tasks["task-1"] || {}));
        return;
      }
      if (req.method === "GET" && url.pathname === "/v1/tasks") {
        res.writeHead(200, { "Content-Type": "application/json" });
        res.end(JSON.stringify({ tasks: Object.values(tasks) }));
        return;
      }
      if (req.method === "GET" && url.pathname === "/v1/inbox") {
        res.writeHead(200, { "Content-Type": "application/json" });
        res.end(JSON.stringify({ items: [] }));
        return;
      }
      if (req.method === "POST" && url.pathname === "/v1/tasks/task-1/cancel") {
        res.writeHead(200, { "Content-Type": "application/json" });
        res.end(JSON.stringify({ id: "task-1", status: "cancelled" }));
        return;
      }
      if (req.method === "GET" && url.pathname === "/v1/tasks/task-1/events") {
        res.writeHead(200, { "Content-Type": "application/json" });
        res.end(JSON.stringify({ events: [] }));
        return;
      }
      if (req.method === "POST" && url.pathname.startsWith("/v1/gates/") && url.pathname.endsWith("/answer")) {
        res.writeHead(200, { "Content-Type": "application/json" });
        res.end(JSON.stringify({ id: "gate-1", status: "answered" }));
        return;
      }
      res.writeHead(404);
      res.end("missing");
    });
    await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
    const addr = server.address();
    if (!addr || typeof addr === "string") throw new Error("no addr");
    baseUrl = `http://127.0.0.1:${addr.port}`;
  });

  after(async () => {
    await new Promise<void>((resolve, reject) => server.close((e) => (e ? reject(e) : resolve())));
  });

  it("creates and statuses a task", async () => {
    const created = await tools.factoryCreateTask(cfg(), { title: "hello", body: "x" });
    assert.match(created.content[0].text, /task-1/);
    const status = await tools.factoryTaskStatus(cfg(), { task_id: "task-1" });
    assert.match(status.content[0].text, /received/);
  });

  it("lists inbox cancel and tail", async () => {
    const inbox = await tools.factoryInbox(cfg());
    assert.match(inbox.content[0].text, /items/);
    const cancel = await tools.factoryCancel(cfg(), { task_id: "task-1" });
    assert.match(cancel.content[0].text, /cancelled/);
    const tail = await tools.factoryTailRun(cfg(), { task_id: "task-1" });
    assert.match(tail.content[0].text, /events/);
    const ans = await tools.factoryAnswerGate(cfg(), { gate_id: "gate-1", decision: "ok" });
    assert.match(ans.content[0].text, /answered/);
  });
});
