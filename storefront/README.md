# storefront

Metal Dogs customizer UI: plain HTML, CSS and ES modules. No framework, bundler, `package.json` or npm dependency ([ADR-0002](../docs/adr/0002-storefront-customizer-and-shopanda-checkout.md)).

## Browser support

Safari 15.4+ (iOS 15.4+), Chrome 93+, Firefox 92+: the floor set by `Object.hasOwn` and `Error` `cause`. `AbortSignal.timeout` (Safari 16, Chrome 103) is used when present, with an `AbortController` fallback, so older supported browsers still get the 10 s timeout. Device testing is S6.

## How it is served

`embed.go` embeds `index.html`, `css/` and `js/` (not `test/`, not this README). `cmd/api/register_products.go` passes them to the plugin with `metaldogs.WithCustomizerFiles(storefront.Files)`, and the plugin serves them at `/customize` on the shop origin. The page is hidden unless `plugins.metaldogs.customizer_public` is true, or the request carries `?preview=<customizer_preview_token>` (once; it sets a cookie and redirects without the token). Details: [`plugins/metaldogs/README.md`](../plugins/metaldogs/README.md#customizer-page-s1).

Every response carries `Content-Security-Policy: default-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'`, with `https://<host>` added to `img-src` for each `plugins.metaldogs.customizer_image_hosts` entry (the hosts preview links are signed for; required with S3 media, S4). So:

- no inline `<script>`, `<style>`, `style=""` or `on…=` handlers (a node test checks `index.html`);
- no `http://`, `https://` or `//host` URL in `index.html`, `css/` or `js/` (a node test walks them);
- API strings are set with `textContent`, never as HTML: a node test fails on `innerHTML`, `insertAdjacentHTML`, `DOMParser`, `srcdoc`, `javascript:`, `eval(` and similar in any `js/` module;
- images only from `/customize` itself, `data:` URLs or the configured image hosts. The photo preview is the customer's own file as a `data:` URL; the upload's signed `preview_url` is never shown. The design's artwork and mockup links are used only when they are a same-origin path or an `https:` URL.

## Structure

| File | Role |
| --- | --- |
| `index.html` | Shell: header, status (`aria-live="polite"`), genre group, gallery list, selection summary. Text comes from `copy.pl.js` via `data-copy` |
| `css/customizer.css` | Dark, mobile-first, system fonts, visible focus |
| `js/copy.pl.js` | Every visible string, genre labels, badge labels (Polish) |
| `js/api.js` | `listTemplates(fetchFn)`: same-origin fetch with a 10 s timeout; drops rows without `id` or `genre`; maps the DTO (text fields and tee colours included). `uploadPhoto(blob, {xhrFactory, onProgress})`: `XMLHttpRequest` for upload progress, 120 s timeout. `createDesign(body, fetchFn)`: 10 s timeout; sends `owner_token`; `201` or `200` (a replay) is success. `startGeneration({designId, ownerToken, key})` (`202`; `Idempotency-Key`), `getJob`, `getDesign` (status, attempts, cooldown, preview links, tee colour), `patchDesignPhoto` (a new photo puts the design back in `draft`; returns the design's cooldown) and `approveDesign`: `Authorization: Bearer` only, 10 s timeout. Errors are `ApiError` with `kind` `network` (including timeout) or `server`, plus `status`, `code`, `field`, `reason`, `retryAfter` (JSON `retry_after`, else the `Retry-After` header) and `jobId` from the response |
| `js/texts.js` | Pure: the server's text rules (normalize on Go's `unicode.IsSpace`, option match folded one character at a time like `strings.EqualFold`, `not_an_option`, `too_long`, charsets `ascii` / `latin` / `latin_polish`). Blocked words are not checked here |
| `js/errors.js` | Pure: upload and create errors to copy keys; `fieldMessage` for a field and reason |
| `js/photo.js` | `fitWithin` and `photoPlan` (pure); `preparePhoto` reads the file, refuses a short edge under 256 px (before or after the shrink), and redraws photos over 2048 px or 5 MiB, or not JPEG/PNG, as JPEG 0.9 on white |
| `js/form.js` | DOM wiring of the design form. `mountForm(root, template, {storage, onBusy, api, timers})`: `onBusy` lets `main.js` lock "Zmień" and the design buttons during a save or while a photo is prepared. Keeps the pending create in `sessionStorage` until it is answered and replays it after a reload; a saved design opens the progress view. Also the "Zmień zdjęcie" panel (`changePhotoInto`: upload, then `PATCH`) |
| `js/generation.js` | Pure: job status to phase (`queued`, `creating`, `checking`, `succeeded`, `failed`), a failed job to its copy and actions (`failureOutcome`), the poll delay (`nextPollDelay`: at least `retry_after`, backoff 1/2/4/8 s capped at 10 s, ±20 % jitter), the slow notice after 3 min |
| `js/preview.js` | The design's two pictures, "Na koszulce" (mockup) and "Grafika" (artwork on the tee's colour). Each picture has its own state; one that does not load (links last 60 s) gets fresh links once, then "Wczytaj ponownie". Reports whether the artwork is on screen: approve is enabled only then. A refresh is checked against the pictures on screen first; one for a design that moved on or expired hands over to that flow. Each new set gets new `<img>` elements, so a new result never shows the previous one; "Wczytujemy podgląd…" until the artwork loads |
| `js/progress.js` | DOM wiring of the progress view. `mountProgress(root, {store, api, timers, …})`: starts generation with a stored `Idempotency-Key`, polls the job, resumes after a reload (no second attempt), words failures with "Spróbuj ponownie" (cooldown countdown, attempts left) or "Zmień zdjęcie"; ends at "Podgląd gotowy" with the pictures, "Zatwierdź projekt" (an inline confirmation that the artwork is final; one request however often pressed) and "Wygeneruj ponownie" while attempts remain (also with a confirmation: the current artwork is replaced for good); an approved or ordered design shows the locked approved view. Requests that fail in a row say so, offer "Zacznij od nowa" after 3 and stop after 8 with a view that keeps the design (offline, it carries on when the connection returns); a `409` that names no running job re-reads the design instead of starting anew |
| `js/catalog.js` | Pure: genre labels with fallback, genre list sorted by Polish label, filter, badges |
| `js/token.js` | `newOwnerToken()`: 32 bytes from `crypto.getRandomValues`, base64url; minted per upload so a retried save gets its design back (C3b) |
| `js/state.js` | `{genre, templateId}` in `sessionStorage` under `metaldogs.customizer.v1`; tolerates storage that throws; `reconcile` with the fetched list; `selectGenre` (keeps the chosen design), `selectTemplate`, `clearTemplate`. The created design `{designId, ownerToken, templateId, jobId, generateKey}` under `metaldogs.design.v1` (`loadDesign`, `saveDesign`, `updateDesign`, `clearDesign`); the pending create `{templateId, uploadId, ownerToken, texts, teeColour}` under `metaldogs.pending.v1` (`loadPending`, `savePending`, `clearPending`) |
| `js/main.js` | DOM wiring and rendering only; mounts the form for the chosen design |
| `test/*.test.js` | Node built-in test runner; no browser. `form.test.js` and `progress.test.js` drive the page on a small fake DOM (`test/fakedom.js`) through `test/harness.js` (fake API that records calls, fake timers) |
| `e2e/smoke.mjs`, `e2e/png.mjs` | Opt-in page smoke in headless Chrome (not embedded, not run by `node --test`) |

