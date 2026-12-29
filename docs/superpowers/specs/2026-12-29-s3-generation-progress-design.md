# S3: generation progress and resume

Follows S2 (CR-50) and C3b (CR-51). S4 shows the picture and approval.

## Intent

After saving a design the customer wants to see their dog as metal artwork. Generation takes seconds to a minute and runs as a job (C4). S3 makes that wait clear, survives a reload or a backgrounded phone tab, and turns a failure into something the customer can act on. It ends at "Podgląd gotowy": showing the picture needs a CSP change for the storage host and belongs to S4 (user's choice, option 1).

## Goals

- Saving starts generation; the page shows the job's progress (queued, creating, checking).
- Polling backs off with jitter and follows the server's `retry_after`.
- A reload resumes: a stored design with a job polls that job; a lost save answer is replayed from `sessionStorage` (C3b follow-up).
- A failed generation says what happened and offers what can work: try again (attempts left, after the cooldown), change the photo, start over.
- Success shows "Podgląd gotowy" with the attempts left; S4 replaces it with the picture.

## Non-goals

- Showing the artwork or the mockup (S4; CSP `img-src` change).
- Approve, regenerate from a ready preview, size, cart (S4, S5).
- A server change, a forced-failure switch in the fake provider.

## Anti-goals

- A retried or resumed start that spends a second attempt.
- Polling that hammers the server (rate limit is per IP, O4).
- A resume that replays a save over a design that moved on (CR-51 review).
- A spinner with no way out: every failure ends in a message and an action.

## Approaches

1. **One pure state module plus a view** (picked). `js/generation.js` holds the decisions with no DOM and no timers: phase from a job, outcome of a failure, next poll delay. `js/progress.js` renders and drives them with injected timers and API. Testable like `texts.js`/`errors.js`; the view stays thin.
2. Poll inside `form.js`: one file, but `form.js` is already 400 lines and the save/upload logic would mix with polling.
3. A generic retry/poll helper in `api.js`: reusable, but premature (one caller) and hides the per-status copy.

## Decisions

From the user: S3 ends without the picture (option 1).

Builder calls (marked as mine):

- **Saving starts generation.** The save button becomes "Utwórz podgląd"; after the create, the page calls generate at once. A design saved earlier without a job (S2 tabs, or a start that failed) shows "Utwórz podgląd" on the saved panel. *(Mine: one click from form to preview.)*
- **Idempotency.** A start uses an `Idempotency-Key` from `crypto.randomUUID()`, stored with the design *before* the request; a retry or a resume reuses it, so it never spends a second attempt. A new attempt (try again, after a photo change) mints a new key.
- **Storage.** `metaldogs.design.v1` gains optional `jobId` and `generateKey` (old entries still load). New `metaldogs.pending.v1` holds `{templateId, uploadId, ownerToken, texts, teeColour}` from just before a create until it succeeds or is refused. A stored design always wins over a pending save: the pending one is dropped, never replayed.
- **Resume on mount**, for the chosen template: (1) a stored design: `GET` it; `generating` with a stored job → poll; `generating` without one → generate with the stored key (returns the job) or, if that is gone, the `409` `job_id`; `generation_failed` / `preview_ready` / `draft` → that view; `404` → clear it, show the form with "Projekt wygasł". (2) Else a pending save: replay the create silently; success → store and generate; any refusal → drop it and show the form. (3) Else the form.
- **Polling.** `GET /generation-jobs/{id}` every `max(retry_after, backoff)` seconds; backoff 1, 2, 4, 8 s capped at 10 s, ±20 % jitter; a network error keeps polling with backoff and says "Brak połączenia — próbujemy dalej". After 3 minutes the copy adds "Trwa dłużej niż zwykle" and polling continues. Terminal `succeeded` → `GET` the design, `preview_ready` → ready view. Polling stops when the view is destroyed.
- **Failure copy by `terminal_reason`.** `provider_rejected_input` → photo problem: "Zmień zdjęcie" first. `validation_failed` → "Grafika nie wyszła" (try again). `provider_timeout` / `provider_rate_limited` / `provider_error` / `storage_error` / `provider_result_lost` / `attempts_exhausted` → "Nie udało się utworzyć grafiki" (try again). `cost_cap_reached` → "Generowanie jest chwilowo wyłączone" (no retry now). Unknown → general message.
- **Actions.** Try again: shown while `generation_attempts_remaining > 0`; disabled with a countdown while `retry_after > 0`; a `429 cooldown` waits its `retry_after`; `429 limit_reached` → no more tries. Change photo: picks, prepares and uploads a photo (S2 code), `PATCH upload_id` (design back to `draft`), then generates with a new key; the budget is per design, so it still needs attempts left. Start over: clears design and pending, back to the form.
- **E2E failure path** without server change: the smoke answers one job poll with a failed job through DevTools (`Fetch.fulfillRequest`). *(Mine: no test switch in production code.)*

## Left to the builder

Exact Polish copy (in `copy.pl.js`), element ids, how `form.js` hands over to the progress view, test names.
