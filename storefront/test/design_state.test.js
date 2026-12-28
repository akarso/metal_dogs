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

test("the saved design round-trips under its own key", () => {
  const s = memoryStorage();
  assert.equal(DESIGN_KEY, "metaldogs.design.v1");
  assert.notEqual(DESIGN_KEY, STATE_KEY);
  assert.equal(loadDesign(s), null);
  saveDesign(s, { ...d, extra: "dropped" });
  assert.deepEqual(JSON.parse(s.map.get(DESIGN_KEY)), d);
  assert.deepEqual(loadDesign(s), d);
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
  assert.equal(saveDesign(full, d), false);
  assert.equal(loadDesign(full), null);
  assert.equal(saveDesign(memoryStorage(), d), true);
});
