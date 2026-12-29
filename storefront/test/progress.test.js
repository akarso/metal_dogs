import { test } from "node:test";
import assert from "node:assert/strict";
import { mount, filled, memoryStorage, server } from "./harness.js";
import { ApiError } from "../js/api.js";
import { copy } from "../js/copy.pl.js";
import { DESIGN_KEY, PENDING_KEY, loadDesign, loadPending } from "../js/state.js";

const stored = (extra = {}) => [DESIGN_KEY, JSON.stringify({ designId: "d1", ownerToken: "tok", templateId: "t1", ...extra })];
const design = (status, extra = {}) => ({ status, attemptsRemaining: 2, retryAfter: 0, ...extra });
const job = (status, extra = {}) => ({ status, terminalReason: "", errorCode: "", retryAfter: 0, ...extra });
const text = (f, id) => f.$(id)?.textContent;

// saved runs a save through to the generation request.
async function saved() {
  const f = await filled();
  await f.submit();
  await f.settle(f.calls.upload[0], { uploadId: "u1" });
  await f.settle(f.calls.create[0], { designId: "d1", ownerToken: "tok" });
  return f;
}

test("a save starts generation with a key stored before the request, then shows each phase", async () => {
  const f = await saved();
  assert.equal(f.calls.generate.length, 1);
  assert.deepEqual(f.calls.generate[0].body, { designId: "d1", ownerToken: "tok", key: "key-1" });
  assert.equal(loadDesign(f.storage).generateKey, "key-1", "key not stored before the request");
  assert.equal(loadPending(f.storage), null, "pending save kept after success");
  assert.equal(text(f, "progress-status"), copy.genStarting);
  await f.settle(f.calls.generate[0], { jobId: "j1", status: "queued", retryAfter: 2 });
  assert.equal(loadDesign(f.storage).jobId, "j1");
  assert.equal(text(f, "progress-status"), copy.genQueued);
  assert.equal(f.calls.job.length, 0, "polled before retry_after");
  await f.timers.advance(2000);
  assert.deepEqual(f.calls.job[0].body, { jobId: "j1", ownerToken: "tok" });
  await f.settle(f.calls.job[0], job("running"));
  assert.equal(text(f, "progress-status"), copy.genCreating);
  await f.timers.advance(10_000);
  await f.settle(f.calls.job[1], job("validating"));
  assert.equal(text(f, "progress-status"), copy.genChecking);
  await f.timers.advance(10_000);
  await f.settle(f.calls.job[2], job("succeeded"));
  await f.settle(f.calls.design[0], design("preview_ready", { attemptsRemaining: 2 }));
  assert.equal(text(f, "progress-heading"), copy.genReadyHeading);
  assert.equal(text(f, "progress-hint"), copy.genAttemptsLeft.replace("{n}", "2"));
  assert.equal(f.timers.pending(), 0, "a timer is still running after the end");
});

test("a long generation adds the slow notice and keeps polling", async () => {
  const f = await saved();
  await f.settle(f.calls.generate[0], { jobId: "j1", status: "queued", retryAfter: 0 });
  for (let i = 0; i < 20; i++) {
    await f.timers.advance(10_000);
    await f.settle(f.calls.job.at(-1), job("running"));
  }
  assert.equal(text(f, "progress-hint"), copy.genSlow);
  assert.ok(f.timers.pending() > 0);
});

test("a lost connection while polling says so and keeps polling", async () => {
  const f = await saved();
  await f.settle(f.calls.generate[0], { jobId: "j1", status: "queued", retryAfter: 0 });
  await f.timers.advance(1000);
  await f.settle(f.calls.job[0], new ApiError("network", "offline"));
  assert.equal(text(f, "progress-status"), copy.genOffline);
  await f.timers.advance(10_000);
  assert.equal(f.calls.job.length, 2);
});

test("a start whose answer was lost is retried with the same key", async () => {
  const f = await saved();
  await f.settle(f.calls.generate[0], new ApiError("network", "lost"));
  await f.timers.advance(10_000);
  assert.equal(f.calls.generate.length, 2);
  assert.equal(f.calls.generate[1].body.key, "key-1");
});

