import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync, readdirSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { join, relative } from "node:path";

// ADR-0002: the page never loads anything from another origin.
const root = fileURLToPath(new URL("..", import.meta.url));
// http://, https:// and protocol-relative //host.tld. A tripwire: it misses dotless hosts
// (//localhost) and the CSP is the real control.
const external = /(?:https?:)?\/\/[a-z0-9-]+(?:\.[a-z0-9-]+)+/i;

function walk(dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) =>
    e.isDirectory() ? walk(join(dir, e.name)) : [join(dir, e.name)],
  );
}

test("index.html, css and js hold no external URL", () => {
  const files = [join(root, "index.html"), ...walk(join(root, "js")), ...walk(join(root, "css"))];
  assert.ok(files.some((f) => f.endsWith(".css")), "css/ must hold the stylesheet");
  for (const f of files) {
    const text = readFileSync(f, "utf8");
    assert.doesNotMatch(text, /https?:\/\//i, `${relative(root, f)} has an absolute URL`);
    assert.doesNotMatch(text, external, `${relative(root, f)} has an external URL`);
  }
});

test("the pattern catches protocol-relative URLs", () => {
  assert.match("fetch('//cdn.example.com/x.js')", external);
  assert.match("@import url(//fonts.example.org/a.css);", external);
  assert.doesNotMatch("// Pure catalog helpers. No DOM.", external);
});
