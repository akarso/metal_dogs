import { test } from "node:test";
import assert from "node:assert/strict";
import { DESIGN_KEY, STATE_KEY, loadDesign, saveDesign, clearDesign } from "../js/state.js";

const memoryStorage = () => {
  const m = new Map();
  return {
    getItem: (k) => (m.has(k) ? m.get(k) : null),
    setItem: (k, v) => m.set(k, String(v)),
    removeItem: (k) => m.delete(k),
    map: m,
  };
};
const d = { designId: "d1", ownerToken: "tok", templateId: "t1" };
const loaded = { ...d, jobId: "", generateKey: "" };

test("the saved design round-trips under its own key", () => {
  const s = memoryStorage();
  assert.equal(DESIGN_KEY, "metaldogs.design.v1");
  assert.notEqual(DESIGN_KEY, STATE_KEY);
  assert.equal(loadDesign(s), null);
  saveDesign(s, { ...d, extra: "dropped" });
  assert.deepEqual(JSON.parse(s.map.get(DESIGN_KEY)), loaded);
  assert.deepEqual(loadDesign(s), loaded);
  clearDesign(s);
  assert.equal(loadDesign(s), null);
});

test("a malformed saved design is ignored", () => {
  for (const raw of ["{", "null", "[]", "7", JSON.stringify({ ...d, ownerToken: "" }), JSON.stringify({ ...d, designId: 1 }), JSON.stringify({ designId: "d1", ownerToken: "t" })]) {
    const s = memoryStorage();
    s.map.set(DESIGN_KEY, raw);
    assert.equal(loadDesign(s), null, raw);
  }
});

test("throwing or missing storage never breaks the page", () => {
  const broken = {
    getItem() {
      throw new Error("SecurityError");
    },
    setItem() {
      throw new Error("QuotaExceededError");
    },
    removeItem() {
      throw new Error("SecurityError");
    },
  };
  assert.equal(loadDesign(broken), null);
  assert.doesNotThrow(() => saveDesign(broken, d));
  assert.doesNotThrow(() => clearDesign(broken));
  assert.equal(loadDesign(null), null);
  assert.doesNotThrow(() => saveDesign(null, d));
  assert.doesNotThrow(() => clearDesign(null));
});

test("a failed save removes the stored design, so an older one cannot come back", () => {
  const m = new Map([[DESIGN_KEY, JSON.stringify({ designId: "old", ownerToken: "t", templateId: "t1" })]]);
  const full = {
    getItem: (k) => m.get(k) ?? null,
    setItem() {
      throw new Error("QuotaExceededError");
    },
    removeItem: (k) => m.delete(k),
  };
  saveDesign(full, d);
  assert.equal(loadDesign(full), null);
});

test("the saved design keeps its job id and generate key, and old entries still load", async () => {
  const { updateDesign } = await import("../js/state.js");
  const s = memoryStorage();
  s.map.set(DESIGN_KEY, JSON.stringify(d)); // an S2 entry: no job yet
  assert.deepEqual(loadDesign(s), loaded);
  updateDesign(s, { jobId: "j1", generateKey: "k1" });
  assert.deepEqual(loadDesign(s), { ...d, jobId: "j1", generateKey: "k1" });
  updateDesign(s, { jobId: "" });
  assert.deepEqual(loadDesign(s), { ...d, jobId: "", generateKey: "k1" });
  s.map.set(DESIGN_KEY, JSON.stringify({ ...d, jobId: 7 }));
  assert.deepEqual(loadDesign(s), { ...d, jobId: "", generateKey: "" });
});

test("a pending save round-trips, and a malformed one is ignored", async () => {
  const { PENDING_KEY, loadPending, savePending, clearPending } = await import("../js/state.js");
  assert.equal(PENDING_KEY, "metaldogs.pending.v1");
  const s = memoryStorage();
  const p = { templateId: "t1", uploadId: "u1", ownerToken: "tok", texts: { dog_name: "Burek" }, teeColour: "black" };
  assert.equal(loadPending(s), null);
  savePending(s, { ...p, extra: 1 });
  assert.deepEqual(loadPending(s), p);
  clearPending(s);
  assert.equal(loadPending(s), null);
  for (const bad of [{ ...p, uploadId: "" }, { ...p, texts: { dog_name: 5 } }, { ...p, texts: null }, { ...p, teeColour: 1 }]) {
    s.map.set(PENDING_KEY, JSON.stringify(bad));
    assert.equal(loadPending(s), null, JSON.stringify(bad));
  }
  const broken = { getItem() { throw new Error("x"); }, setItem() { throw new Error("x"); }, removeItem() { throw new Error("x"); } };
  assert.equal(loadPending(broken), null);
  assert.doesNotThrow(() => savePending(broken, p));
  assert.doesNotThrow(() => clearPending(broken));
});