test("a failed generation words the reason and offers another try with a new key", async () => {
  const f = await saved();
  await f.settle(f.calls.generate[0], { jobId: "j1", status: "queued", retryAfter: 0 });
  await f.timers.advance(1000);
  await f.settle(f.calls.job[0], job("failed", { terminalReason: "validation_failed" }));
  await f.settle(f.calls.design[0], design("generation_failed", { attemptsRemaining: 2 }));
  assert.equal(text(f, "progress-status"), copy.genFailedArtwork);
  assert.equal(text(f, "retry-generate"), copy.genRetry.replace("{n}", "2"));
  assert.equal(document.activeElement, f.$("progress-heading"));
  await f.click("retry-generate");
  assert.equal(f.calls.generate[1].body.key, "key-2");
});

test("a retry waits out the cooldown with a countdown", async () => {
  const f = await mount({ storage: memoryStorage([stored({ jobId: "j1", generateKey: "key-0" })]) });
  await f.settle(f.calls.design[0], design("generation_failed", { retryAfter: 3 }));
  await f.settle(f.calls.job[0], job("failed", { terminalReason: "provider_error" }));
  assert.equal(text(f, "progress-status"), copy.genFailed);
  assert.ok(f.$("retry-generate").disabled);
  assert.equal(text(f, "retry-generate"), copy.genRetryIn.replace("{s}", "3"));
  await f.timers.advance(3000);
  assert.ok(!f.$("retry-generate").disabled);
  assert.equal(text(f, "retry-generate"), copy.genRetry.replace("{n}", "2"));
});

test("a server cooldown on start, and a reached limit, are shown", async () => {
  const f = await mount({ storage: memoryStorage([stored()]) });
  await f.settle(f.calls.design[0], design("draft"));
  await f.click("generate");
  await f.settle(f.calls.generate[0], server(429, "cooldown", { retryAfter: 5 }));
  assert.equal(text(f, "progress-status"), copy.genCooldown);
  assert.ok(f.$("retry-generate").disabled);
  await f.timers.advance(5000);
  await f.click("retry-generate");
  assert.equal(f.calls.generate[1].body.key, f.calls.generate[0].body.key, "no job was made: the same key is fine");
  await f.settle(f.calls.generate[1], server(429, "limit_reached"));
  assert.equal(text(f, "progress-status"), copy.genNoAttempts);
  assert.equal(f.$("retry-generate"), null);
});

test("no attempts left: no retry, only start over", async () => {
  const f = await mount({ storage: memoryStorage([stored({ jobId: "j1" })]) });
  await f.settle(f.calls.design[0], design("generation_failed", { attemptsRemaining: 0 }));
  await f.settle(f.calls.job[0], job("failed", { terminalReason: "validation_failed" }));
  assert.equal(text(f, "progress-status"), copy.genNoAttempts);
  assert.equal(f.$("retry-generate"), null);
  assert.ok(f.$("start-over"));
});

test("a reload while generating polls the stored job and starts nothing", async () => {
  const f = await mount({ storage: memoryStorage([stored({ jobId: "j1", generateKey: "key-0" })]) });
  await f.settle(f.calls.design[0], design("generating"));
  await f.timers.advance(1000);
  assert.equal(f.calls.generate.length, 0);
  assert.equal(f.calls.job[0].body.jobId, "j1");
});

test("a reload before the job id arrived asks again with the stored key", async () => {
  const f = await mount({ storage: memoryStorage([stored({ generateKey: "key-0" })]) });
  await f.settle(f.calls.design[0], design("draft"));
  assert.equal(f.calls.generate[0].body.key, "key-0");
  await f.settle(f.calls.generate[0], server(409, "invalid_transition", { jobId: "j7" }));
  await f.timers.advance(1000);
  assert.equal(f.calls.job[0].body.jobId, "j7");
  assert.equal(loadDesign(f.storage).jobId, "j7");
});

test("a design saved without a job offers to create the preview", async () => {
  const f = await mount({ storage: memoryStorage([stored()]) });
  await f.settle(f.calls.design[0], design("draft"));
  assert.equal(text(f, "progress-heading"), copy.savedHeading);
  assert.equal(text(f, "generate"), copy.generate);
  assert.equal(f.calls.generate.length, 0);
});

test("a ready design shows the ready view on reload", async () => {
  const f = await mount({ storage: memoryStorage([stored({ jobId: "j1" })]) });
  await f.settle(f.calls.design[0], design("preview_ready", { attemptsRemaining: 1 }));
  assert.equal(text(f, "progress-heading"), copy.genReadyHeading);
});

