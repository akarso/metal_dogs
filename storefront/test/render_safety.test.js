import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

// API strings (a title such as "Pies <b>&</b>") must reach the page as text, never as HTML.
test("main.js never builds HTML from strings", () => {
  const src = readFileSync(new URL("../js/main.js", import.meta.url), "utf8");
  for (const sink of ["innerHTML", "outerHTML", "insertAdjacentHTML", "document.write", "createContextualFragment"]) {
    assert.ok(!src.includes(sink), `main.js uses ${sink}`);
  }
});

test("index.html has no inline script or style (CSP default-src 'self')", () => {
  const html = readFileSync(new URL("../index.html", import.meta.url), "utf8");
  assert.doesNotMatch(html, /<script(?![^>]*\bsrc=)[^>]*>/i, "inline <script>");
  assert.doesNotMatch(html, /<style[\s>]/i, "inline <style>");
  assert.doesNotMatch(html, /\sstyle=/i, "style attribute");
  assert.doesNotMatch(html, /\son[a-z]+=/i, "inline event handler");
});
