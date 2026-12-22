import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync, readdirSync } from "node:fs";
import { join, relative } from "node:path";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("..", import.meta.url));

function walk(dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) =>
    e.isDirectory() ? walk(join(dir, e.name)) : [join(dir, e.name)],
  );
}

// API strings (a title such as "Pies <b>&</b>") must reach the page as text, never as HTML.
const sinks = [
  "innerHTML",
  "outerHTML",
  "insertAdjacentHTML",
  "document.write",
  "createContextualFragment",
  "setHTMLUnsafe",
  "parseFromString",
  "DOMParser",
  "srcdoc",
  "javascript:",
  "eval(",
  "new Function",
];

test("no module under js/ builds HTML or code from strings", () => {
  const files = walk(join(root, "js"));
  assert.ok(files.length >= 5, "js/ modules missing");
  for (const f of files) {
    const src = readFileSync(f, "utf8");
    for (const sink of sinks) {
      assert.ok(!src.includes(sink), `${relative(root, f)} uses ${sink}`);
    }
  }
});

test("index.html has no inline script or style (CSP default-src 'self')", () => {
  const html = readFileSync(join(root, "index.html"), "utf8");
  assert.doesNotMatch(html, /<script(?![^>]*\bsrc=)[^>]*>/i, "inline <script>");
  assert.doesNotMatch(html, /<style[\s>]/i, "inline <style>");
  assert.doesNotMatch(html, /\sstyle=/i, "style attribute");
  assert.doesNotMatch(html, /\son[a-z]+=/i, "inline event handler");
  assert.doesNotMatch(html, /javascript:/i, "javascript: URL");
});
