import { test } from "node:test";
import assert from "node:assert/strict";
import { mount, memoryStorage, server } from "./harness.js";
import { ApiError } from "../js/api.js";
import { copy } from "../js/copy.pl.js";
import { DESIGN_KEY, loadDesign } from "../js/state.js";

const stored = (extra = {}) => [DESIGN_KEY, JSON.stringify({ designId: "d1", ownerToken: "tok", templateId: "t1", ...extra })];
const links = { artworkUrl: "/media/signed/art-1", mockupUrl: "/media/signed/mock-1" };
const design = (status, extra = {}) => ({ status, attemptsRemaining: 2, retryAfter: 0, ...links, ...extra });
const text = (f, id) => f.$(id)?.textContent;
const fill = (s, vars) => s.replace(/\{(\w+)\}/g, (_, k) => String(vars[k]));

// ready: a reload of a design whose preview is ready; load: the browser loaded both pictures.
async function ready(extra = {}, { load = true } = {}) {
  const f = await mount({ storage: memoryStorage([stored()]) });
  await f.settle(f.calls.design[0], design("preview_ready", extra));
  if (load) loadAll(f);
  return f;
}
function loadAll(f) {
  for (const id of ["preview-mockup", "preview-artwork"]) f.$(id)?.dispatch("load");
}

test("a ready design shows the tee and the artwork, labelled, with approve and regenerate", async () => {
  const f = await ready();
  assert.equal(text(f, "progress-heading"), copy.genReadyHeading);
  assert.equal(f.$("preview-mockup").src, "/media/signed/mock-1");
  assert.equal(f.$("preview-artwork").src, "/media/signed/art-1");
  assert.equal(f.$("preview-mockup").alt, copy.previewMockupAlt);
  const captions = f.root.querySelectorAll("figcaption").map((c) => c.textContent);
  assert.deepEqual(captions, [copy.previewMockup, copy.previewArtwork]);
  assert.equal(text(f, "approve"), copy.approve);
  assert.equal(text(f, "regenerate"), fill(copy.regenerate, { n: 2 }));
  assert.ok(f.$("start-over"));
});

test("a picture whose link expired gets fresh links once, then offers to load again", async () => {
  const f = await ready({}, { load: false });
  f.$("preview-mockup").dispatch("error");
  assert.equal(f.calls.design.length, 2, "did not ask for fresh links");
  await f.settle(f.calls.design[1], design("preview_ready", { mockupUrl: "/media/signed/mock-2", artworkUrl: "/media/signed/art-2" }));
  assert.equal(f.$("preview-mockup").src, "/media/signed/mock-2");
  assert.equal(f.$("preview-artwork").src, "/media/signed/art-2");
  f.$("preview-mockup").dispatch("error");
  assert.equal(f.calls.design.length, 2, "asked again in a loop");
  assert.equal(text(f, "preview-status"), copy.previewFailed);
  await f.click("preview-reload");
  assert.equal(f.calls.design.length, 3);
  await f.settle(f.calls.design[2], design("preview_ready", { mockupUrl: "/media/signed/mock-3" }));
  assert.equal(f.$("preview-mockup").src, "/media/signed/mock-3");
  assert.equal(f.$("preview-reload"), null);
});

test("a design without links tries fresh ones, then says the preview did not load", async () => {
  const f = await ready({ artworkUrl: "", mockupUrl: "" });
  assert.equal(f.calls.design.length, 2);
  await f.settle(f.calls.design[1], design("preview_ready", { artworkUrl: "", mockupUrl: "" }));
  assert.equal(text(f, "preview-status"), copy.previewFailed);
  assert.ok(f.$("preview-reload"));
});

test("regenerate waits out the cooldown, then starts with a new key", async () => {
  const f = await ready({ retryAfter: 4 });
  assert.ok(f.$("regenerate").disabled);
  assert.equal(text(f, "regenerate"), fill(copy.regenerateIn, { s: 4 }));
  await f.timers.advance(4000);
  assert.ok(!f.$("regenerate").disabled);
  await f.click("regenerate");
  await f.click("regenerate-confirm");
  assert.equal(f.calls.generate.length, 1);
  assert.equal(f.calls.generate[0].body.key, "key-1");
  assert.equal(text(f, "progress-heading"), copy.genHeading);
});

test("with no attempts left there is no regenerate, and the hint says so", async () => {
  const f = await ready({ attemptsRemaining: 0 });
  assert.equal(f.$("regenerate"), null);
  assert.equal(text(f, "progress-hint"), copy.noMoreAttempts);
  assert.ok(f.$("approve"));
});

