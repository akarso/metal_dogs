import { test } from "node:test";
import assert from "node:assert/strict";
import { mount, memoryStorage, server, flush } from "./harness.js";
import { copy } from "../js/copy.pl.js";
import { DESIGN_KEY, loadDesign } from "../js/state.js";

const stored = () => [DESIGN_KEY, JSON.stringify({ designId: "d1", ownerToken: "tok", templateId: "t1" })];
const design = (status, extra = {}) => ({ status, attemptsRemaining: 2, retryAfter: 0, artworkUrl: "/media/a", mockupUrl: "/media/m", teeColour: "white", ...extra });
const sizes = [{ variantId: "v-m", size: "M", inStock: true }];

async function approved(status = "approved") {
  const f = await mount({ storage: memoryStorage([stored()]) });
  await f.settle(f.calls.design[0], design(status));
  return f;
}

test("an approved design offers the sizes of its tee colour, and start over stays", async () => {
  const f = await approved();
  assert.equal(f.calls.sizes.length, 1);
  assert.deepEqual(f.calls.sizes[0].body, { teeColour: "white" });
  await f.settle(f.calls.sizes[0], sizes);
  assert.ok(f.$("add-to-cart"));
  assert.ok(f.$("start-over"));
});

test("adding goes to the cart page the answer names", async () => {
  const f = await approved();
  await f.settle(f.calls.sizes[0], sizes);
  f.$("size-v-m").checked = true;
  f.$("size-v-m").dispatch("change");
  await f.click("add-to-cart");
  assert.deepEqual(f.calls.add[0].body, { designId: "d1", ownerToken: "tok", variantId: "v-m" });
  await f.settle(f.calls.add[0], { cartUrl: "/cart" });
  assert.deepEqual(f.went, ["/cart"]);
});

test("an ordered design shows no picker and says it is ordered", async () => {
  const f = await approved("ordered");
  assert.equal(f.calls.sizes.length, 0);
  assert.equal(f.$("sizes"), null);
  assert.equal(f.$("progress-hint").textContent, copy.approvedOrdered);
});

test("approving in the page brings up the picker", async () => {
  const f = await mount({ storage: memoryStorage([stored()]) });
  await f.settle(f.calls.design[0], design("preview_ready"));
  for (const id of ["preview-mockup", "preview-artwork"]) f.$(id).dispatch("load");
  await f.click("approve");
  await f.click("approve-confirm");
  await f.settle(f.calls.approve[0], design("approved"));
  assert.equal(f.calls.sizes.length, 1);
});

test("a design no longer approved is read again; an expired one goes back to the form", async () => {
  const f = await approved();
  await f.settle(f.calls.sizes[0], sizes);
  f.$("size-v-m").checked = true;
  f.$("size-v-m").dispatch("change");
  await f.click("add-to-cart");
  await f.settle(f.calls.add[0], server(409, "invalid_transition"));
  assert.equal(f.calls.design.length, 2);
  await f.settle(f.calls.design[1], design("ordered"));
  assert.equal(f.$("sizes"), null);

  const g = await approved();
  await g.settle(g.calls.sizes[0], sizes);
  g.$("size-v-m").checked = true;
  g.$("size-v-m").dispatch("change");
  await g.click("add-to-cart");
  await g.settle(g.calls.add[0], server(404, "not_found"));
  assert.equal(loadDesign(g.storage), null);
  assert.ok(g.$("design-form"));
});

test("start over drops the picker; its late answer changes nothing", async () => {
  const f = await approved();
  await f.click("start-over");
  await f.settle(f.calls.sizes[0], sizes);
  await flush();
  assert.equal(f.$("add-to-cart"), null);
  assert.ok(f.$("design-form"));
});
