# S2 Design Form and Upload Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The hidden `/customize` page lets a customer fill in tee colour, dog name, bottom title and photo for the chosen template, uploads the photo and creates a design.

**Architecture:** Pure ES modules (`texts.js`, `errors.js`, `photo.js` math, `api.js`, `state.js`) carry the logic and get node unit tests. `form.js` and `main.js` wire the DOM. An opt-in CDP script drives headless Chrome against `./app dev`.

**Tech Stack:** Vanilla JS ES modules, Node 22.7+ built-in test runner, Go embed, headless Chrome via DevTools protocol (Node built-in `WebSocket`).

**Spec:** `docs/superpowers/specs/2026-12-28-s2-design-form-design.md`

## Global Constraints

- No npm, no `package.json`, no framework; Node 22.7+ (`node --test` from `storefront/`).
- CSP `default-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'`: no inline script/style, no external URLs, no `blob:` images.
- `textContent` only; `test/render_safety.test.js` must pass on every new `js/` module.
- Every visible string in `js/copy.pl.js`.
- Browser floor Safari 15.4 / Chrome 93 / Firefox 92 (no `AbortSignal.timeout` without fallback, no `structuredClone` assumptions beyond floor).
- Server limits: 20 MiB (`20 * 1024 * 1024`), edges 256–2048.
- Storage key for the saved design: `metaldogs.design.v1`, value `{designId, ownerToken, templateId}`.

## Review Focus

- A text whose only difference from an option is case or spacing ("kult  ciemnej BUDY") must count as that option, not as a custom title that fails `not_an_option`. (Task 1 test.)
- A text with a combining accent (`a` + U+0328) must normalize to `ą` before charset and length checks. (Task 1 test.)
- An emoji or astral character counts as one character, and fails the charset, never crashes. (Task 1 test.)
- An error body that is not JSON (proxy HTML 502) still yields a `server` ApiError with `status`, mapped to the generic message. (Task 2 test.)
- Storage that throws on `setItem` must not lose the just-created design for the current page: saving fails quietly, and the saved panel still shows from memory. (Task 3 test for storage; Task 4 keeps the in-memory copy.)

---

### Task 1: Text rules mirror (`js/texts.js`)

**Files:**
- Create: `storefront/js/texts.js`
- Test: `storefront/test/texts.test.js`

**Interfaces:**
- Produces: `normalizeText(s: string): string`; `textLength(s: string): number` (code points of normalized); `charsetAllows(s: string, charset: string): boolean`; `validateText(spec: {key, role, maxLength, allowedCharset, options: string[], allowCustom}, raw: string): {ok: true, value: string} | {ok: false, reason: "missing"|"not_an_option"|"too_long"|"charset"}` where `value` is the option as written when matched, else the normalized text.

- [ ] Step 1: Write tests: normalize (`"  Búrek \t  x "` → NFC `"Búrek x"`); `textLength("🐶ab") === 3`; ascii allows `"Rex-2 a"`, refuses `"ó"`; latin allows `"ó"`, `"Ā"`, refuses `"ą"`, `"×"`, `"ŀ"`, `"\u0007"`; latin_polish and `""` allow `"Łatka"`, refuse `"ĸ"`, `"🐶"`; unknown charset refuses; validateText order: empty → missing, option match ignoring case/space returns option as written, custom without allowCustom → not_an_option, over max → too_long (counted after normalize), bad rune → charset; `"ą"` with latin_polish valid as `"ą"`.
- [ ] Step 2: Run `cd storefront && node --test test/texts.test.js` — Expected: FAIL (module missing).
- [ ] Step 3: Implement. Normalize: `s.normalize("NFC").trim().split(/\s+/).filter(Boolean).join(" ")`. Option compare: normalize both, `toLocaleLowerCase("und")`… use `toLowerCase()` on both (Go EqualFold is simple case folding; good enough for Latin).
- [ ] Step 4: Run — Expected: PASS. Commit `feat(customizer): [S2] text rules mirrored in the page`.

### Task 2: API calls and error mapping (`api.js`, `errors.js`)

**Files:**
- Modify: `storefront/js/api.js`
- Create: `storefront/js/errors.js`
- Test: `storefront/test/api.test.js`, `storefront/test/errors.test.js`