test("approve asks first; back sends nothing", async () => {
  const f = await ready();
  await f.click("approve");
  assert.equal(text(f, "progress-status"), copy.approveConfirm);
  assert.equal(f.calls.approve.length, 0);
  assert.equal(f.$("regenerate"), null, "regenerate offered inside the confirmation");
  assert.ok(f.$("preview-mockup"), "the pictures went away while confirming");
  await f.click("approve-back");
  assert.equal(f.calls.approve.length, 0);
  assert.ok(f.$("approve"));
});

test("confirming approves once, even pressed twice, and locks the design", async () => {
  const f = await ready();
  await f.click("approve");
  await f.click("approve-confirm");
  await f.click("approve-confirm");
  assert.equal(f.calls.approve.length, 1);
  assert.deepEqual(f.calls.approve[0].body, { designId: "d1", ownerToken: "tok" });
  await f.settle(f.calls.approve[0], design("approved", { mockupUrl: "/media/signed/mock-9" }));
  assert.equal(text(f, "progress-heading"), copy.approvedHeading);
  assert.equal(f.$("preview-mockup").src, "/media/signed/mock-9");
  for (const id of ["approve", "regenerate", "change-photo", "retry-generate"]) assert.equal(f.$(id), null, `${id} on an approved design`);
  assert.ok(f.$("start-over"));
  assert.equal(loadDesign(f.storage).designId, "d1");
});

test("an approve that failed keeps the confirmation with the error; again works", async () => {
  const f = await ready();
  await f.click("approve");
  await f.click("approve-confirm");
  await f.settle(f.calls.approve[0], server(503, "unavailable", { versionId: "v1" }));
  assert.equal(text(f, "progress-status"), copy.approveConfirm, "the statement that it is final went away");
  assert.equal(text(f, "progress-hint"), copy.approveFailed);
  assert.equal(document.activeElement?.id, "approve-confirm", "focus lost after the failure");
  assert.ok(!f.$("approve-confirm").disabled);
  await f.click("approve-confirm");
  await f.settle(f.calls.approve[1], design("approved"));
  assert.equal(text(f, "progress-heading"), copy.approvedHeading);
});

test("an approve lost on the way keeps the confirmation and says so", async () => {
  const f = await ready();
  await f.click("approve");
  await f.click("approve-confirm");
  await f.settle(f.calls.approve[0], new ApiError("network", "x"));
  assert.equal(text(f, "progress-hint"), copy.approveFailed);
  assert.ok(f.$("approve-confirm"));
});

test("an approve refused as out of date follows the design", async () => {
  const f = await ready();
  await f.click("approve");
  await f.click("approve-confirm");
  await f.settle(f.calls.approve[0], server(409, "invalid_transition"));
  assert.equal(f.calls.design.length, 2);
  await f.settle(f.calls.design[1], design("approved"));
  assert.equal(text(f, "progress-heading"), copy.approvedHeading);
});

test("artwork that cannot be approved says so and offers to regenerate", async () => {
  const f = await ready();
  await f.click("approve");
  await f.click("approve-confirm");
  await f.settle(f.calls.approve[0], server(422, "checksum_mismatch"));
  assert.equal(text(f, "progress-status"), copy.approveRefused);
  assert.ok(f.$("regenerate"));
  assert.equal(f.$("approve-confirm"), null);
});

test("an expired design on approve clears storage and shows the form", async () => {
  const f = await ready();
  await f.click("approve");
  await f.click("approve-confirm");
  await f.settle(f.calls.approve[0], server(404, "not_found"));
  assert.equal(loadDesign(f.storage), null);
  assert.ok(f.$("design-form"));
});

test("a reload of an approved or ordered design shows the approved view", async () => {
  for (const status of ["approved", "ordered"]) {
    const f = await mount({ storage: memoryStorage([stored()]) });
    await f.settle(f.calls.design[0], design(status));
    assert.equal(text(f, "progress-heading"), copy.approvedHeading, status);
    assert.equal(f.$("approve"), null);
    assert.ok(f.$("preview-artwork"));
  }
});

