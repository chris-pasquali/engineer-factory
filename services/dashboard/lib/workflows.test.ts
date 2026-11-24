import assert from "node:assert/strict";
import test from "node:test";
import { activate, propose, validateWorkflow, type WorkflowState } from "./workflows.ts";

test("pr_review cannot be removed and merge is rejected", () => {
  const missing = validateWorkflow("steps:\n  - id: implement\n    role: implementer\n");
  assert.ok(missing.some((e) => e.includes("pr_review")));
  const merged = validateWorkflow("steps:\n  - id: merge\n    gate: merge\n  - id: review\n    gate: pr_review\n");
  assert.ok(merged.some((e) => e.includes("merge")));
});

test("custom steps are container images only", () => {
  const bad = validateWorkflow("steps:\n  - id: scan\n    type: custom\n    script: console.log(1)\n  - id: review\n    gate: pr_review\n");
  assert.ok(bad.some((e) => e.includes("container") || e.includes("script")));
  const good = validateWorkflow("steps:\n  - id: scan\n    type: custom\n    image: factory-scanner:dev\n  - id: review\n    gate: pr_review\n");
  assert.deepEqual(good, []);
});

test("activation is a second acknowledgement of the proposed diff", () => {
  const yaml = "steps:\n  - id: review\n    gate: pr_review\n";
  let state: WorkflowState = { yaml: "", status: "editing", proposed: "" };
  state = propose(state, yaml);
  assert.equal(state.status, "proposed");
  const denied = activate(state, false);
  assert.ok(denied.error);
  assert.equal(denied.state.status, "proposed");
  const ok = activate(state, true);
  assert.equal(ok.error, undefined);
  assert.equal(ok.state.status, "active");
});
