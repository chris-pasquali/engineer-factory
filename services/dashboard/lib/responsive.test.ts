import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

const root = new URL("..", import.meta.url);

function read(path: string): string {
  return readFileSync(new URL(path, root), "utf8");
}

test("phone navigation is a menu and tables stack below desktop", () => {
  const shell = read("components/AppShell.tsx");
  const css = read("app/globals.css");
  assert.match(shell, /Menu/);
  assert.match(shell, /lg:hidden/);
  assert.match(shell, /lg:flex/);
  assert.match(css, /max-width:\s*1023px/);
  assert.match(css, /data-label/);
  assert.match(read("components/ui/button.tsx"), /min-h-11/);
});

test("every table cell carries a label for the stacked layout", () => {
  const pages = ["app/tasks/page.tsx", "app/usage/page.tsx", "app/providers/page.tsx", "app/routing/page.tsx"];
  for (const page of pages) {
    const source = read(page);
    const cells = source.match(/<TableCell\b[^>]*>/g) ?? [];
    assert.ok(cells.length > 0, page);
    for (const cell of cells) {
      assert.match(cell, /data-label=/, page);
    }
  }
});