test("a job that ends well shows the pictures", async () => {
  const f = await mount({ storage: memoryStorage([stored({ jobId: "j1" })]) });
  await f.settle(f.calls.design[0], design("generating"));
  await f.timers.advance(1000);
  await f.settle(f.calls.job[0], { status: "succeeded", terminalReason: "", errorCode: "", retryAfter: 0 });
  await f.settle(f.calls.design[1], design("preview_ready"));
  assert.equal(f.$("preview-artwork").src, "/media/signed/art-1");
});

test("leaving the preview clears the pictures", async () => {
  const f = await ready();
  await f.click("regenerate");
  await f.click("regenerate-confirm");
  assert.equal(f.$("preview-mockup"), null);
});

test("the artwork sits on the tee's colour, so black ink stays visible", async () => {
  const f = await ready({ teeColour: "white" });
  const fig = f.root.querySelectorAll("figure")[1];
  assert.ok(fig.classList.contains("preview-on-white"));
  const g = await ready({ teeColour: "black" });
  assert.ok(g.root.querySelectorAll("figure")[1].classList.contains("preview-on-black"));
});

test("a refresh that brings the same links again says the preview did not load", async () => {
  // Links signed within the same second are the same string: no new load, so no second error.
  const f = await ready({}, { load: false });
  f.$("preview-mockup").dispatch("error");
  await f.settle(f.calls.design[1], design("preview_ready"));
  assert.equal(text(f, "preview-status"), copy.previewFailed);
  assert.ok(f.$("preview-reload"));
});

test("an approve refused while the design is still ready says it cannot be approved", async () => {
  // The server answers 409 for a ready design whose artwork is gone or incomplete.
  const f = await ready();
  await f.click("approve");
  await f.click("approve-confirm");
  await f.settle(f.calls.approve[0], server(409, "invalid_transition"));
  await f.settle(f.calls.design[1], design("preview_ready"));
  assert.equal(text(f, "progress-status"), copy.approveRefused);
  assert.equal(f.$("approve"), null, "offered the same approve again");
  assert.ok(f.$("regenerate"));
});

test("a slow refresh from earlier pictures does not overwrite a newer generation", async () => {
  const f = await ready({}, { load: false });
  f.$("preview-mockup").dispatch("error"); // design[1]: fresh links, still pending
  await f.click("regenerate");
  await f.click("regenerate-confirm");
  await f.settle(f.calls.generate[0], { jobId: "j1", status: "queued", retryAfter: 0 });
  await f.timers.advance(1000);
  await f.settle(f.calls.job[0], { status: "succeeded", terminalReason: "", errorCode: "", retryAfter: 0 });
  await f.settle(f.calls.design[2], design("preview_ready", { mockupUrl: "/media/signed/mock-new", artworkUrl: "/media/signed/art-new" }));
  await f.settle(f.calls.design[1], design("preview_ready", { mockupUrl: "/media/signed/mock-old", artworkUrl: "/media/signed/art-old" }));
  assert.equal(f.$("preview-mockup").src, "/media/signed/mock-new");
  assert.equal(f.$("preview-artwork").src, "/media/signed/art-new");
  f.$("preview-artwork").dispatch("error");
  assert.equal(f.calls.design.length, 4, "the new pictures' failure was swallowed");
});

test("approve waits until the artwork picture has loaded", async () => {
  const f = await ready({}, { load: false });
  assert.ok(f.$("approve").disabled, "approve before the artwork is on screen");
  f.$("preview-mockup").dispatch("load");
  assert.ok(f.$("approve").disabled, "the mockup alone opened approve");
  f.$("preview-artwork").dispatch("load");
  assert.ok(!f.$("approve").disabled);
  await f.click("approve");
  assert.ok(!f.$("approve-confirm").disabled);
});

test("artwork that never loads keeps approve off", async () => {
  const f = await ready({}, { load: false });
  f.$("preview-artwork").dispatch("error");
  await f.settle(f.calls.design[1], design("preview_ready", { artworkUrl: "/media/signed/art-2" }));
  f.$("preview-artwork").dispatch("error");
  assert.equal(text(f, "preview-status"), copy.previewFailed);
  assert.ok(f.$("approve").disabled, "approve with no artwork on screen");
});

test("a picture whose own link came back unchanged counts as failed", async () => {
  const f = await ready({}, { load: false });
  f.$("preview-mockup").dispatch("load");
  f.$("preview-artwork").dispatch("error");
  // The mockup link moved past a second boundary, the artwork link did not.
  await f.settle(f.calls.design[1], design("preview_ready", { mockupUrl: "/media/signed/mock-2" }));
  assert.equal(text(f, "preview-status"), copy.previewFailed);
});