**Interfaces:**
- Consumes: none.
- Produces:
  - `ApiError(kind, message, cause, {status, code, field, reason, retryAfter} = {})` with those fields (default `0`/`""`).
  - `toTemplate` adds `textFields: [{key, role, maxLength, allowedCharset, options: string[], allowCustom: boolean}]` (from `text_fields.editable`, rows without string `key` dropped) and `teeColours: string[]` (strings only).
  - `uploadPhoto(blob, {xhrFactory = () => new XMLHttpRequest(), onProgress = () => {}, timeoutMs = UPLOAD_TIMEOUT_MS, filename = "photo"} = {}): Promise<{uploadId, width, height}>`; POST `/api/customizer/uploads`, `FormData` field `file`; `UPLOAD_TIMEOUT_MS = 120_000`; `onProgress(fraction 0..1)` when `lengthComputable`; network/timeout/abort → `network`; non-201 → `server` with parsed `error` code; 201 without string `upload_id` → `server`.
  - `createDesign({templateId, uploadId, texts, teeColour}, fetchFn = globalThis.fetch, {timeoutMs = LIST_TIMEOUT_MS} = {}): Promise<{designId, ownerToken}>`; JSON body `{template_id, upload_id, texts, tee_colour}`; non-201 → `server` ApiError with `code`, `field`, `reason` from body; missing `id`/`owner_token` → `server`.
  - `errors.js`: `uploadErrorKey(err): string` and `designErrorOutcome(err): {fieldKey?: string, reason?: string, messageKey: string, dropUpload: boolean}`, keys exactly as the spec's table (`errorNetwork`, `photoTooLarge`, `photoUnsupported`, `photoUnreadable`, `photoTooSmall`, `photoBusy`, `photoFailed`, `textMissing`, `textTooLong`, `textCharset`, `textBlocked`, `textNotAnOption`, `saveFailed`, `teeUnavailable`, `templateGone`, `photoExpired`). For field errors `messageKey` is the text key and `fieldKey` the server `field`; the caller picks the charset-specific copy.

- [ ] Step 1: Tests: toTemplate maps text fields + tee colours (and defaults to `[]`); upload with a fake XHR: sends FormData `file`, progress fraction reported, 201 parsed, 413 → code `payload_too_large`, 429 → `retryAfter` 1, `onerror`/`ontimeout` → network, non-JSON 502 → server status 502 code `""`; createDesign sends body shape and same-origin, 201 parsed, 422 invalid_texts → field/reason, fetch throws → network, non-JSON 502 → server; errors.js table rows each.
- [ ] Step 2: Run `node --test` — Expected: FAIL.
- [ ] Step 3: Implement.
- [ ] Step 4: Run — Expected: PASS. Commit `feat(customizer): [S2] upload and create-design calls with friendly errors`.

### Task 3: Saved design storage and photo fit (`state.js`, `photo.js`)

**Files:**
- Modify: `storefront/js/state.js`
- Create: `storefront/js/photo.js`
- Test: `storefront/test/state.test.js`, `storefront/test/photo.test.js`

**Interfaces:**
- Produces:
  - `DESIGN_KEY = "metaldogs.design.v1"`; `loadDesign(storage): {designId, ownerToken, templateId} | null` (null on missing, bad JSON, any non-string/empty field, throwing storage); `saveDesign(storage, d)`; `clearDesign(storage)` (both swallow errors).
  - `photo.js`: `MAX_EDGE = 2048`, `MIN_EDGE = 256`, `MAX_BYTES = 20 * 1024 * 1024`; `fitWithin(w, h, max = MAX_EDGE): {width, height}` (keep aspect, round, never upscale, min 1); `photoPlan({width, height, bytes, type}): "too_small" | "send" | "shrink"` (`too_small` when min edge < 256; `send` when type is `image/jpeg`/`image/png`, edges ≤ 2048, bytes ≤ MAX_BYTES; else `shrink`); `preparePhoto(file, {doc = document} = {}): Promise<{blob, dataUrl, width, height} | {error: "too_small" | "unreadable"}>` (DOM: FileReader → Image → canvas `toBlob("image/jpeg", 0.9)`; not unit-tested, covered by E2E).

- [ ] Step 1: Tests for load/save/clear (round trip, bad shapes, throwing storage) and `fitWithin` (4032×3024 → 2048×1536; 3000×2000 → 2048×1365; 1000×800 unchanged; 3024×4032 → 1536×2048) and `photoPlan` rows (255 short edge → too_small; 2048 png → send; 2049 → shrink; `image/heic` → shrink; 21 MiB jpeg → shrink).
- [ ] Step 2: Run — Expected: FAIL.
- [ ] Step 3: Implement.
- [ ] Step 4: Run — Expected: PASS. Commit `feat(customizer): [S2] saved design kept in the tab; phone photos shrink before upload`.

