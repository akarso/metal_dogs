import { test } from "node:test";
import assert from "node:assert/strict";
import { jobPhase, failureOutcome, nextPollDelay, SLOW_AFTER_MS } from "../js/generation.js";

test("jobPhase maps every job status", () => {
  const rows = [
    ["queued", "queued"],
    ["running", "creating"],
    ["validating", "checking"],
    ["succeeded", "succeeded"],
    ["failed", "failed"],
    ["cancelled", "failed"],
    ["something_new", "queued"], // unknown and active-looking: keep waiting, the next poll decides
  ];
  for (const [status, phase] of rows) assert.equal(jobPhase({ status }), phase, status);
});

test("failureOutcome words each terminal reason and offers what can work", () => {
  const design = { attemptsRemaining: 2 };
  const rows = [
    ["provider_rejected_input", "genFailedPhoto", true, true],
    ["validation_failed", "genFailedArtwork", true, false],
    ["provider_timeout", "genFailed", true, false],
    ["provider_rate_limited", "genFailed", true, false],
    ["provider_error", "genFailed", true, false],
    ["storage_error", "genFailed", true, false],
    ["provider_result_lost", "genFailed", true, false],
    ["attempts_exhausted", "genFailed", true, false],
    ["cost_cap_reached", "genPaused", false, false],
    ["cancelled", "genFailed", true, false],
    ["", "genFailed", true, false],
    ["constructor", "genFailed", true, false],
  ];
  for (const [terminalReason, messageKey, canRetry, suggestPhoto] of rows) {
    assert.deepEqual(failureOutcome({ terminalReason }, design), { messageKey, canRetry, suggestPhoto, noAttempts: false }, terminalReason);
  }
});

test("failureOutcome with no attempts left offers no retry", () => {
  assert.deepEqual(failureOutcome({ terminalReason: "provider_rejected_input" }, { attemptsRemaining: 0 }), {
    messageKey: "genFailedPhoto",
    canRetry: false,
    suggestPhoto: true,
    noAttempts: true,
  });
});

test("nextPollDelay backs off 1, 2, 4, 8 s, capped at 10 s, with ±20 % jitter", () => {
  const mid = () => 0.5; // jitter factor 1.0
  assert.deepEqual([0, 1, 2, 3, 4, 9].map((attempt) => nextPollDelay({ attempt, random: mid })), [1000, 2000, 4000, 8000, 10000, 10000]);
  assert.equal(nextPollDelay({ attempt: 2, random: () => 0 }), 3200);
  assert.equal(nextPollDelay({ attempt: 2, random: () => 0.999999 }), 4800);
});

test("nextPollDelay never polls sooner than the server's retry_after", () => {
  assert.equal(nextPollDelay({ attempt: 0, retryAfter: 5, random: () => 0 }), 5000);
  assert.equal(nextPollDelay({ attempt: 4, retryAfter: 2, random: () => 0.5 }), 10000);
  assert.equal(nextPollDelay({ attempt: 0, retryAfter: -3, random: () => 0.5 }), 1000);
});

test("the slow notice comes after 3 minutes", () => {
  assert.equal(SLOW_AFTER_MS, 180_000);
});