test("an expired design clears storage and shows the form with a message", async () => {
  const f = await mount({ storage: memoryStorage([stored({ jobId: "j1" })]) });
  await f.settle(f.calls.design[0], server(404, "not_found"));
  assert.equal(loadDesign(f.storage), null);
  assert.ok(f.$("design-form"));
  assert.equal(f.status(), copy.designGone);
  assert.equal(f.timers.pending(), 0);
});

test("a pending save is replayed after a reload and then generates", async () => {
  const pending = { templateId: "t1", uploadId: "u1", ownerToken: "tok", texts: { dog_name: "Rex" }, teeColour: "black" };
  const f = await mount({ storage: memoryStorage([[PENDING_KEY, JSON.stringify(pending)]]) });
  assert.deepEqual(f.calls.create[0].body, { templateId: "t1", uploadId: "u1", texts: { dog_name: "Rex" }, teeColour: "black", ownerToken: "tok" });
  await f.settle(f.calls.create[0], { designId: "d1", ownerToken: "tok" });
  assert.equal(loadPending(f.storage), null);
  assert.equal(loadDesign(f.storage).designId, "d1");
  assert.equal(f.calls.generate.length, 1);
});

test("a refused pending save is dropped and the form shown", async () => {
  const pending = { templateId: "t1", uploadId: "u1", ownerToken: "tok", texts: { dog_name: "Rex" }, teeColour: "black" };
  const f = await mount({ storage: memoryStorage([[PENDING_KEY, JSON.stringify(pending)]]) });
  await f.settle(f.calls.create[0], server(422, "upload_already_attached"));
  assert.equal(loadPending(f.storage), null);
  assert.ok(f.$("design-form"));
});

test("a stored design beats a pending save: the pending one is dropped, not replayed", async () => {
  const pending = { templateId: "t1", uploadId: "u9", ownerToken: "tok9", texts: { dog_name: "Rex" }, teeColour: "black" };
  const f = await mount({ storage: memoryStorage([stored({ jobId: "j1" }), [PENDING_KEY, JSON.stringify(pending)]]) });
  assert.equal(f.calls.create.length, 0);
  assert.equal(loadPending(f.storage), null);
  assert.equal(f.calls.design.length, 1);
});

test("a save kept pending while offline, and dropped once refused", async () => {
  const f = await filled();
  await f.submit();
  await f.settle(f.calls.upload[0], { uploadId: "u1" });
  assert.equal(loadPending(f.storage)?.uploadId, "u1", "not written before the create");
  await f.settle(f.calls.create[0], new ApiError("network", "lost"));
  assert.equal(loadPending(f.storage)?.uploadId, "u1");
  await f.submit();
  await f.settle(f.calls.create[1], server(422, "invalid_texts", { field: "dog_name", reason: "blocked_word" }));
  assert.equal(loadPending(f.storage), null);
});

test("closing the view stops polling", async () => {
  const f = await saved();
  await f.settle(f.calls.generate[0], { jobId: "j1", status: "queued", retryAfter: 0 });
  assert.ok(f.timers.pending() > 0);
  f.handle.destroy();
  assert.equal(f.timers.pending(), 0);
  await f.timers.advance(60_000);
  assert.equal(f.calls.job.length, 0);
});

test("start over clears the design and shows the form", async () => {
  const f = await mount({ storage: memoryStorage([stored({ jobId: "j1" })]) });
  await f.settle(f.calls.design[0], design("preview_ready"));
  await f.click("start-over");
  assert.equal(f.storage.map.get(DESIGN_KEY), undefined);
  assert.ok(f.$("design-form"));
});

test("a generate refusal that cannot be retried ends in a message and start over", async () => {
  const f = await mount({ storage: memoryStorage([stored()]) });
  await f.settle(f.calls.design[0], design("draft"));
  await f.click("generate");
  await f.settle(f.calls.generate[0], server(422, "invalid_tee_colour", { reason: "disabled" }));
  assert.equal(text(f, "progress-status"), copy.genUnavailable);
  assert.ok(f.$("start-over"));
  assert.equal(f.timers.pending(), 0);
});

