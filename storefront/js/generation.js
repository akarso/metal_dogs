// Pure decisions for generation progress (S3): which phase a job is in, what a failure means for
// the customer, and when to poll next. No DOM, no timers, no network.

// After this long the progress copy adds "Trwa dłużej niż zwykle"; polling continues.
export const SLOW_AFTER_MS = 180_000;

const phases = { queued: "queued", running: "creating", validating: "checking", succeeded: "succeeded", failed: "failed", cancelled: "failed" };

// jobPhase: an unknown status counts as still queued, so the next poll decides.
export function jobPhase(job) {
  const s = job?.status;
  return typeof s === "string" && Object.hasOwn(phases, s) ? phases[s] : "queued";
}

const reasonKeys = {
  provider_rejected_input: "genFailedPhoto",
  validation_failed: "genFailedArtwork",
  cost_cap_reached: "genPaused",
};

// failureOutcome: the message for a failed job and the actions that can work. A rejected photo
// suggests another photo first; a reached cost cap allows no retry now; no attempts left allows
// none at all.
export function failureOutcome(job, design) {
  const reason = job?.terminalReason;
  const messageKey = typeof reason === "string" && Object.hasOwn(reasonKeys, reason) ? reasonKeys[reason] : "genFailed";
  const noAttempts = !(design?.attemptsRemaining > 0);
  return {
    messageKey,
    canRetry: !noAttempts && messageKey !== "genPaused",
    suggestPhoto: messageKey === "genFailedPhoto",
    noAttempts,
  };
}

const BASE_MS = 1000;
const CAP_MS = 10_000;

// nextPollDelay: exponential backoff from 1 s, capped at 10 s, with ±20 % jitter, never sooner
// than the server's retry_after (seconds).
export function nextPollDelay({ attempt, retryAfter = 0, random = Math.random }) {
  const backoff = Math.min(BASE_MS * 2 ** Math.max(0, attempt), CAP_MS);
  const jittered = Math.round(backoff * (0.8 + 0.4 * random()));
  const floor = retryAfter > 0 ? retryAfter * 1000 : 0;
  return Math.max(floor, Math.min(jittered, CAP_MS));
}
