import assert from "node:assert/strict";
import test from "node:test";
import { formatCost, formatDuration, pipelineViews } from "./pipeline.ts";

const ids = ["intake", "plan", "plan_approval", "implement", "verify", "review", "fix", "pr_opened", "waiting"];

test("sample pipelines cover every stage and highlight a person waiting", () => {
  assert.equal(pipelineViews.length, 3);
  const waiting = pipelineViews.filter((view) => view.waiting);
  assert.equal(waiting.length, 3);
  for (const view of pipelineViews) {
    assert.deepEqual(view.stages.map((stage) => stage.id), ids);
    const current = view.stages.find((stage) => stage.id === view.current);
    assert.ok(current);
    assert.equal(current.label, view.current_label);
  }
  const plan = pipelineViews[2].stages.find((stage) => stage.id === "plan");
  assert.equal(plan?.model, "claude-opus-4-5");
  assert.equal(plan?.tier, "T3");
  assert.ok((plan?.cost_usd ?? 0) > 0);
  assert.match(plan?.output ?? "", /middleware/);
  const scan = pipelineViews[0].stages.find((stage) => stage.id === "verify");
  assert.match(scan?.output ?? "", /gitleaks/);
});

test("duration and cost stay readable when a step has no numbers", () => {
  assert.equal(formatDuration(undefined), "—");
  assert.equal(formatDuration(86), "1m 26s");
  assert.equal(formatCost(0), "—");
  assert.equal(formatCost(0.18), "$0.18");
});
