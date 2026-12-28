import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

// A live region hidden with display:none while empty is often not announced when text arrives
// (VoiceOver, NVDA): the status regions must stay rendered.
test("status live regions are not display:none when empty", () => {
  const css = readFileSync(new URL("../css/customizer.css", import.meta.url), "utf8");
  for (const sel of [".status:empty", ".form-status:empty"]) {
    const at = css.indexOf(`${sel} {`);
    if (at === -1) continue;
    const block = css.slice(at, css.indexOf("}", at));
    assert.ok(!/display:\s*none/.test(block), `${sel} hides the live region`);
  }
});
