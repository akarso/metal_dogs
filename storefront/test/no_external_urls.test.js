import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync, readdirSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { join } from "node:path";

// ADR-0002: the page never loads anything from another origin.
const root = fileURLToPath(new URL("..", import.meta.url));

test("index.html, css and js hold no absolute http(s) URL", () => {
  const files = ["index.html"];
  for (const dir of ["js", "css"]) {
    let names = [];
    try {
      names = readdirSync(join(root, dir));
    } catch {
      continue;
    }
    for (const n of names) files.push(join(dir, n));
  }
  assert.ok(files.some((f) => f.startsWith("js")), "js/ must exist");
  for (const f of files) {
    const text = readFileSync(join(root, f), "utf8");
    assert.doesNotMatch(text, /https?:\/\//i, `${f} has an absolute URL`);
  }
});
