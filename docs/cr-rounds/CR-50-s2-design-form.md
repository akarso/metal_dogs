# CR-50: S2 design form and upload

- Closed: 2026-12-28
- Slices: S2
- Milestone progress: M2 → C1, C2, C3, C4, G3, S1, G2b, C8, G6 and S2 done; C5 and G4 partial; S3, S4, O1 open

## What shipped

One PR, behind the same gate as S1 (`customizer_public` or the preview token). After choosing a design the customer sees a form:

- **Tee colour** from the template's `tee_colours`, as "Czarna koszulka, biały nadruk" / "Biała koszulka, czarny nadruk". Production offers only black until E7: one option, already chosen. A template with no known colour shows a message and cannot be saved.
- **Dog's name** with a counter `n/max_length`.
- **Bottom title** as a select of the template's options, plus "Inne" with its own field and counter when `allow_custom`; a text field alone when there are no options.
- **Live checks** that mirror the server (`js/texts.js`): NFC, trim and collapsed spaces; an option matches ignoring case and spacing; `not_an_option`, `too_long` (code points) and the three charsets. Blocked words are checked only on the server; its `invalid_texts` reasons show at the field they name.
- **Photo**: "Zrób zdjęcie" (`capture="environment"`) and "Wybierz z galerii", both `accept="image/*"`. A preview as a `data:` URL (the CSP has no `blob:` and no storage host). The template's photo badges sit next to it.
- **Shrink in the browser** (`js/photo.js`): a photo over 2048 px on an edge or 5 MiB, or of a type other than JPEG/PNG (HEIC, WebP), is drawn on white to a canvas within 2048×2048 and sent as JPEG at quality 0.9. Without it nearly every phone photo (4032×3024) would get `dimensions_out_of_range`, and a 15 MB PNG would outlast the 120 s upload timeout on a weak uplink. A short edge under 256 px, before or after the shrink, is refused in the browser.
- **Save**: upload with a progress bar (`XMLHttpRequest`, 120 s timeout), then `POST /api/customizer/designs` (10 s timeout). The upload is kept for the chosen photo, so fixing a text does not upload again; `upload_unavailable` or `upload_already_attached` drops it. A `429` on either step says to wait a few seconds. Server errors become Polish messages (`js/errors.js`); the server's own message is never shown.
- **Saved panel** "Projekt zapisany" with "Zacznij od nowa". `{designId, ownerToken, templateId}` is kept in `sessionStorage` under `metaldogs.design.v1` (separate from the S1 key), and in page memory when storage throws. A reload shows the panel again for that template. S3 adds Generate and resume from this key.

**Rulings (builder calls, spec silent):**

- Two photo buttons instead of one input: `capture` alone opens only the camera on Android and iOS, and the roadmap asks for a gallery fallback.
- While the form saves or prepares a photo, "Zmień" and the design buttons are disabled too (`onBusy`). A save that still finishes after its form was closed stores nothing, so it can never replace a newer design under the one storage key. (Replaces the first ruling, "a design created after Zmień is still stored": with one key, a second design was overwritten.)
- `upload_already_attached` says "Projekt mógł się już zapisać, ale nie dostaliśmy potwierdzenia…" and the next save uploads again. The page cannot recover the lost design id; a retry makes a second design. An idempotency key on `POST /designs` fixes both: server work, its own PR before S3.

## Final review (fresh reviewer, 2026-12-28)

No critical findings. Fixed, each with a test that failed first:

- **The form stays locked during a save and while a photo is prepared.** Before, a photo picked or a text typed during a slow upload was not the one saved, and the panel still said "Projekt zapisany". The smoke holds the upload request and checks the controls are disabled.
- **A 429 from the platform rate limiter shows "Dużo osób wysyła teraz zdjęcia…".** Its body has no plain `error` code, so it was mapped by status only.
- **Status live regions stay rendered while empty**, so screen readers announce "Popraw zaznaczone pola" and errors. The upload progress bar has a label.

## Second review (PR #80, 2026-12-28)

No blockers. Fixed, each with a test that failed first (`test/form.test.js` drives the form on a small fake DOM with a fake API, so the save paths now run in CI):

