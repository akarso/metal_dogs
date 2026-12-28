import { test } from "node:test";
import assert from "node:assert/strict";
import { fitWithin, photoPlan, MAX_EDGE, MIN_EDGE, MAX_BYTES, SEND_MAX_BYTES } from "../js/photo.js";

test("limits match the server", () => {
  assert.equal(MAX_EDGE, 2048);
  assert.equal(MIN_EDGE, 256);
  assert.equal(MAX_BYTES, 20 * 1024 * 1024);
});

test("fitWithin keeps the aspect ratio and never upscales", () => {
  assert.deepEqual(fitWithin(4032, 3024), { width: 2048, height: 1536 });
  assert.deepEqual(fitWithin(3024, 4032), { width: 1536, height: 2048 });
  assert.deepEqual(fitWithin(3000, 2000), { width: 2048, height: 1365 });
  assert.deepEqual(fitWithin(1000, 800), { width: 1000, height: 800 });
  assert.deepEqual(fitWithin(100000, 10), { width: 2048, height: 1 });
});

const mib = 1024 * 1024;

test("photoPlan: send, shrink or refuse", () => {
  const rows = [
    [{ width: 255, height: 4000, bytes: 1, type: "image/jpeg" }, "too_small"],
    [{ width: 256, height: 256, bytes: 1, type: "image/png" }, "send"],
    [{ width: 2048, height: 2048, bytes: 5 * mib, type: "image/png" }, "send"],
    [{ width: 2048, height: 2048, bytes: 5 * mib + 1, type: "image/png" }, "shrink"], // slow uplinks time out
    [{ width: 8000, height: 500, bytes: 1 * mib, type: "image/jpeg" }, "too_small"], // short edge 128 after the shrink
    [{ width: 2049, height: 1000, bytes: 1 * mib, type: "image/jpeg" }, "shrink"],
    [{ width: 1000, height: 1000, bytes: 1 * mib, type: "image/heic" }, "shrink"],
    [{ width: 1000, height: 1000, bytes: 1 * mib, type: "" }, "shrink"],
    [{ width: 2000, height: 2000, bytes: 21 * mib, type: "image/jpeg" }, "shrink"],
    [{ width: 4032, height: 3024, bytes: 3 * mib, type: "image/jpeg" }, "shrink"],
  ];
  for (const [input, want] of rows) assert.equal(photoPlan(input), want, JSON.stringify(input));
});

test("a file over SEND_MAX_BYTES is shrunk, so a weak uplink stays within the upload timeout", () => {
  assert.equal(SEND_MAX_BYTES, 5 * 1024 * 1024);
});