test("a save that finishes after its form closed leaves no pending save to replay", async () => {
  const f = await filled();
  await f.submit();
  await f.settle(f.calls.upload[0], { uploadId: "u1" });
  f.handle.destroy();
  await f.settle(f.calls.create[0], { designId: "late", ownerToken: "tok" });
  assert.equal(loadPending(f.storage), null);
  assert.equal(loadDesign(f.storage), null);
});

// failedOnPhoto: a stored design whose job was refused for its photo.
async function failedOnPhoto() {
  const f = await mount({ storage: memoryStorage([stored({ jobId: "j1" })]) });
  await f.settle(f.calls.design[0], design("generation_failed"));
  await f.settle(f.calls.job[0], job("failed", { terminalReason: "provider_rejected_input" }));
  return f;
}

async function pickNewPhoto(f) {
  const input = f.$("photo-gallery");
  input.files = [{ name: "other.jpg" }];
  input.dispatch("change");
  await (await import("./harness.js")).flush();
}

test("a photo the generator refused suggests another photo first", async () => {
  const f = await failedOnPhoto();
  assert.equal(text(f, "progress-status"), copy.genFailedPhoto);
  const buttons = f.root.querySelectorAll("button").map((b) => b.id);
  assert.deepEqual(buttons.slice(0, 2), ["change-photo", "retry-generate"]);
});

test("changing the photo uploads it, replaces it on the design and generates with a new key", async () => {
  const f = await failedOnPhoto();
  await f.click("change-photo");
  assert.ok(f.$("photo-gallery"));
  await f.click("photo-send");
  assert.equal(f.$("photo-error").textContent, copy.photoMissing);
  await pickNewPhoto(f);
  await f.click("photo-send");
  await f.settle(f.calls.upload[0], { uploadId: "u2" });
  assert.deepEqual(f.calls.patch[0].body, { designId: "d1", ownerToken: "tok", uploadId: "u2" });
  await f.settle(f.calls.patch[0], design("draft"));
  assert.equal(f.calls.generate.length, 1);
  assert.equal(f.calls.generate[0].body.key, "key-1");
});

test("a refused upload while changing the photo stays on the picker with the error", async () => {
  const f = await failedOnPhoto();
  await f.click("change-photo");
  await pickNewPhoto(f);
  await f.click("photo-send");
  await f.settle(f.calls.upload[0], server(415, "unsupported_media_type"));
  assert.equal(f.$("photo-error").textContent, copy.photoUnsupported);
  assert.equal(f.calls.patch.length, 0);
  assert.ok(!f.$("photo-send").disabled);
});

test("a refused photo replacement says so and lets the customer try again", async () => {
  const f = await failedOnPhoto();
  await f.click("change-photo");
  await pickNewPhoto(f);
  await f.click("photo-send");
  await f.settle(f.calls.upload[0], { uploadId: "u2" });
  await f.settle(f.calls.patch[0], server(409, "conflict"));
  assert.equal(text(f, "photo-status"), copy.saveFailed);
  assert.equal(f.calls.generate.length, 0);
  await f.click("photo-send");
  assert.equal(f.calls.upload.length, 1, "the uploaded photo is reused");
  assert.equal(f.calls.patch.length, 2);
});

test("cancelling the photo change goes back to the design's state", async () => {
  const f = await failedOnPhoto();
  await f.click("change-photo");
  await f.click("photo-cancel");
  assert.equal(f.calls.design.length, 2);
  await f.settle(f.calls.design[1], design("generation_failed"));
  await f.settle(f.calls.job[1], job("failed", { terminalReason: "provider_rejected_input" }));
  assert.equal(text(f, "progress-status"), copy.genFailedPhoto);
});

// failStart answers the n-th start with err.
const failStarts = async (f, n, err = () => server(503, "unavailable")) => {
  for (let i = 0; i < n; i++) {
    await f.settle(f.calls.generate.at(-1), err());
    if (i < n - 1) await f.timers.advance(10_000);
  }
};

