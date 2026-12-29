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

test("a stored key the server knows for other inputs starts with a new key, not the old job", async () => {
  // The photo changed, then a reload came before the new start: the old key names the old job.
  const f = await mount({ storage: memoryStorage([stored({ generateKey: "key-0" })]) });
  await f.settle(f.calls.design[0], design("draft"));
  await f.settle(f.calls.generate[0], server(409, "conflict", { jobId: "j-old" }));
  assert.equal(f.calls.generate.length, 2, "did not start again");
  assert.equal(f.calls.generate[1].body.key, "key-1");
  assert.equal(loadDesign(f.storage).generateKey, "key-1");
  await f.settle(f.calls.generate[1], server(409, "invalid_transition", { jobId: "j8" }));
  await f.timers.advance(1000);
  assert.deepEqual(f.calls.job.map((c) => c.body.jobId), ["j8"], "polled the old job");
});

test("a server error that keeps coming retries but offers start over", async () => {
  const f = await saved();
  await f.settle(f.calls.generate[0], server(503, "unavailable"));
  assert.ok(f.$("start-over"), "no way out while the server keeps failing");
  assert.ok(f.timers.pending() > 0, "stopped retrying");
  await f.timers.advance(10_000);
  assert.equal(f.calls.generate[1].body.key, "key-1", "retry changed the key");
  assert.ok(f.$("start-over"), "the way out went away on the retry");
});
