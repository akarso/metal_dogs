# S2 · Design form and upload — design

Date: 2026-12-28. Slice: S2 ([ROADMAP](../../ROADMAP.md#s2--design-form-and-upload--size-m)). Builds on S1 ([spec](2026-12-22-s1-shell-gallery-design.md)).

## Intent

After choosing a design in the gallery, the customer fills in what the artwork needs and saves a design. They pick a tee colour, type the dog's name, pick or type the bottom title, and add a dog photo. When this slice is done, the hidden `/customize` page can create a real design (upload, then `POST /api/customizer/designs`) and tells the customer it is saved. Starting generation, progress and resume are S3.

## Goals

- Tee colour choice from the template's `tee_colours`. In production only `black` is offered until E7, so the customer sees one option, already chosen.
- Dog's name: a text field with a character counter up to `max_length`.
- Bottom title: a select of the template's `options`, plus "Inne" (when `allow_custom`) that opens a text field with a counter.
- Live validation that mirrors the server's text rules (below), with the message next to the field.
- Photo instructions built from the template's `photo_requirements`, using the S1 badge labels.
- Photo input `<input type="file" accept="image/*" capture="environment">`. Mobile browsers offer the camera or the gallery.
- A preview of the chosen photo before upload, with a "Zmień zdjęcie" option.
- Upload progress (percent).
- Server errors mapped to friendly Polish messages.
- An opt-in page smoke E2E (headless Chrome against a running `./app dev` with the fake provider).

## Non-goals

- Generate, polling, previews of artwork or mockup, and resume (S3). S2 stores the owner token so S3 can resume.
- Editing a saved design (PATCH). The saved panel offers "Zacznij od nowa" only.
- Blocked-word checks in the browser. The list stays on the server, and `blocked_word` shows only as a server error at the field.
- A white-tee rollout (E7).

## Anti-goals

- A phone photo rejected for being too large. The server takes at most 2048 px on each edge and 20 MiB, while phone cameras give 4032×3024 or more. The page must shrink the photo first.
- Loading images from the storage host. The CSP allows `img-src 'self' data:` only, so the signed `preview_url` is never shown. The preview is the local copy as a `data:` URL.
- Showing the customer's text or the server's message as HTML (S1 render-safety rules stay).

## Constraints (from S1, unchanged)

- Vanilla ES modules: no npm, no `package.json`, no framework (ADR-0002). Node 22.7+ tests run by `go test ./storefront/`.
- CSP as in S1. No inline script or style. No external URLs in `index.html`, `css/` or `js/`.
- Text goes in with `textContent` only. The render-safety test also covers new modules.
- Every visible string lives in `copy.pl.js`.
- Browser floor: Safari 15.4, Chrome 93, Firefox 92.

## Server rules the page mirrors

These come from `domain.NormalizeText`, `validateOneText` and `validateCharset`, applied in this order:

1. Normalize: NFC, trim, collapse whitespace runs to one space. Length is counted in code points of the normalized text.
2. Empty: `missing`.
3. It matches an option, ignoring case, after the same normalizing: valid (the server stores the option as written).
4. A bottom title without `allow_custom`: `not_an_option`.
5. Longer than `max_length`: `too_long`.
6. Charset, checked per rune; a control character fails every charset:
   - `ascii`: `a-z A-Z 0-9`, space, `-`.
   - `latin`: ascii, plus letters U+00C0–U+00FF other than × and ÷, plus letters U+0100–U+017F other than ĸ, ŉ, ſ, Ŀ, ŀ, and other than the Polish-only letters `ąćęłńśźż` and their capitals (ó stays allowed).
   - `latin_polish` (also the empty charset): `latin` plus the Polish-only letters.
   - An unknown charset: the field is refused (the page cannot know the rule; the server decides).

The browser check is a convenience: the server stays authoritative, and every server `invalid_texts` reason maps to a message at its field.

## Approaches

1. **Upload first, then create the design** (picked). The photo uploads when the customer presses "Zapisz projekt", after the texts pass the browser checks. Then `POST /designs` runs. If creation fails on texts, the uploaded `upload_id` is kept in memory for that file, so fixing a typo does not upload again (an unattached upload lives 2 h). `upload_unavailable` or `upload_already_attached` drops it, and the next save uploads again.
2. Upload as soon as the photo is chosen. Progress shows earlier, but a customer who leaves halfway leaves orphan uploads, and a change of photo uploads twice. Rejected.
3. One request carrying photo and texts. The API has no such endpoint, and adding one is server work outside this slice. Rejected.

The user chose that S2 ends at the created design (option A); S3 adds Generate.

## Decisions (my calls)

- **Photo shrink in the browser.** Decode the file as an `<img>` from a `data:` URL; drawing it respects EXIF orientation in the supported browsers. If the long edge is over 2048 px or the file is over 20 MiB, draw it to a canvas that fits within 2048×2048 and re-encode it as JPEG at quality 0.9. Otherwise send the file as is. A short edge under 256 px is refused in the browser with the "too small" message. The math (`fitWithin`) is a pure function with unit tests.
- **Types.** JPEG and PNG are sent as is when they fit. Any other image type the browser can decode (HEIC on Safari, WebP) goes through the canvas and is sent as JPEG. A file the browser cannot decode gets the "nie udało się odczytać" message.
- **Upload uses `XMLHttpRequest`**, because `upload.onprogress` is the only progress API in the supported browsers. A 120 s timeout ends as a network error. The XHR factory is injected in tests.
- **Create uses `fetch`** with the S1 10 s timeout helper.
- **`ApiError` gains `status`, `code`, `field` and `reason`**, read from the JSON body when there is one, and `retryAfter` from the header. `kind` stays `network` | `server`.
- **Saved design in sessionStorage** under a new key `metaldogs.design.v1` as `{designId, ownerToken, templateId}`. The S1 key keeps its shape. The saved panel shows when the stored `templateId` is the selected template. "Zacznij od nowa" clears the key. sessionStorage dies with the tab, which fits a token that unlocks a private photo.
- **Widgets by role.** The `top_name` editable becomes a text field. The `bottom_title` editable becomes a select when it has options, plus "Inne" when `allow_custom`, or a text field alone when it has no options. Values are sent under each editable's `key`.
- **Counter** shows `n/max` of the normalized length. There is no `maxlength` attribute: it counts UTF-16 units and would cut text silently.
- **Validation timing.** On input after the field was touched, and on submit for all fields. The first invalid field gets focus on submit. Messages are linked with `aria-describedby`, and the field gets `aria-invalid`.
- **Tee colour labels.** `black` → "Czarna koszulka, biały nadruk", `white` → "Biała koszulka, czarny nadruk". An unknown code is not offered.
- **Module split.** `js/texts.js` holds the pure text mirror. `js/errors.js` holds the pure error to copy-key mapping. `js/photo.js` holds the pure `fitWithin` and the DOM-side shrink. `js/form.js` holds the form's DOM wiring. `api.js` gets `uploadPhoto` and `createDesign`. `state.js` gets `loadDesign`, `saveDesign` and `clearDesign`. `main.js` mounts the form for the selected template.
- **E2E driver.** `storefront/e2e/smoke.mjs` drives headless Chrome over the DevTools protocol with Node's built-in `WebSocket`. It has no dependencies and is opt-in: it runs only when started by hand, and `node --test` does not pick it up. It writes its own PNG fixtures with `node:zlib`: a small 512×512 one and a 3000×2000 one that goes through the shrink path. It runs at a phone width and fails on any console error or CSP violation.

## Error messages

| Source | Condition | Message key |
| --- | --- | --- |
| upload | network or timeout | `errorNetwork` (S1 string) |
| upload | 413 `payload_too_large` | `photoTooLarge` |
| upload | 415 `unsupported_media_type` | `photoUnsupported` |
| upload | 422 `invalid_image` | `photoUnreadable` |
| upload | 422 `dimensions_out_of_range` | `photoTooSmall` |
| upload | 429 | `photoBusy` |
| upload | anything else | `photoFailed` |
| create | network or timeout | `errorNetwork` |
| create | `invalid_texts` with a known field + reason | at the field: `textMissing`, `textTooLong`, `textCharset_<charset>`, `textBlocked`, `textNotAnOption` |
| create | `invalid_texts` without a usable field (`unknown_key`, `fixed_key`) | `saveFailed` |
| create | `invalid_tee_colour` | `teeUnavailable` |
| create | `template_unavailable` | `templateGone` |
| create | `upload_unavailable`, `upload_already_attached` | `photoExpired` (the cached upload is dropped) |
| create | anything else | `saveFailed` |

## Left to the builder

- The exact Polish wording beyond the keys above, layout, and CSS.
- How the photo preview and progress bar look (a `<progress>` element is fine).
