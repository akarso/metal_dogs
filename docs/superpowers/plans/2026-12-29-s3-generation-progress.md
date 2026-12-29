# S3 generation progress and resume Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** After saving, the page starts generation, shows progress, resumes after a reload, and turns failures into actions, ending at "Podgląd gotowy".

**Architecture:** Pure decisions in `js/generation.js`; API calls in `js/api.js`; storage in `js/state.js`; DOM in `js/progress.js`, mounted by `form.js` in place of the saved panel. Timers and API are injected so the fake-DOM tests drive everything.

**Tech Stack:** Vanilla ES modules, Node built-in test runner, the fake DOM from S2, CDP smoke.

**Spec:** `docs/superpowers/specs/2026-12-29-s3-generation-progress-design.md`

## Global Constraints

- No npm; textContent only; every string in `copy.pl.js`; CSP unchanged (`img-src 'self' data:`).
- Bearer token only in `Authorization`, never in a URL; never logged.
- Idempotency key stored before the generate request; reused on retry and resume.
- Poll delay `max(retry_after, backoff)`, backoff 1/2/4/8 s cap 10 s, ±20 % jitter.
- Checks: node tests via `go test ./storefront/`; `unit.sh`; docs checks; smoke against `./app dev`.

## Review Focus

- A reload while the job is queued/running resumes the same job, never a second attempt.
- A stored design and a pending save both present → the pending one is dropped, not replayed.
- `404` on design or job (expired) → storage cleared, form shown with a message, no loop.
- Polling stops when the view is destroyed (start over, template change) — no timer keeps firing.
- `429 cooldown` / `retry_after > 0` disables "Spróbuj ponownie" until it passes; `limit_reached` hides it.

---

### Task 1: Pure decisions — `js/generation.js`
`jobPhase(job) → "queued"|"creating"|"checking"|"succeeded"|"failed"`; `failureOutcome(job, design) → {messageKey, canRetry, suggestPhoto}`; `nextPollDelay({attempt, retryAfter, random}) → ms`. Tests: every status and terminal reason; backoff sequence, cap, jitter bounds, retry_after floor.

### Task 2: API — `js/api.js`
`startGeneration({designId, ownerToken, key})` → `{jobId, status, retryAfter}` (202); `getJob({jobId, ownerToken})` → `{status, terminalReason, errorCode, retryAfter}`; `getDesign({designId, ownerToken})` → `{status, attemptsRemaining, retryAfter}`; `patchDesignPhoto({designId, ownerToken, uploadId})`. `ApiError` regains `retryAfter` (JSON `retry_after`, else `Retry-After`) and gains `jobId`. Tests with fake fetch: headers, paths, no token in URL, error fields.

### Task 3: Storage — `js/state.js`
Design entry gains optional `jobId`, `generateKey`; `updateDesign(storage, patch)`. `PENDING_KEY = "metaldogs.pending.v1"`: `loadPending`, `savePending`, `clearPending`. Tests: old entries load; malformed ignored; throwing storage.

### Task 4: Progress view and resume — `js/progress.js`, `form.js`
Save → pending → create → design stored → generate → poll → ready/failed. Resume on mount per the spec. Fake-DOM tests with injected timers for: progress copy per phase; success; failure copy and actions; retry with new key; cooldown countdown; limit reached; network error keeps polling; resume of a job; pending replay; stored design beats pending; 404 clears; destroy stops polling.

### Task 5: Change photo
Failure view "Zmień zdjęcie": pick → prepare → upload → `PATCH upload_id` → generate with new key. Tests: happy path; upload error; PATCH error.

### Task 6: Smoke and docs
Smoke: save → wait for "Podgląd gotowy" (fake provider); reload mid-generation resumes; one job poll fulfilled as failed shows the failure and "Spróbuj ponownie". Docs: storefront README, ROADMAP S3, CR-52, runbook if needed.