test("a design without a mockup link shows the artwork alone and can be approved", async () => {
  const f = await ready({ mockupUrl: "" }, { load: false });
  assert.equal(f.calls.design.length, 1, "an absent mockup cost a refresh");
  assert.ok(f.$("preview-mockup").parent.hidden, "the empty mockup is still shown");
  f.$("preview-artwork").dispatch("load");
  assert.equal(text(f, "preview-status") ?? "", "");
  assert.ok(!f.$("approve").disabled);
});

test("a refresh that finds the design moved on follows it", async () => {
  const f = await ready({}, { load: false });
  f.$("preview-artwork").dispatch("error");
  await f.settle(f.calls.design[1], design("generating"));
  assert.equal(f.$("approve"), null, "kept approve on a design that is generating");
  assert.equal(f.calls.design.length, 3, "did not resume from the design");
});

test("a refresh of an expired design goes to the expired flow", async () => {
  const f = await ready({}, { load: false });
  f.$("preview-artwork").dispatch("error");
  await f.settle(f.calls.design[1], server(404, "not_found"));
  assert.equal(loadDesign(f.storage), null);
  assert.ok(f.$("design-form"));
});

test("a rate-limited approve holds the confirm button for the wait", async () => {
  const f = await ready();
  await f.click("approve");
  await f.click("approve-confirm");
  await f.settle(f.calls.approve[0], server(429, "", { retryAfter: 5 }));
  assert.equal(text(f, "progress-hint"), copy.approveFailed);
  assert.ok(f.$("approve-confirm").disabled, "a second press would hit the limit again");
  assert.equal(text(f, "approve-confirm"), fill(copy.approveYesIn, { s: 5 }));
  await f.timers.advance(5000);
  assert.ok(!f.$("approve-confirm").disabled);
  assert.equal(text(f, "approve-confirm"), copy.approveYes);
});

test("a fault in the page during approve is logged", async () => {
  const errors = [];
  const orig = console.error;
  console.error = (...a) => errors.push(a);
  try {
    const f = await ready();
    await f.click("approve");
    await f.click("approve-confirm");
    await f.settle(f.calls.approve[0], new TypeError("boom"));
    assert.equal(errors.length, 1);
    assert.equal(text(f, "progress-hint"), copy.approveFailed);
  } finally {
    console.error = orig;
  }
});

test("regenerate asks first: the current artwork will be replaced; back sends nothing", async () => {
  const f = await ready();
  await f.click("regenerate");
  assert.equal(text(f, "progress-status"), fill(copy.regenerateConfirm, { n: 1 }));
  assert.equal(f.calls.generate.length, 0);
  assert.equal(document.activeElement?.id, "regenerate-back");
  assert.ok(f.$("preview-artwork"), "the pictures went away while confirming");
  assert.equal(f.$("approve"), null);
  await f.click("regenerate-back");
  assert.equal(f.calls.generate.length, 0);
  assert.ok(f.$("approve"));
});

test("a refresh that answers after the view moved on does nothing", async () => {
  const f = await ready({}, { load: false });
  f.$("preview-artwork").dispatch("error"); // design[1]: fresh links, pending
  await f.click("regenerate");
  await f.click("regenerate-confirm");
  await f.settle(f.calls.design[1], design("generating"));
  assert.equal(f.calls.design.length, 2, "a stale refresh resumed");
  assert.equal(f.$("approve"), null, "a stale refresh brought the ready view back");
  await f.settle(f.calls.generate[0], { jobId: "j1", status: "queued", retryAfter: 0 });
  await f.timers.advance(10_000);
  assert.equal(f.calls.job.length, 1, "two poll loops");
});

test("a stale refresh answering 404 leaves the design alone", async () => {
  const f = await ready({}, { load: false });
  f.$("preview-artwork").dispatch("error");
  await f.click("regenerate");
  await f.click("regenerate-confirm");
  await f.settle(f.calls.design[1], server(404, "not_found"));
  assert.equal(loadDesign(f.storage).designId, "d1");
});

test("a new set of pictures never starts from the previous artwork", async () => {
  const f = await ready();
  await f.click("regenerate");
  await f.click("regenerate-confirm");
  await f.settle(f.calls.generate[0], { jobId: "j1", status: "queued", retryAfter: 0 });
  await f.timers.advance(1000);
  await f.settle(f.calls.job[0], { status: "succeeded", terminalReason: "", errorCode: "", retryAfter: 0 });
  await f.settle(f.calls.design[1], design("preview_ready", { artworkUrl: "" }));
  assert.ok(!f.$("preview-artwork").src, `the old artwork is still on screen: ${f.$("preview-artwork").src}`);
});

