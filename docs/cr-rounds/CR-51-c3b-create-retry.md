# CR-51: C3b create retry returns the same design

- Closed: 2026-12-28
- Slices: C3b
- Milestone progress: M2 → C1, C2, C3, C3b, C4, G3, S1, G2b, C8, G6 and S2 done; C5 and G4 partial; S3, S4, O1 open

## What shipped

Scope: a retry **from the same page**. The token lives in page memory until the save succeeds; a reload or a tab the phone discarded loses it, and the next save makes a second design as before. S3 keeps the pending create in `sessionStorage` (ROADMAP S3).

Found in the S2 review (CR-50): when the answer to `POST /api/customizer/designs` was lost after the server committed, the page's retry got `upload_already_attached`, uploaded the photo again and created a second design. The first was left on the server with nobody able to reach it.

- **The client may mint the owner token** (ADR-0007, amendment C3b). `owner_token` in the create body: 32 bytes base64url without padding, else `400`. The server stores only `SHA-256` of the bytes, as before; without the field it mints one.
- **Replay.** When the upload is already attached, at the first lookup or as a bind conflict from a racing request, the server loads the design that owns the upload and checks the token against its hash (`loadAuthorized`: constant time, not expired). Template, upload, validated texts and tee colour must match. Then it returns that design with `200` and the same token; anything else is `422 upload_already_attached`, as before, so nothing reveals whether or to whom an upload belongs. Validation runs first, as for a fresh create.
- **Page.** `js/token.js` mints a token when an upload completes; every create for that upload sends it, and a dropped upload gets a new one. `createDesign` takes `200` as success. `upload_already_attached` now only follows a lost answer plus changed texts: the page sends the photo again and saves within the same click (a new design); only a second `upload_already_attached` in one save shows "Nie udało się zapisać projektu…". The "may already be saved" message (`designMaybeSaved`) is gone.

**Rulings (builder calls):**

- Task number C3b, after the C1b pattern; no roadmap id existed for this follow-up.
- A replay answers `200`, a fresh create `201`, so logs and tests can tell them apart. The page accepts both.
- A replay with changed texts or tee colour is refused rather than updating the design: a create must not silently become a patch.
- The token travels in the create body, not in `Authorization`: there is no design yet to authorize against, and bodies are not logged.

## Final review (fresh reviewer, 2026-12-28)

No critical or important findings; the five review-focus cases (another design's token, changed inputs, expired design, concurrent creates, malformed token) hold. Graded up and fixed, with a test that failed first: after a lost answer and a text edit the page said the photo had expired and needed a second click (the S2 review had flagged the same false message); it now re-uploads within the same save.

Deferred (minor):

- A template republished under the same id with a changed **fixed** text between the lost answer and the retry makes the texts differ, so the retry gets a second design (the pre-C3b behaviour, for this rare case). Comparing editable keys only would avoid it.
- **Deploy order:** the page sends `owner_token`, which an older server refuses (`400`, unknown field). The page is embedded in the same binary, so a single-binary deploy is atomic; with several instances in a rolling deploy, or a cached old `api.js` against a new server (harmless), roll the server first.
- If the upload is soft-deleted between the first lookup and the bind, the answer is `upload_already_attached` instead of `upload_unavailable` (as before C3b; the page drops the upload either way).
- A replay adds one design read before a `422`; a database error there is a `500`. It reveals only that the upload has an owner, which the `422` already said; a wrong token and an expired design both read the row, so timing does not tell them apart.

## PR review (2026-12-29)

No blockers. Fixed:

- **Claim narrowed** to "retry on the same page" (PR, ADR-0007, ROADMAP, this record); keeping the pending create across a reload moves to S3. *Ruling:* S3 is the slice that resumes on reload; doing it here would split resume logic over two slices. Cost if wrong: until S3, a lost answer plus a reload still leaves an unreachable design.
- **Replay only a `draft`** (code, not only a comment): `TestCreate_RetryOfADesignThatMovedOnIsRefused`, failed first.
- **No resend after the form closed**: `submit()` checks `isAlive()` before the second upload (form test failed first). A second refusal within one save logs one `console.warn` without ids.
- **Token in the request body**: the platform access log records method, route pattern and status only (checked in `shared/middleware.go` and the dev log); the HTTP test pins that no answer echoes a refused token. `api.md`: clients MUST use a CSPRNG; never log bodies on this route.
- **Tests**: the race test fails after 20 s instead of hanging, and adds a sequential retry (lookup path) against Postgres; the HTTP test pins the exact `upload_already_attached` body; a `200` without `id` or `owner_token` is a server error; a resend whose upload fails shows the upload error and the next save uploads again.
- **Smoke rerun** after the resend change (verification below).

Also noted: a lost answer plus a text edit uploads the photo twice in one click; the first upload stays bound to the unreachable design and is kept with it (source retention 7 days after activity, the design 30 days). `Create` does not trim `owner_token` while `loadAuthorized` trims the bearer: a padded token is `400` before any replay, so the paths cannot disagree.

Second PR review (2026-12-29): no blockers. The race test's timeout reports a count instead of reading `errs` (race-free under `-race`); the HTTP test decodes the `422` and checks `error` only; the closed-form test also checks one create and no status write after close. ROADMAP S3: a stored design that is no longer `draft` is fetched with `GET`, not replayed. ADR-0007: before launch, check that whatever fronts production does not log request bodies (no proxy config in this repo).

## Verification

| Item | Result |
| --- | --- |
| Application | `create_replay_test.go`: client token stored as its hash and authorizes `GET`; four malformed tokens `400`; same inputs (written differently, equal after normalizing) replay; other texts, other tee or no tee refused; another token refused; the server-minted path unchanged; a token for another design's upload refused; an expired design refused; the bind-conflict path replays |
| HTTP | `designs_replay_test.go`: malformed `400`, create `201` echoing the client token, retry `200` with the same id, another token `422` |
| DSN | `design_create_replay_test.go`: eight concurrent creates with one token, held until all reach `CreateBound`, make one design and all get it (one `Replayed=false`). With the bind-conflict path disabled it fails (`upload already attached`); before the barrier was added the requests ran one after another and never reached the race |
| Page | `node --test`: token format and randomness; create sends `owner_token`; `200` is success; a retry after a lost answer sends the same upload and token; a dropped upload gets a new token |
| Page smoke | 2026-12-28, and again 2026-12-29 on the final code (after the resend change), against `./app dev`: the second save's create response is held after the server committed, its id read, the connection cut (`ConnectionReset`); saving again stores that same id. Server log: `201` for the cut answer, then `200` |

## Notes

- Clone and patch are not idempotent yet; the page does not retry them. Same pattern if S4 needs it.
- A weak client token weakens only that client's design; the server checks the length, not the entropy.
