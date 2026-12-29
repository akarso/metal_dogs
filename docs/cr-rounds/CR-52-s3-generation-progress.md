# CR-52: S3 generation progress and resume

- Closed: 2026-12-29
- Slices: S3
- Milestone progress: M2 → C1, C2, C3, C3b, C4, G3, S1, G2b, C8, G6, S2 and S3 done; C5 and G4 partial; S4, O1 open

## What shipped

The page now goes from the design form to a finished preview: "Utwórz podgląd" saves the design and starts generation at once. The flow ends at a "Podgląd gotowy" panel, without the picture. Showing it needs the storage host in CSP `img-src`, which belongs to S4 (user's call).

- **Start.** `POST /designs/{id}/generate` with an `Idempotency-Key` from `crypto.randomUUID()`, stored with the design *before* the request. A retry or a resume sends the same key, so it never spends a second attempt. "Spróbuj ponownie" and a changed photo mint a new key. A `409 invalid_transition` that names a `job_id` means a job is already running, and the page polls it. Any other `409` (`conflict`: the key belongs to another start, such as an older photo; or no job named) makes the page read the design again and follow its status, once; a `conflict` also drops the stored key. It never starts a new attempt on its own.
- **Progress.** The page polls `GET /generation-jobs/{id}` every `max(retry_after, backoff)`, with backoff 1, 2, 4, 8 s capped at 10 s and ±20 % jitter. The copy follows the job: queued, creating, checking. A network error keeps polling and says "Brak połączenia"; after 8 failed requests in a row the page stops at a view that keeps the design, and carries on by itself when the browser reports the connection back. After 3 minutes the page adds a slow notice. When the job is done, the page reads the design for the final state.
- **Resume on reload.** The design in `sessionStorage` now carries `jobId` and `generateKey`, and the page reads `GET /designs/{id}` on mount:
  - `generating`: polls the stored job, or starts again with the stored key, which returns the same job.
  - `draft` with a stored key: starts with that key.
  - `generation_failed`: shows the failure.
  - `preview_ready`: shows "Podgląd gotowy".
  - `404`: clears the design and shows the form with "Projekt wygasł".
- **Pending create (from C3b).** `metaldogs.pending.v1` holds the create body from just before the request until it is answered. On reload the page replays it: success opens progress; a refusal drops it and shows the form; a network error keeps it. A stored design always wins and the pending save is dropped, never replayed. So the S3 roadmap's "GET before replaying" case does not arise.
- **Failures** are worded by `terminal_reason`:
  - the photo was rejected → "Zmień zdjęcie" first;
  - the artwork failed its checks → try again;
  - provider or storage trouble → try again;
  - `cost_cap_reached` → paused, no retry now.
  - "Spróbuj ponownie" shows attempts left and counts down a cooldown (`retry_after`, or a `429 cooldown`). `limit_reached` and no attempts left offer only "Zacznij od nowa": the budget is per design, so a new photo would not help.
- **Change photo**: pick, prepare and upload with the S2 code (the template choice is locked meanwhile), then `PATCH upload_id`, which puts the design back to `draft`, then generate with a new key once the cooldown the `PATCH` returns has passed. The attempt budget is per design, so a new photo does not reset it.

**Rulings (builder calls):** listed in the [design](../superpowers/specs/2026-12-29-s3-generation-progress-design.md#decisions). The one that bends the roadmap: the "E2E failure path with fake provider forced to fail" answers one job poll with a failed job through DevTools (`Fetch.fulfillRequest`). It adds no failure switch to production code. Cost if wrong: the smoke checks the page's handling of a failed job, not that the worker writes one; the worker side is covered by C4's tests.

## Final review

Fresh reviewer, 2026-12-29. All five review-focus cases hold against the real server (reload mid-job, stored design over pending, `404`, polling after destroy, cooldown and limit). Fixed, each with a test that failed first:

- **No way out of a server error that never clears** (Important). Every `5xx` was retried with backoff and the working view had no buttons; with generation not configured (`503 unavailable`) or a broken row the customer watched "Zaczynamy…" for good. Retries go on, and after the first failed request the view keeps "Zacznij od nowa" (`a server error that keeps coming retries but offers start over`).
- **A stale key read as a running job** (Important). After a photo change and a reload before the new start, the stored key got `409 conflict` naming the old failed job; the page polled it and showed the old failure for the new photo. Only `invalid_transition` with a `job_id` is polled now (the first fix, a new key on `conflict`, was replaced in the PR review below).

Deferred (minor):

- The change-photo upload did not lock the template choice (fixed in the PR review).
- A start refused with `429 cooldown` after a failure has already cleared the stored `jobId`, so a reload then shows the general failure copy instead of the job's reason.
- A `404` on the photo `PATCH` (design expired) shows "Nie udało się zapisać" in the picker; "Anuluj" then finds the expiry.

Declined to judge, by the reviewer and kept as is: other statuses (`approved`, `ordered`) show "Podgląd gotowy" (S4/S5); the slow notice counts from each `poll()`, so again after a reload; a pending save for another template replays over a stored design (the customer's latest intent); a pending replay that gets `5xx` or `429` is dropped (spec: any refusal drops it); a job stuck in `running` is polled until the server's reaper ends it.

## PR review (2026-12-29)

No blockers. Fixed, each with a test that failed first:

- **Focus lost on every poll.** The new way out was a new button on each retry and poll. Now there is one "Zacznij od nowa" node, the buttons are only replaced when they change, and the heading, status and hint are written only when their text changes, so a screen reader does not hear them again.
- **A way out on one dropped poll, kept for good, and silent.** A count of failed requests in a row replaces the flag, and any answer resets it. The status says "Brak połączenia" or "Mamy kłopot po naszej stronie" from the first failure. "Zacznij od nowa" appears after 3 in a row. After 8 (about a minute) the page stops with "Nie udało się dokończyć": the design is kept, and "Spróbuj ponownie" or a reload carries on.
- **Errors classed the wrong way.** A `2xx` with an unreadable body (a proxy page) is retried, not a dead end. A fault in the page (not an `ApiError`) is logged with `console.error` and stops at the same view, instead of being retried for ever.
- **`conflict` guessed as a stale key.** The server uses `conflict` for several cases: a key reused with other inputs, an active job under another key, a lost write. Now any `409` without a pollable job reads the design once and follows its status. If the same answer comes back again, the page stops at the view that keeps the design. A stale key after a photo change now ends at "Utwórz podgląd" and spends no attempt without a click. A distinct server code for a reused key would be cleaner; it is outside S3.
- **Photo change ran into the cooldown.** `PATCH` returns the design's `retry_after`; the page waits it out ("Chwila przerwy…") before the new start.
- **Countdown drift.** The countdown runs from a deadline on the injected clock, not from chained 1 s timers. A throttled tab enables the button on time.
- **Change-photo upload** now locks the template choice like the S2 form (`onBusy`), and sends no `PATCH` once the view is gone.
- `LIST_TIMEOUT_MS` is renamed `REQUEST_TIMEOUT_MS`, since it times every request.

The test counts differ by run command: `node --test` in `storefront/` also loads `test/harness.js` and `test/fakedom.js` and counts each as a test. `node --test test/*.test.js` does not.

Deferred (minor): `form.js` is about 600 lines, and `changePhotoInto` repeats the prepare and upload code from `renderForm`. A shared photo-send helper is a refactor for S4, which touches the same panel. `memorySaved` lives in the module, shared by every `mountForm`: the page has one form at a time and `clear()` resets it.

Second PR review (2026-12-29): no blockers. Fixed, each with a test that failed first:

- **"Spróbuj ponownie" on the stuck view** switched nothing on the poll and final-read paths, and each press sent another request. Pressing it now shows the working view at once, which removes the button.
- **A refusal is an answer.** A `4xx` from start (other than the limiter's code-less `429`) resets the failure count, so "Mamy kłopot…" does not hang on after a `409` that names the job.
- **Offline no longer stops for good.** Stuck after network failures, the page listens for the browser's `online` event and carries on once; the listener is removed when the view goes.
- **The wait after a photo change** counts down ("Zaczniemy za {s} s.") from the same deadline as "Spróbuj ponownie", with "Zacznij od nowa" kept.
- **A `conflict` no longer stores the job it names**: it may be the stale key's old job. A design still `generating` then asks with a new key, which gets `invalid_transition` naming the running job.
- **A job's end on a design generating again** (another tab started one) re-reads the design instead of showing that job's failure (corrected in the third round: the first version looped).

Third PR review (2026-12-29): no blockers. Fixed, each with a test that failed first:

- **The "generating again" guard looped.** `finish` re-read the design but kept the finished job's id, so the page polled that job, read `generating`, and went round about once a second. When the other job ended, it showed the old failure. Now `finish` drops the job id and key and re-reads the design once (`rechecked`). A new key gets `invalid_transition` naming the running job, the page polls that, and it ends on that job's outcome. The test follows the whole sequence to "Podgląd gotowy".
- **A stale `offline` flag.** Any answer now resets it, so a stuck view after a `409` does not wait for an `online` event when the connection was never lost.

Deferred (minor):

- Carrying on by itself needs the browser to fire `online`. A stalled server that times out, or a phone that reports itself online without signal, counts as offline but never fires it, so the stuck view waits for a click. Slow fixed-pace polling after network failures, or softer slow-notice copy, fits S4.
- After a stale-key `conflict` (or the guard above) on a `generating` design, the page asks with a new key. If the running job ends during that one request, the new key starts a second job. The window is one round trip; a server code naming the running job without a key would close it.

## Verification

| Item | Result |
| --- | --- |
| Page | `node --test`, run by `go test ./storefront/`:<br>- phases, failure outcomes and poll delay (pure);<br>- API calls send Bearer and `Idempotency-Key`, and read `retry_after` from JSON or the header;<br>- storage keeps the job and the key, and old entries still load;<br>- progress view on a fake DOM with fake timers covers the phases, the slow notice, offline, a same-key retry, a new key after a failure, the cooldown countdown, server cooldown and limit, resume of a job, resume with a stored key and a `409` `job_id`, ready after reload, `404`, pending replay, refusal and offline, stored design over pending, destroy stops polling, start over, and the change-photo paths |
| Page smoke | 2026-12-29 against `./app dev` (fake provider, embedded worker), and again after the final-review fixes and each PR-review round:<br>- the first job poll is cut and the page reloaded; it reaches "Podgląd gotowy" with `generation_attempts_remaining` unchanged across the reload;<br>- the second save's create answer is lost once;<br>- one job poll answered as `failed` / `validation_failed` shows "Grafika nie wyszła" and "Spróbuj ponownie" |

## Notes

- The ready panel says the preview is ready but does not show it (S4).
- Rate limit (O4 gate, CR-50): polling adds about one request per second or two per open tab, on the same per-IP limiter.
