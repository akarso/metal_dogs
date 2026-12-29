import { test } from "node:test";
import assert from "node:assert/strict";
import { newOwnerToken } from "../js/token.js";

test("an owner token is 32 random bytes as base64url without padding", () => {
  const fake = { getRandomValues: (a) => a.fill(0xfb) };
  // 0xfb repeated: "+/" in standard base64 must become "-_".
  assert.equal(newOwnerToken(fake), Buffer.alloc(32, 0xfb).toString("base64url"));
  const a = newOwnerToken();
  const b = newOwnerToken();
  assert.match(a, /^[A-Za-z0-9_-]{43}$/);
  assert.notEqual(a, b);
});