A new badge value (a template author adds a `background_hint` or `lighting_hint`) needs one label line in `copy.pl.js`; an unknown value shows no badge.

## Screens and the API

| Screen | API |
| --- | --- |
| Gallery (S1): genres, templates, selection | `GET /api/customizer/templates` (one request on load; genre filtering is client-side) |
| Design form (S2): tee colour, texts, photo, save | `POST /api/customizer/uploads`, then `POST /api/customizer/designs` |
| Preview and approve (S4): pictures, regenerate, approve | `GET /api/customizer/designs/{id}` (preview links), `POST /api/customizer/designs/{id}/generate`, `POST /api/customizer/designs/{id}/approve` |
| Progress (S3): generate, poll, resume, failure, change photo | `POST /api/customizer/designs/{id}/generate`, `GET /api/customizer/generation-jobs/{id}`, `GET /api/customizer/designs/{id}`, `PATCH /api/customizer/designs/{id}` |

Later screens (S5) add rows here.

## Tests

```bash
cd storefront && node --test      # Node 22.7+; runs test/*.test.js
go test ./storefront/ -count=1    # runs the same node tests and checks the embedded files
```

The `.js` files are ES modules without a `package.json`; Node finds that by syntax detection, on by default from 22.7 (earlier 22.x fails with "Cannot use import statement outside a module"). The Go test reads every file under `test/`, `js/`, `css/` and `e2e/` before it starts node, so `go test`'s result cache re-runs it when any of them changes. `go test ./storefront/` fails when `node` is missing or older than 22.7, so `scripts/ci/unit.sh` runs the page tests in CI without a separate step. `main.js` and `preparePhoto` (canvas) are covered by the opt-in page smoke below, not by `node --test`.

### Page smoke (opt-in)

```bash
# ./app dev running with the plugin on, templates published, a preview token set,
# the storefront on (frontend.enabled) and the tee seeded, published and stocked
MD_E2E_BASE_URL=http://localhost:8080 MD_E2E_PREVIEW_TOKEN=<token> node storefront/e2e/smoke.mjs
```

It starts headless Chrome (`MD_E2E_CHROME`, default `google-chrome`) at 390×844 and drives it over the DevTools protocol with Node's built-in `WebSocket`. It checks the empty-form errors, a blocked name, a save with a 3000×2000 photo (shrunk in the browser; the upload is held to check the form stays locked), generation with the fake provider (the first job poll is cut and the page reloaded: it must reach "Podgląd gotowy" on the same attempt), both pictures loaded, one regenerate through its confirmation (after the cooldown) into new picture elements, approve through the confirmation and the locked approved view after a reload, then a size and "Dodaj do koszyka" on the approved design, landing on the Shopanda `/cart` page with a line that says "Projekt: Burek", a second save after "Zacznij od nowa" whose create answer is lost once, and a failed job (one poll answered with a `failed` job, since the fake provider cannot be told to fail) showing its reason and "Spróbuj ponownie". Any console error or CSP violation fails it. `MD_E2E_SCREENSHOTS=<dir>` keeps full-page screenshots. It creates real designs and uploads in the database it runs against. It is not in CI: it needs Chrome and a running app.

The cart step needs the tee on sale: `metaldogs:catalog-seed`, then product `mdogs-tee` set to `active` and stock above zero (the SQL is in [`docs/runbooks/local-development.md`](../docs/runbooks/local-development.md)); otherwise it stops with "the tee is not on sale". `/cart` is the Shopanda storefront page, so `frontend.enabled` must be true. The page and its modules are about 22 requests on a cold load, above the default rate-limit burst of 20 for one address; run the app with the `/customize/` rate-limit entry from `configs/config.example.product.yaml` (it moves the page's module files to their own bucket), or the return to the page after the cart fails with `429`.

## Local preview

See [`docs/runbooks/local-development.md`](../docs/runbooks/local-development.md): load and publish the templates, set a preview token, open `/customize?preview=<token>`.