### Task 4: The form (`index.html`, `form.js`, `main.js`, `copy.pl.js`, CSS)

**Files:**
- Modify: `storefront/index.html`, `storefront/js/main.js`, `storefront/js/copy.pl.js`, `storefront/css/customizer.css`
- Create: `storefront/js/form.js`
- Test: `storefront/test/render_safety.test.js` (runs over new module unchanged), `storefront/test/copy.test.js` (new: every key the spec's error table names exists in `copy`, plus `textCharset_ascii|latin|latin_polish`, tee labels for `black`/`white`)

**Interfaces:**
- Consumes: Tasks 1–3 exports.
- Produces: `mountForm(root, template, {onSaved(design), storage})` returns `{destroy()}`; `main.js` replaces `nextSoon` with the form section `#design-form` and a saved panel `#saved` ("Projekt zapisany", "Zacznij od nowa").

- [ ] Step 1: Write `copy.test.js` (keys exist, all strings non-empty). Run — Expected: FAIL.
- [ ] Step 2: Add copy keys; remove `nextSoon`. Run — PASS.
- [ ] Step 3: Implement the form per the spec's Decisions (widgets by role, counter, aria wiring, photo preview `data:` URL + "Zmień zdjęcie", `<progress>`, submit flow: validate → prepare photo → upload (cached per file) → create → `saveDesign` + in-memory → saved panel; errors mapped via `errors.js`, field errors at the field).
- [ ] Step 4: `cd storefront && node --test` and `go test ./storefront/ -count=1` — Expected: PASS. Manual check in Task 5 E2E.
- [ ] Step 5: Commit `feat(customizer): [S2] design form with photo, texts and tee colour`.

### Task 5: Opt-in page smoke E2E

**Files:**
- Create: `storefront/e2e/smoke.mjs`, `storefront/e2e/png.mjs` (PNG writer with `node:zlib`, `crc32` table)
- Test: `storefront/test/png.test.js` (header bytes, IHDR width/height, CRC of IHDR known value from a decode via `zlib.inflateSync` round trip)

**Interfaces:**
- Produces: `node storefront/e2e/smoke.mjs` with env `MD_E2E_BASE_URL` (default `http://localhost:8080`), `MD_E2E_PREVIEW_TOKEN` (required), `MD_E2E_CHROME` (default `google-chrome`). Exit 0 on success, 1 with a message on any failure.

- [ ] Step 1: png test (FAIL), `png.mjs` (PASS).
- [ ] Step 2: Write `smoke.mjs`: temp user-data-dir, `--headless=new --remote-debugging-port=0`, read `DevToolsActivePort`, attach to page target, `Emulation.setDeviceMetricsOverride` 390×844 mobile, `Runtime`/`Log` enable and collect `exceptionThrown`/console errors/CSP violations, navigate `/customize?preview=<token>`, choose first genre and template, fill name, choose first bottom-title option (or type in "Inne"), `DOM.setFileInputFiles` with the 3000×2000 fixture, submit, wait ≤ 30 s for `#saved` visible, check `sessionStorage[metaldogs.design.v1]` has a designId; then "Zacznij od nowa", repeat with the 512×512 fixture. Kill Chrome, delete temp dir.
- [ ] Step 3: Run against a local `./app dev` (fake provider, plugin enabled, templates published, preview token) — Expected: `smoke: ok`.
- [ ] Step 4: Commit `test(customizer): [S2] opt-in page smoke in headless Chrome`.

### Task 6: Docs

**Files:** `storefront/README.md` (structure rows, screens table row, E2E section), `docs/runbooks/local-development.md` (run the smoke), `docs/ROADMAP.md` (S2 DONE + note, E2E driver chosen line), `docs/cr-rounds/CR-50-s2-design-form.md`, `docs/cr-rounds/README.md` row, `plugins/metaldogs/README.md` if it lists page features.

- [ ] Step 1: Write the docs; run `bash .github/scripts/check-product-docs-links.sh` and `SHOPANDA_PLATFORM=1 bash scripts/ci/docs-policy.sh` — Expected: pass.
- [ ] Step 2: Commit `docs(customizer): [S2] form, upload and smoke E2E documented`.
