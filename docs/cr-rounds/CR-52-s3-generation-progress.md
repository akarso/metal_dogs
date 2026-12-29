# CR-52: S3 generation progress and resume

- Closed: 2026-12-29
- Slices: S3
- Milestone progress: M2 → C1, C2, C3, C3b, C4, G3, S1, G2b, C8, G6, S2 and S3 done; C5 and G4 partial; S4, O1 open

## What shipped

The page now goes from the design form to a finished preview: "Utwórz podgląd" saves the design and starts generation at once. The flow ends at a "Podgląd gotowy" panel, without the picture. Showing it needs the storage host in CSP `img-src`, which belongs to S4 (user's call).

- **Start.** `POST /designs/{id}/generate` with an `Idempotency-Key` from `crypto.randomUUID()`, stored with the design *before* the request. A retry or a resume sends the same key, so it never spends a second attempt. "Spróbuj ponownie" and a changed photo mint a new key. A `409` that names a `job_id` means a job is already running, and the page polls it.
- **Progress.** The page polls `GET /generation-jobs/{id}` every `max(retry_after, backoff)`, with backoff 1, 2, 4, 8 s capped at 10 s and ±20 % jitter. The copy follows the job: queued, creating, checking. A network error keeps polling and says "Brak połączenia". After 3 minutes the page adds a slow notice. When the job is done, the page reads the design for the final state.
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
  - "Spróbuj ponownie" shows attempts left and counts down a cooldown (`retry_after`, or a `429 cooldown`). `limit_reached` and no attempts left offer "Zmień zdjęcie" or start over only.
- **Change photo**: pick, prepare and upload with the S2 code, then `PATCH upload_id`, which puts the design back to `draft`, then generate with a new key. The attempt budget is per design, so a new photo does not reset it.

**Rulings (builder calls):** listed in the [design](../superpowers/specs/2026-12-29-s3-generation-progress-design.md#decisions). The one that bends the roadmap: the "E2E failure path with fake provider forced to fail" answers one job poll with a failed job through DevTools (`Fetch.fulfillRequest`). It adds no failure switch to production code. Cost if wrong: the smoke checks the page's handling of a failed job, not that the worker writes one; the worker side is covered by C4's tests.

## Final review

_Filled in after the review._

## Verification

| Item | Result |
| --- | --- |
| Page | `node --test`, run by `go test ./storefront/`:<br>- phases, failure outcomes and poll delay (pure);<br>- API calls send Bearer and `Idempotency-Key`, and read `retry_after` from JSON or the header;<br>- storage keeps the job and the key, and old entries still load;<br>- progress view on a fake DOM with fake timers covers the phases, the slow notice, offline, a same-key retry, a new key after a failure, the cooldown countdown, server cooldown and limit, resume of a job, resume with a stored key and a `409` `job_id`, ready after reload, `404`, pending replay, refusal and offline, stored design over pending, destroy stops polling, start over, and the change-photo paths |
| Page smoke | 2026-12-29 against `./app dev` (fake provider, embedded worker):<br>- the first job poll is cut and the page reloaded; it reaches "Podgląd gotowy" with `generation_attempts_remaining` unchanged across the reload;<br>- the second save's create answer is lost once;<br>- one job poll answered as `failed` / `validation_failed` shows "Grafika nie wyszła" and "Spróbuj ponownie" |

## Notes

- The ready panel says the preview is ready but does not show it (S4).
- Rate limit (O4 gate, CR-50): polling adds about one request per second or two per open tab, on the same per-IP limiter.