test("pictures still loading say so", async () => {
  const f = await ready({}, { load: false });
  assert.equal(text(f, "preview-status"), copy.previewLoading);
  f.$("preview-mockup").dispatch("load");
  f.$("preview-artwork").dispatch("load");
  assert.equal(text(f, "preview-status") ?? "", "");
});

test("regenerate from the refused view starts at once: there is nothing to keep", async () => {
  const f = await ready();
  await f.click("approve");
  await f.click("approve-confirm");
  await f.settle(f.calls.approve[0], server(422, "checksum_mismatch"));
  await f.click("regenerate");
  assert.equal(f.$("regenerate-confirm"), null, "asked to keep artwork the server refused");
  assert.equal(f.calls.generate.length, 1);
});

test("a regenerate refused for the cooldown goes back to the artwork, counting down", async () => {
  const f = await ready();
  await f.click("regenerate");
  await f.click("regenerate-confirm");
  await f.settle(f.calls.generate[0], server(429, "cooldown", { retryAfter: 7 }));
  // One read of the design: fresh links, the real attempt count and the server's cooldown.
  assert.equal(f.calls.design.length, 2, "rebuilt from the design read before the attempt");
  await f.settle(f.calls.design[1], design("preview_ready", { retryAfter: 7, artworkUrl: "/media/signed/art-fresh" }));
  assert.equal(text(f, "progress-heading"), copy.genReadyHeading);
  assert.equal(f.$("preview-artwork").src, "/media/signed/art-fresh");
  assert.ok(f.$("preview-artwork"), "the artwork is gone until a reload");
  assert.equal(f.$("change-photo"), null, "offered to throw the approvable artwork away");
  assert.ok(f.$("regenerate").disabled);
  assert.equal(text(f, "regenerate"), fill(copy.regenerateIn, { s: 7 }));
  assert.ok(f.$("approve"));
});

test("a regenerate refused for the limit goes back to the artwork without regenerate", async () => {
  const f = await ready();
  await f.click("regenerate");
  await f.click("regenerate-confirm");
  await f.settle(f.calls.generate[0], server(429, "limit_reached"));
  await f.settle(f.calls.design[1], design("preview_ready", { attemptsRemaining: 0 }));
  assert.equal(text(f, "progress-heading"), copy.genReadyHeading);
  assert.equal(f.$("regenerate"), null);
  assert.equal(text(f, "progress-hint"), copy.noMoreAttempts);
});

test("a regenerated result loads in a new picture element", async () => {
  const f = await ready();
  const old = f.$("preview-artwork");
  await f.click("regenerate");
  await f.click("regenerate-confirm");
  await f.settle(f.calls.generate[0], { jobId: "j1", status: "queued", retryAfter: 0 });
  await f.timers.advance(1000);
  await f.settle(f.calls.job[0], { status: "succeeded", terminalReason: "", errorCode: "", retryAfter: 0 });
  await f.settle(f.calls.design[1], design("preview_ready", { artworkUrl: "/media/signed/art-new" }));
  assert.notEqual(f.$("preview-artwork"), old, "the old element would show the old artwork while loading");
  assert.equal(f.$("preview-artwork").src, "/media/signed/art-new");
});

test("an approve that fails after the view moved on writes nothing into the new view", async () => {
  const f = await ready({}, { load: false });
  f.$("preview-artwork").dispatch("load");
  await f.click("approve");
  await f.click("approve-confirm");
  f.$("preview-mockup").dispatch("error"); // design[1]: fresh links
  await f.settle(f.calls.design[1], design("generating")); // another tab regenerated
  await f.settle(f.calls.approve[0], server(503, "unavailable"));
  assert.notEqual(text(f, "progress-hint"), copy.approveFailed);
});

test("no artwork counts as loaded once the pictures are gone", async () => {
  const f = await ready();
  assert.ok(!f.$("approve").disabled);
  await f.click("regenerate");
  await f.click("regenerate-confirm");
  await f.settle(f.calls.generate[0], server(429, "cooldown", { retryAfter: 7 }));
  await f.settle(f.calls.design[1], design("preview_ready", { retryAfter: 7 }));
  assert.ok(f.$("approve").disabled, "approve enabled before the new pictures loaded");
});
