import { test } from "node:test";
import assert from "node:assert/strict";
import { fakeDocument } from "./fakedom.js";
import { deferred, flush, server } from "./harness.js";
import { ApiError } from "../js/api.js";
import { copy } from "../js/copy.pl.js";
import { mountSizes } from "../js/sizes.js";

const sizes = [
  { variantId: "v-s", size: "S", inStock: true },
  { variantId: "v-m", size: "M", inStock: true },
  { variantId: "v-l", size: "L", inStock: false },
];

function setup({ teeColour = "black" } = {}) {
  globalThis.document = fakeDocument();
  const calls = { sizes: [], add: [] };
  const api = {
    listTeeSizes: (body) => {
      const d = deferred();
      calls.sizes.push({ body, ...d });
      return d.promise;
    },
    addToCart: (body) => {
      const d = deferred();
      calls.add.push({ body, ...d });
      return d.promise;
    },
  };
  const went = [];
  let gone = 0;
  let stale = 0;
  const slot = document.createElement("div");
  const handle = mountSizes(slot, {
    api,
    auth: () => ({ designId: "d1", ownerToken: "tok" }),
    teeColour,
    navigate: (url) => went.push(url),
    onGone: () => gone++,
    onStale: () => stale++,
  });
  const $ = (id) => slot.querySelector(`#${id}`);
  const settle = async (call, value) => {
    if (value instanceof Error) call.reject(value);
    else call.resolve(value);
    await flush();
  };
  const pick = (id) => {
    $(id).checked = true;
    $(id).dispatch("change");
  };
  return { slot, handle, calls, went, $, settle, pick, gone: () => gone, stale: () => stale };
}

const statusText = (f) => f.$("sizes-status").textContent;

test("it asks for the sizes in the design's colour and says it is loading", async () => {
  const f = setup({ teeColour: "white" });
  assert.deepEqual(f.calls.sizes[0].body, { teeColour: "white" });
  assert.equal(statusText(f), copy.sizesLoading);
  assert.equal(f.$("add-to-cart"), null);
});

test("one radio per size in a labelled group; a size out of stock cannot be picked", async () => {
  const f = setup();
  await f.settle(f.calls.sizes[0], sizes);
  const legend = f.slot.querySelector("legend");
  assert.equal(legend.textContent, copy.sizesLegend);
  const radios = f.slot.querySelectorAll("input");
  assert.deepEqual(
    radios.map((r) => [r.id, r.type, r.name, r.value, r.disabled]),
    [
      ["size-v-s", "radio", "size", "v-s", false],
      ["size-v-m", "radio", "size", "v-m", false],
      ["size-v-l", "radio", "size", "v-l", true],
    ],
  );
  const labels = f.slot.querySelectorAll("label").map((l) => l.textContent);
  assert.deepEqual(labels, ["S", "M", copy.sizeOut.replace("{size}", "L")]);
  assert.equal(statusText(f), "");
});

test("add to cart waits for a size, then sends one request however often it is pressed", async () => {
  const f = setup();
  await f.settle(f.calls.sizes[0], sizes);
  assert.equal(f.$("add-to-cart").disabled, true);
  f.pick("size-v-m");
  assert.equal(f.$("add-to-cart").disabled, false);
  f.$("add-to-cart").click();
  f.$("add-to-cart").click();
  await flush();
  assert.equal(f.calls.add.length, 1);
  assert.deepEqual(f.calls.add[0].body, { designId: "d1", ownerToken: "tok", variantId: "v-m" });
  assert.equal(statusText(f), copy.addingToCart);
  assert.equal(f.$("size-picker").disabled, true);
  await f.settle(f.calls.add[0], { cartUrl: "/cart" });
  assert.deepEqual(f.went, ["/cart"]);
});

test("a size already in the cart with another design: says so, and the picker comes back", async () => {
  const f = setup();
  await f.settle(f.calls.sizes[0], sizes);
  f.pick("size-v-s");
  f.$("add-to-cart").click();
  await f.settle(f.calls.add[0], server(409, "conflict"));
  assert.equal(statusText(f), copy.cartConflict);
  assert.equal(f.$("size-picker").disabled, false);
  assert.equal(f.$("add-to-cart").disabled, false);
  assert.deepEqual(f.went, []);
});

test("any other refusal or no answer: a retryable failure", async () => {
  for (const err of [server(503, "unavailable"), new ApiError("network", "x")]) {
    const f = setup();
    await f.settle(f.calls.sizes[0], sizes);
    f.pick("size-v-s");
    f.$("add-to-cart").click();
    await f.settle(f.calls.add[0], err);
    assert.equal(statusText(f), copy.cartFailed, `${err.status} ${err.code}`);
    assert.equal(f.$("add-to-cart").disabled, false);
  }
});

