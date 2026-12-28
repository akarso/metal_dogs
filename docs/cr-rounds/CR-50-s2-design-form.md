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
- **Shrink in the browser** (`js/photo.js`): a photo over 2048 px on an edge or 20 MiB, or of a type other than JPEG/PNG (HEIC, WebP), is drawn to a canvas within 2048×2048 and sent as JPEG at quality 0.9. Without it nearly every phone photo (4032×3024) would get `dimensions_out_of_range`. A short edge under 256 px is refused in the browser.
- **Save**: upload with a progress bar (`XMLHttpRequest`, 120 s timeout), then `POST /api/customizer/designs` (10 s timeout). The upload is kept for the chosen photo, so fixing a text does not upload again; `upload_unavailable` or `upload_already_attached` drops it. Server errors become Polish messages (`js/errors.js`); the server's own message is never shown.
- **Saved panel** "Projekt zapisany" with "Zacznij od nowa". `{designId, ownerToken, templateId}` is kept in `sessionStorage` under `metaldogs.design.v1` (separate from the S1 key), and in page memory when storage throws. A reload shows the panel again for that template. S3 adds Generate and resume from this key.

**Rulings (builder calls, spec silent):**

- Two photo buttons instead of one input: `capture` alone opens only the camera on Android and iOS, and the roadmap asks for a gallery fallback.
- A design created after the customer pressed "Zmień" mid-save is still stored (it exists on the server); the panel shows when they come back to that template.

## Final review (fresh reviewer, 2026-12-28)

No critical findings. Fixed, each with a test that failed first:

- **The form stays locked during a save and while a photo is prepared.** Before, a photo picked or a text typed during a slow upload was not the one saved, and the panel still said "Projekt zapisany". The smoke holds the upload request and checks the controls are disabled.
- **A 429 from the platform rate limiter shows "Dużo osób wysyła teraz zdjęcia…".** Its body has no plain `error` code, so it was mapped by status only.
- **Status live regions stay rendered while empty**, so screen readers announce "Popraw zaznaczone pola" and errors. The upload progress bar has a label.

Deferred (minor, listed for S3 / S6):

- U+0085 (NEL) is trimmed by the server but refused by the page's charset check.
- When `sessionStorage` throws but holds an older design, the page memory should win.
- A panorama that shrinks under 256 px on the short edge gets the server's refusal; the page could check after the shrink.
- A transparent PNG over 2048 px gets a black background when redrawn as JPEG.
- The shrink encodes twice (`toBlob` and `toDataURL`), and two quick photo picks can finish in the wrong order (the form lock now covers most of this).
- A network drop after the server created the design: retrying creates a second design (needs an idempotency key on the server).
- `.click()` on the hidden file inputs is not exercised by the smoke (it sets the file through DevTools); check on real devices in S6.

## Verification

| Item | Result |
| --- | --- |
| Unit tests | `node --test` in `storefront/`: text mirror, API calls with a fake XHR and fetch, error mapping, saved-design storage, photo fit and plan, copy keys, PNG writer; run by `go test ./storefront/` |
| Page smoke | 2026-12-28, `storefront/e2e/smoke.mjs` against `./app dev` (fake provider, five templates published, separate local database), headless Chrome at 390×844: empty save shows field errors; a blocked name shows its error at the name field; a 3000×2000 PNG saved a design and arrived as a 2048×1365 JPEG; reload shows the saved panel; "Zacznij od nowa" and a 512×512 PNG saved a second design sent as PNG; no console errors or CSP violations |
| E2E driver (ROADMAP §testing) | Node's built-in `WebSocket` and the DevTools protocol; no npm, no WebDriver. Opt-in, not in CI (needs Chrome and a running app) |

## Notes

- One page load is about a dozen requests (page, CSS, ten modules, template list). The local `.env` limit (10/s, burst 20 per IP) refuses a reload right after a save with `429`; the smoke waits 3 s before it reloads. Check the production limiter against this before launch (O4).
- The browser check is a convenience. JS `\s` and Go `unicode.IsSpace` differ on rare spaces (U+0085, U+FEFF); the server decides.
