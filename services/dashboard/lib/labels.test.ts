import assert from "node:assert/strict";
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import test from "node:test";
import { keptGates, labelGate, labelStatus, navItems } from "./labels.ts";

function sources(dir: string): string[] {
  const out: string[] = [];
  for (const name of readdirSync(dir)) {
    if (name === "node_modules" || name === ".next") continue;
    const path = join(dir, name);
    if (statSync(path).isDirectory()) out.push(...sources(path));
    else if (name.endsWith(".tsx") || name.endsWith(".ts")) out.push(readFileSync(path, "utf8"));
  }
  return out;
}

test("navigation stays on the operator pages", () => {
  const hrefs = navItems.map((item) => item.href);
  assert.deepEqual(hrefs, ["/", "/tasks", "/pipeline", "/inbox", "/usage", "/providers", "/routing", "/workflows", "/login"]);
  assert.ok(navItems.some((item) => item.label === "Approvals"));
  assert.ok(navItems.some((item) => item.label === "Needs you"));
});

test("status and gate labels stay plain and keep every gate", () => {
  assert.equal(labelStatus("needs_human"), "Needs you");
  assert.equal(labelStatus("awaiting_review"), "Waiting for your review");
  for (const gate of keptGates) {
    assert.notEqual(labelGate(gate), "");
    assert.doesNotMatch(labelGate(gate), /merge/i);
  }
});

test("screens do not offer a merge control", () => {
  const ui = sources(new URL("../app", import.meta.url).pathname).concat(
    sources(new URL("../components", import.meta.url).pathname),
  );
  const joined = ui.join("\n");
  assert.match(joined, /Approve/);
  assert.match(joined, /Reject/);
  assert.match(joined, /pr_review/);
  assert.doesNotMatch(joined, />\s*Merge\s*</);
  assert.doesNotMatch(joined, /["']Merge["']/);
});