- **The design choice is locked during a save**, and a late save after the form closed stores nothing (see the ruling above). The smoke also checks "Zmień" and the design buttons are disabled while the upload is held.
- **Page memory wins over storage**, and a failed `setItem` removes the stored design, so an older one cannot come back as this one.
- **`429` on the create step** shows "Za dużo prób…" instead of the general failure.
- **`upload_already_attached`** no longer says the photo expired (ruling above).
- **Text mirror:** spaces are Go's `unicode.IsSpace` (U+0085 trimmed, U+FEFF kept and refused as charset, as the server does); options match one character at a time like `strings.EqualFold` (İ does not match i); a charset named `constructor` refuses everything.
- **Photo:** files over 5 MiB are shrunk too; the short edge is checked again after the shrink; transparent PNGs are drawn on white; the canvas is released after encoding and the photo is encoded once; a crash while preparing ends as "unreadable" instead of a stuck status.
- `retryAfter` was read and never used: removed.

Third review (same day): no blockers. Also done:

- **Focus is kept during a save.** The status line takes focus before the controls are disabled. When the lock ends, focus goes to the field or photo at fault, or back to "Zapisz projekt" after a general error. Before, `focus()` on a field ran while the form was still disabled, which browsers ignore, so focus fell to `<body>` even for field errors. The fake DOM now refuses focus on disabled controls, as browsers do, and the old test failed until this was fixed.
- A late save that is thrown away logs one `console.warn`, without ids.
- The smoke switches genre during the held upload and checks that the redrawn design buttons are still disabled. It fails without the redraw lock in `main.js`.
- Fourth review: after a photo is prepared, focus returns to the button that opened the picker ("Zrób zdjęcie" or "Wybierz z galerii"); the smoke fails when there is no second genre to switch to, instead of skipping the redraw check.
- The canvas is freed in `finally`; `saveDesign` no longer returns a value nobody used; `test/fakedom.js` says it covers `form.js` only.
- **The idempotency-key PR before S3 must also reword `designMaybeSaved`**, which today says a new save creates a new design. The message and the server fix ship together.

Deferred (minor, listed for S3 / S6):

- Go also folds ſ with s and ς with σ when matching options; the page does not (the server decides).
- A JPEG with an empty `file.type` (some Android pickers) is re-encoded although it could be sent as is; checking the first bytes would avoid it.
- A 48–200 MP photo is decoded whole; on low-memory phones it can fail as "unreadable". `createImageBitmap` with a resize would decode smaller where supported.
- The `el()` helper is duplicated in `main.js` and `form.js`.
- `photoTooSmall` is used for every server `dimensions_out_of_range`; after the shrink only "too small" can come back, and the page now catches that first.
- **S6 device check:** with VoiceOver and TalkBack, the status line (a `role="status"` region that also takes focus during a save) must not be read twice, and must show no stray focus ring after a keyboard submit (if it does: `.form-status:focus { outline: none; }`).
- `.click()` on the hidden file inputs is not exercised by the smoke (it sets the file through DevTools); check on real devices in S6.
- **For S3:** the owner token sits in `sessionStorage`, readable by any script on the shop origin. That holds only with the strict CSP and `textContent` everywhere; S3 and any admin page on the same origin must keep both.

## Verification

| Item | Result |
| --- | --- |
| Unit tests | `node --test` in `storefront/`: text mirror, API calls with a fake XHR and fetch, error mapping, saved-design storage, photo fit and plan, the form on a fake DOM (upload reuse, dropped uploads, 429 on both steps, the lock, late saves), copy keys, PNG writer; run by `go test ./storefront/` |
| Page smoke | 2026-12-28, `storefront/e2e/smoke.mjs` against `./app dev` (fake provider, five templates published, separate local database), headless Chrome at 390×844: empty save shows field errors; a blocked name shows its error at the name field; a 3000×2000 PNG saved a design and arrived as a 2048×1365 JPEG; reload shows the saved panel; "Zacznij od nowa" and a 512×512 PNG saved a second design sent as PNG; no console errors or CSP violations |
| E2E driver (ROADMAP §testing) | Node's built-in `WebSocket` and the DevTools protocol; no npm, no WebDriver. Opt-in, not in CI (needs Chrome and a running app) |

## Notes

- One page load is about a dozen requests (page, CSS, ten modules, template list), and the platform limiter counts them all: `/customize` is not under `/static/`. The local `.env` limit (10/s, burst 20 per IP) refuses a reload right after a save with `429`; the smoke waits 3 s before it reloads. Phones behind one carrier address share the limit, so O4 carries this as a hard pre-launch gate (ROADMAP O4).
- The browser check is a convenience; the server decides.