for (const err of [server(422, "unprocessable"), server(409, "design_mismatch")]) test(`a refused add (${err.status} ${err.code}): says the size cannot be added, without retry advice, and reloads the sizes`, async () => {
  const f = setup();
  await f.settle(f.calls.sizes[0], sizes);
  f.pick("size-v-s");
  f.$("add-to-cart").click();
  await f.settle(f.calls.add[0], err);
  assert.equal(f.calls.sizes.length, 2, "the size list is read again");
  assert.equal(statusText(f), copy.cartRefused);
  await f.settle(f.calls.sizes[1], sizes.filter((s) => s.variantId !== "v-s"));
  assert.equal(f.$("size-v-s"), null, "a size that is gone disappears");
  assert.ok(f.$("size-v-m"));
  assert.equal(statusText(f), copy.cartRefused, "the message stays after the reload");
  assert.equal(f.$("add-to-cart").disabled, true, "nothing picked after the reload");
  assert.equal(f.calls.add.length, 1);
});

test("a refused add whose size reload fails: the retry brings the refusal back with the sizes", async () => {
  const f = setup();
  await f.settle(f.calls.sizes[0], sizes);
  f.pick("size-v-s");
  f.$("add-to-cart").click();
  await f.settle(f.calls.add[0], server(422, "unprocessable"));
  await f.settle(f.calls.sizes[1], server(503, "unavailable"));
  assert.equal(statusText(f), copy.sizesFailed);
  f.$("sizes-retry").click();
  await f.settle(f.calls.sizes[2], sizes);
  assert.ok(f.$("size-v-m"));
  assert.equal(statusText(f), copy.cartRefused);
});

test("a refused add whose size reload has nothing in stock: says no size is available", async () => {
  const f = setup();
  await f.settle(f.calls.sizes[0], sizes);
  f.pick("size-v-s");
  f.$("add-to-cart").click();
  await f.settle(f.calls.add[0], server(422, "unprocessable"));
  await f.settle(f.calls.sizes[1], sizes.map((s) => ({ ...s, inStock: false })));
  assert.equal(statusText(f), copy.sizesNone);
  assert.equal(f.$("size-picker"), null);
});

test("an expired design hands over; a design no longer approved re-reads the design", async () => {
  const f = setup();
  await f.settle(f.calls.sizes[0], sizes);
  f.pick("size-v-s");
  f.$("add-to-cart").click();
  await f.settle(f.calls.add[0], server(404, "not_found"));
  assert.equal(f.gone(), 1);

  const g = setup();
  await g.settle(g.calls.sizes[0], sizes);
  g.pick("size-v-s");
  g.$("add-to-cart").click();
  await g.settle(g.calls.add[0], server(409, "invalid_transition"));
  assert.equal(g.stale(), 1);
});

test("the tee not on sale yet (404): says so, with nothing to press", async () => {
  const f = setup();
  await f.settle(f.calls.sizes[0], server(404));
  assert.equal(statusText(f), copy.sizesNotOnSale);
  assert.equal(f.$("add-to-cart"), null);
  assert.equal(f.$("sizes-retry"), null);
});

test("sizes that fail to load offer a retry", async () => {
  const f = setup();
  await f.settle(f.calls.sizes[0], new ApiError("network", "x"));
  assert.equal(statusText(f), copy.sizesFailed);
  f.$("sizes-retry").click();
  await flush();
  assert.equal(f.calls.sizes.length, 2);
  assert.equal(statusText(f), copy.sizesLoading);
  await f.settle(f.calls.sizes[1], sizes);
  assert.ok(f.$("add-to-cart"));
});

test("no size in stock, or none in this colour: says so, with nothing to press", async () => {
  for (const list of [[], [{ variantId: "v-l", size: "L", inStock: false }]]) {
    const f = setup();
    await f.settle(f.calls.sizes[0], list);
    assert.equal(statusText(f), copy.sizesNone);
    assert.equal(f.$("add-to-cart"), null);
  }
});

test("after destroy, late answers change nothing", async () => {
  const f = setup();
  f.handle.destroy();
  await f.settle(f.calls.sizes[0], sizes);
  assert.equal(f.$("add-to-cart"), null);

  const g = setup();
  await g.settle(g.calls.sizes[0], sizes);
  g.pick("size-v-s");
  g.$("add-to-cart").click();
  await flush();
  g.handle.destroy();
  await g.settle(g.calls.add[0], { cartUrl: "/cart" });
  assert.deepEqual(g.went, []);
});
