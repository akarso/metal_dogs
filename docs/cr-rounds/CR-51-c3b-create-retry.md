# CR-51: C3b create retry returns the same design

- Closed: 2026-12-28
- Slices: C3b
- Milestone progress: M2 → C1, C2, C3, C3b, C4, G3, S1, G2b, C8, G6 and S2 done; C5 and G4 partial; S3, S4, O1 open

## What shipped

Found in the S2 review (CR-50): when the answer to `POST /api/customizer/designs` was lost after the server committed, the page's retry got `upload_already_attached`, uploaded the photo again and created a second design. The first was left on the server with nobody able to reach it.

- **The client may mint the owner token** (ADR-0007, amendment C3b). `owner_token` in the create body: 32 bytes base64url without padding, else `400`. The server stores only `SHA-256` of the bytes, as before; without the field it mints one.
- **Replay.** When the upload is already attached, at the first lookup or as a bind conflict from a racing request, the server loads the design that owns the upload and checks the token against its hash (`loadAuthorized`: constant time, not expired). Template, upload, validated texts and tee colour must match. Then it returns that design with `200` and the same token; anything else is `422 upload_already_attached`, as before, so nothing reveals whether or to whom an upload belongs. Validation runs first, as for a fresh create.
- **Page.** `js/token.js` mints a token when an upload completes; every create for that upload sends it, and a dropped upload gets a new one. `createDesign` takes `200` as success. `upload_already_attached` now only follows a lost answer plus changed texts: the page shows "Wysłane zdjęcie wygasło…", uploads again and makes a new design. The "may already be saved" message (`designMaybeSaved`) is gone.

**Rulings (builder calls):**

- Task number C3b, after the C1b pattern; no roadmap id existed for this follow-up.
- A replay answers `200`, a fresh create `201`, so logs and tests can tell them apart. The page accepts both.
- A replay with changed texts or tee colour is refused rather than updating the design: a create must not silently become a patch.
- The token travels in the create body, not in `Authorization`: there is no design yet to authorize against, and bodies are not logged.

## Verification

| Item | Result |
| --- | --- |
| Application | `create_replay_test.go`: client token stored as its hash and authorizes `GET`; four malformed tokens `400`; same inputs (written differently, equal after normalizing) replay; other texts, other tee or no tee refused; another token refused; the server-minted path unchanged; a token for another design's upload refused; an expired design refused; the bind-conflict path replays |
| HTTP | `designs_replay_test.go`: malformed `400`, create `201` echoing the client token, retry `200` with the same id, another token `422` |
| DSN | `design_create_replay_test.go`: eight concurrent creates with one token, held until all reach `CreateBound`, make one design and all get it (one `Replayed=false`). With the bind-conflict path disabled it fails (`upload already attached`); before the barrier was added the requests ran one after another and never reached the race |
| Page | `node --test`: token format and randomness; create sends `owner_token`; `200` is success; a retry after a lost answer sends the same upload and token; a dropped upload gets a new token |
| Page smoke | 2026-12-28 against `./app dev`: the second save's create response is held after the server committed, its id read, the connection cut (`ConnectionReset`); saving again stores that same id. Server log: `201` for the cut answer, then `200` |

## Notes

- Clone and patch are not idempotent yet; the page does not retry them. Same pattern if S4 needs it.
- A weak client token weakens only that client's design; the server checks the length, not the entropy.