test("a server error says so, and after a few in a row offers a way out that keeps its focus", async () => {
  const f = await saved();
  await failStarts(f, 2);
  assert.equal(f.$("start-over"), null, "a way out after only two failures");
  assert.equal(text(f, "progress-status"), copy.genServerTrouble);
  await f.timers.advance(10_000);
  await failStarts(f, 1);
  const leave = f.$("start-over");
  assert.ok(leave, "no way out after three failures in a row");
  leave.focus();
  await f.timers.advance(10_000);
  assert.equal(f.calls.generate.length, 4);
  assert.equal(f.$("start-over"), leave, "the retry rebuilt the button and dropped focus");
  assert.equal(f.calls.generate[3].body.key, "key-1", "the retry changed the key");
});

test("an answer after a run of failures clears the trouble", async () => {
  const f = await saved();
  await f.settle(f.calls.generate[0], { jobId: "j1", status: "queued", retryAfter: 0 });
  for (let i = 0; i < 3; i++) {
    await f.timers.advance(10_000);
    await f.settle(f.calls.job.at(-1), new ApiError("network", "x"));
  }
  assert.ok(f.$("start-over"));
  assert.equal(text(f, "progress-status"), copy.genOffline);
  await f.timers.advance(10_000);
  await f.settle(f.calls.job.at(-1), job("running"));
  assert.equal(f.$("start-over"), null, "the way out stayed on a healthy job");
  assert.equal(text(f, "progress-status"), copy.genCreating);
});

test("server errors that never clear stop at a view that keeps the design", async () => {
  const f = await saved();
  await failStarts(f, 8);
  assert.equal(text(f, "progress-heading"), copy.genStuckHeading);
  assert.equal(text(f, "progress-status"), copy.genStuck);
  assert.equal(f.timers.pending(), 0, "still retrying past the ceiling");
  assert.equal(loadDesign(f.storage).designId, "d1");
  assert.ok(f.$("start-over"));
  await f.click("retry-generate");
  assert.equal(f.calls.generate.length, 9);
  assert.equal(f.calls.generate[8].body.key, "key-1");
});

test("a fault in the page is not retried: it logs and keeps the design", async () => {
  const errors = [];
  const orig = console.error;
  console.error = (...a) => errors.push(a);
  try {
    const f = await saved();
    await f.settle(f.calls.generate[0], new TypeError("boom"));
    assert.equal(f.timers.pending(), 0, "a bug is retried");
    assert.equal(text(f, "progress-heading"), copy.genStuckHeading);
    assert.equal(errors.length, 1);
    assert.equal(loadDesign(f.storage).designId, "d1");
  } finally {
    console.error = orig;
  }
});

test("an unreadable answer while polling is tried again, not a dead end", async () => {
  const f = await saved();
  await f.settle(f.calls.generate[0], { jobId: "j1", status: "queued", retryAfter: 0 });
  await f.timers.advance(10_000);
  await f.settle(f.calls.job[0], new ApiError("server", "unexpected body", undefined, { status: 200 }));
  assert.ok(f.timers.pending() > 0);
  assert.equal(text(f, "progress-heading"), copy.genHeading);
});

test("a stored key the server knows for other inputs reads the design again instead of starting", async () => {
  // The photo changed, then a reload came before the new start: the old key names the old job.
  const f = await mount({ storage: memoryStorage([stored({ generateKey: "key-0" })]) });
  await f.settle(f.calls.design[0], design("draft"));
  await f.settle(f.calls.generate[0], server(409, "conflict", { jobId: "j-old" }));
  assert.equal(f.calls.design.length, 2, "did not read the design again");
  await f.settle(f.calls.design[1], design("draft"));
  assert.equal(f.calls.generate.length, 1, "started an attempt nobody asked for");
  assert.ok(f.$("generate"));
  assert.equal(loadDesign(f.storage).generateKey, "");
  await f.timers.advance(10_000);
  assert.equal(f.calls.job.length, 0, "polled the old job");
});

test("a conflict on a design generating under another job asks the server which job runs", async () => {
  // The job the conflict names is the stale key's old one, not necessarily the running one.
  const f = await mount({ storage: memoryStorage([stored({ generateKey: "key-0" })]) });
  await f.settle(f.calls.design[0], design("draft"));
  await f.settle(f.calls.generate[0], server(409, "conflict", { jobId: "j-old" }));
  await f.settle(f.calls.design[1], design("generating"));
  assert.equal(f.calls.job.length, 0, "polled the job the conflict named");
  assert.equal(f.calls.generate[1].body.key, "key-1");
  await f.settle(f.calls.generate[1], server(409, "invalid_transition", { jobId: "j8" }));
  await f.timers.advance(1000);
  assert.deepEqual(f.calls.job.map((c) => c.body.jobId), ["j8"]);
});

