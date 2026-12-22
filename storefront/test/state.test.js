import { test } from "node:test";
import assert from "node:assert/strict";
import { STATE_KEY, loadState, saveState, reconcile } from "../js/state.js";

const memoryStorage = () => {
  const m = new Map();
  return { getItem: (k) => (m.has(k) ? m.get(k) : null), setItem: (k, v) => m.set(k, String(v)), map: m };
};
const empty = { genre: null, templateId: null };

test("save then load round-trips under STATE_KEY", () => {
  const s = memoryStorage();
  saveState(s, { genre: "punk", templateId: "t1" });
  assert.ok(s.map.has(STATE_KEY));
  assert.equal(STATE_KEY, "metaldogs.customizer.v1");
  assert.deepEqual(loadState(s), { genre: "punk", templateId: "t1" });
});

test("nothing stored, invalid JSON or wrong types load as empty", () => {
  assert.deepEqual(loadState(memoryStorage()), empty);
  const s = memoryStorage();
  s.setItem(STATE_KEY, "{not json");
  assert.deepEqual(loadState(s), empty);
  s.setItem(STATE_KEY, JSON.stringify({ genre: 5, templateId: ["x"] }));
  assert.deepEqual(loadState(s), empty);
  s.setItem(STATE_KEY, "null");
  assert.deepEqual(loadState(s), empty);
});

test("throwing or missing storage never breaks the page", () => {
  const broken = {
    getItem() {
      throw new Error("SecurityError");
    },
    setItem() {
      throw new Error("QuotaExceededError");
    },
  };
  assert.deepEqual(loadState(broken), empty);
  assert.doesNotThrow(() => saveState(broken, { genre: "punk", templateId: null }));
  assert.deepEqual(loadState(null), empty);
  assert.doesNotThrow(() => saveState(null, empty));
});

test("reconcile drops what is no longer published", () => {
  const list = [
    { id: "a", genre: "punk" },
    { id: "b", genre: "thrash" },
  ];
  assert.deepEqual(reconcile({ genre: "punk", templateId: "gone" }, list), { genre: "punk", templateId: null });
  assert.deepEqual(reconcile({ genre: "doom_metal", templateId: null }, list), empty);
  assert.deepEqual(reconcile({ genre: "doom_metal", templateId: "gone" }, list), empty);
  assert.deepEqual(reconcile({ genre: "punk", templateId: "b" }, list), { genre: "thrash", templateId: "b" });
  assert.deepEqual(reconcile({ genre: "punk", templateId: "a" }, list), { genre: "punk", templateId: "a" });
  assert.deepEqual(reconcile(empty, []), empty);
});
