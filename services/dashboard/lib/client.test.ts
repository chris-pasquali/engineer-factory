import assert from "node:assert/strict";
import test from "node:test";
import { assertNoMerge, authHeader, gateAnswerPath, killPath, postAuthed, proxyPath } from "./client.ts";

test("dashboard client refuses merge paths", () => {
  assert.throws(() => assertNoMerge("/v1/merge"), /cannot merge/);
  assert.throws(() => assertNoMerge("/v1/tasks/x/merge"), /cannot merge/);
  assert.equal(gateAnswerPath("g1"), "/v1/gates/g1/answer");
  assert.equal(killPath(), "/v1/controls/kill");
});

test("auth uses the factory bearer token", () => {
  assert.throws(() => authHeader("  "), /token required/);
  const h = authHeader("dev-token");
  assert.equal(h.Authorization, "Bearer dev-token");
});

test("posts go through the factory proxy and never a merge path", async () => {
  assert.equal(proxyPath("/v1/controls/kill"), "/api/factory/v1/controls/kill");
  assert.throws(() => proxyPath("/v1/tasks/x/merge"), /cannot merge/);
  const seen: string[] = [];
  const note = await postAuthed("/v1/controls/kill", "dev-token", { scope: "global", reason: "stop" }, async (url, init) => {
    seen.push(String(url));
    assert.equal(init?.method, "POST");
    const headers = init?.headers as Record<string, string>;
    assert.equal(headers.Authorization, "Bearer dev-token");
    return new Response("{}", { status: 200 });
  });
  assert.equal(seen[0], "/api/factory/v1/controls/kill");
  assert.match(note, /Posted/);
  const unsigned = await postAuthed("/v1/gates/g1/answer", "  ", { decision: "approved" });
  assert.match(unsigned, /Sign in/);
});