test("a 409 that names no job reads the design once, then stops without dropping it", async () => {
  const f = await mount({ storage: memoryStorage([stored()]) });
  await f.settle(f.calls.design[0], design("generating"));
  await f.settle(f.calls.generate[0], server(409, "invalid_transition"));
  await f.settle(f.calls.design[1], design("generating"));
  await f.settle(f.calls.generate[1], server(409, "invalid_transition"));
  assert.equal(f.calls.design.length, 2, "looped on the design");
  assert.equal(text(f, "progress-heading"), copy.genStuckHeading);
  assert.equal(loadDesign(f.storage).designId, "d1");
});

test("a photo change waits out the cooldown before it starts", async () => {
  const f = await failedOnPhoto();
  await f.click("change-photo");
  await pickNewPhoto(f);
  await f.click("photo-send");
  await f.settle(f.calls.upload[0], { uploadId: "u2" });
  await f.settle(f.calls.patch[0], design("draft", { retryAfter: 5 }));
  assert.equal(f.calls.generate.length, 0, "started inside the cooldown");
  assert.equal(text(f, "progress-status"), copy.genCooldown);
  await f.timers.advance(5000);
  assert.equal(f.calls.generate.length, 1);
});

test("the countdown follows the clock in a throttled tab", async () => {
  const f = await mount({ storage: memoryStorage([stored({ jobId: "j1" })]) });
  await f.settle(f.calls.design[0], design("generation_failed", { retryAfter: 30 }));
  await f.settle(f.calls.job[0], job("failed", { terminalReason: "provider_error" }));
  f.timers.jump(29_000);
  await f.timers.advance(1);
  assert.equal(text(f, "retry-generate"), copy.genRetryIn.replace("{s}", "1"));
  await f.timers.advance(1000);
  assert.ok(!f.$("retry-generate").disabled);
});

test("the photo upload locks the page, and a picker closed meanwhile replaces nothing", async () => {
  const f = await failedOnPhoto();
  await f.click("change-photo");
  await pickNewPhoto(f);
  await f.click("photo-send");
  assert.equal(f.busy.at(-1), true, "page not locked during the upload");
  f.handle.destroy();
  await f.settle(f.calls.upload[0], { uploadId: "u2" });
  assert.equal(f.calls.patch.length, 0, "replaced the photo after the view closed");
  assert.equal(f.busy.at(-1), false, "page left locked");
});

// polling: a saved design whose job j1 is being polled.
async function polling() {
  const f = await saved();
  await f.settle(f.calls.generate[0], { jobId: "j1", status: "queued", retryAfter: 0 });
  return f;
}
const failPolls = async (f, n, err = () => server(503, "unavailable")) => {
  for (let i = 0; i < n; i++) {
    await f.timers.advance(10_000);
    await f.settle(f.calls.job.at(-1), err());
  }
};

test("retry from the stuck view on a poll switches the view and sends one request", async () => {
  const f = await polling();
  await failPolls(f, 8);
  assert.equal(text(f, "progress-heading"), copy.genStuckHeading);
  const before = f.calls.job.length;
  await f.click("retry-generate");
  assert.equal(text(f, "progress-heading"), copy.genHeading, "the stuck view stayed up");
  assert.equal(f.$("retry-generate"), null, "the button can be pressed again");
  assert.equal(f.calls.job.length, before + 1);
  assert.equal(f.calls.job.at(-1).body.jobId, "j1");
});

test("retry from the stuck view after the final design read switches the view", async () => {
  const f = await polling();
  await f.timers.advance(10_000);
  await f.settle(f.calls.job[0], job("succeeded"));
  for (let i = 0; i < 8; i++) {
    await f.settle(f.calls.design.at(-1), server(503, "unavailable"));
    if (i < 7) await f.timers.advance(10_000);
  }
  assert.equal(text(f, "progress-heading"), copy.genStuckHeading);
  await f.click("retry-generate");
  assert.equal(text(f, "progress-heading"), copy.genHeading);
  assert.equal(f.$("retry-generate"), null);
});

test("a refusal after failed requests clears the trouble text", async () => {
  const f = await saved();
  await failStarts(f, 2);
  await f.timers.advance(10_000);
  await f.settle(f.calls.generate[2], server(409, "invalid_transition", { jobId: "j9" }));
  assert.equal(text(f, "progress-status"), copy.genQueued);
});

test("stuck while offline carries on by itself once the connection is back", async () => {
  const listeners = {};
  const origAdd = globalThis.addEventListener;
  const origRemove = globalThis.removeEventListener;
  globalThis.addEventListener = (type, fn) => {
    listeners[type] = fn;
  };
  globalThis.removeEventListener = (type, fn) => {
    if (listeners[type] === fn) delete listeners[type];
  };
  try {
    const f = await polling();
    await failPolls(f, 8, () => new ApiError("network", "x"));
    assert.equal(text(f, "progress-heading"), copy.genStuckHeading);
    assert.ok(listeners.online, "does not listen for the connection");
    const before = f.calls.job.length;
    listeners.online();
    assert.equal(f.calls.job.length, before + 1);
    assert.equal(f.calls.job.at(-1).body.jobId, "j1");
    assert.equal(listeners.online, undefined, "the listener stayed");
  } finally {
    globalThis.addEventListener = origAdd;
    globalThis.removeEventListener = origRemove;
  }
});

test("the wait after a photo change counts down and keeps a way out", async () => {
  const f = await failedOnPhoto();
  await f.click("change-photo");
  await pickNewPhoto(f);
  await f.click("photo-send");
  await f.settle(f.calls.upload[0], { uploadId: "u2" });
  await f.settle(f.calls.patch[0], design("draft", { retryAfter: 5 }));
  assert.equal(text(f, "progress-hint"), copy.genStartIn.replace("{s}", "5"));
  assert.ok(f.$("start-over"));
  await f.timers.advance(2000);
  assert.equal(text(f, "progress-hint"), copy.genStartIn.replace("{s}", "3"));
  await f.timers.advance(3000);
  assert.equal(f.calls.generate.length, 1);
});

test("a failed job on a design that is generating again follows the design", async () => {
  const f = await polling();
  await f.timers.advance(10_000);
  await f.settle(f.calls.job[0], job("failed", { terminalReason: "provider_error" }));
  await f.settle(f.calls.design[0], design("generating"));
  assert.notEqual(text(f, "progress-heading"), copy.genFailedHeading, "showed the old job's failure");
  // Ask the server which job runs: a new key gets invalid_transition naming it.
  await f.settle(f.calls.design[1], design("generating"));
  assert.equal(f.calls.generate.length, 2, "did not ask which job runs");
  assert.equal(f.calls.generate[1].body.key, "key-2");
  await f.settle(f.calls.generate[1], server(409, "invalid_transition", { jobId: "j8" }));
  await f.timers.advance(10_000);
  await f.settle(f.calls.job.at(-1), job("succeeded"));
  await f.settle(f.calls.design.at(-1), design("preview_ready"));
  assert.deepEqual(f.calls.job.map((c) => c.body.jobId), ["j1", "j8"], "read the finished job again");
  assert.equal(text(f, "progress-heading"), copy.genReadyHeading);
});

test("an answer after a network blip forgets it was offline", async () => {
  const listeners = {};
  const origAdd = globalThis.addEventListener;
  const origRemove = globalThis.removeEventListener;
  globalThis.addEventListener = (type, fn) => {
    listeners[type] = fn;
  };
  globalThis.removeEventListener = (type, fn) => {
    if (listeners[type] === fn) delete listeners[type];
  };
  try {
    const f = await mount({ storage: memoryStorage([stored()]) });
    await f.settle(f.calls.design[0], new ApiError("network", "x"));
    await f.timers.advance(10_000);
    await f.settle(f.calls.design[1], design("generating"));
    await f.settle(f.calls.generate[0], server(409, "invalid_transition"));
    await f.settle(f.calls.design[2], design("generating"));
    await f.settle(f.calls.generate[1], server(409, "invalid_transition"));
    assert.equal(text(f, "progress-heading"), copy.genStuckHeading);
    assert.equal(listeners.online, undefined, "waits for a connection it never lost");
  } finally {
    globalThis.addEventListener = origAdd;
    globalThis.removeEventListener = origRemove;
  }
});
