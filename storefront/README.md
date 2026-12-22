# storefront

Metal Dogs customizer UI: plain HTML, CSS and ES modules. No framework, bundler, `package.json` or npm dependency ([ADR-0002](../docs/adr/0002-storefront-customizer-and-shopanda-checkout.md)).

## Browser support

Safari 15.4+ (iOS 15.4+), Chrome 93+, Firefox 92+: the floor set by `Object.hasOwn` and `Error` `cause`. `AbortSignal.timeout` (Safari 16, Chrome 103) is used when present, with an `AbortController` fallback, so older supported browsers still get the 10 s timeout. Device testing is S6.

## How it is served

`embed.go` embeds `index.html`, `css/` and `js/` (not `test/`, not this README). `cmd/api/register_products.go` passes them to the plugin with `metaldogs.WithCustomizerFiles(storefront.Files)`, and the plugin serves them at `/customize` on the shop origin. The page is hidden unless `plugins.metaldogs.customizer_public` is true, or the request carries `?preview=<customizer_preview_token>` (once; it sets a cookie and redirects without the token). Details: [`plugins/metaldogs/README.md`](../plugins/metaldogs/README.md#customizer-page-s1).

Every response carries `Content-Security-Policy: default-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'`. So:

- no inline `<script>`, `<style>`, `style=""` or `on…=` handlers (a node test checks `index.html`);
- no `http://`, `https://` or `//host` URL in `index.html`, `css/` or `js/` (a node test walks them);
- API strings are set with `textContent`, never as HTML: a node test fails on `innerHTML`, `insertAdjacentHTML`, `DOMParser`, `srcdoc`, `javascript:`, `eval(` and similar in any `js/` module;
- images only from `/customize` itself or `data:` URLs (C1b adds the storage host).

## Structure

| File | Role |
| --- | --- |
| `index.html` | Shell: header, status (`aria-live="polite"`), genre group, gallery list, selection summary. Text comes from `copy.pl.js` via `data-copy` |
| `css/customizer.css` | Dark, mobile-first, system fonts, visible focus |
| `js/copy.pl.js` | Every visible string, genre labels, badge labels (Polish) |
| `js/api.js` | `listTemplates(fetchFn)`: same-origin fetch with a 10 s timeout; drops rows without `id` or `genre`; maps the DTO; errors are `ApiError` with `kind` `network` (including timeout) or `server` |
| `js/catalog.js` | Pure: genre labels with fallback, genre list sorted by Polish label, filter, badges |
| `js/state.js` | `{genre, templateId}` in `sessionStorage` under `metaldogs.customizer.v1`; tolerates storage that throws; `reconcile` with the fetched list; `selectGenre` (keeps the chosen design), `selectTemplate`, `clearTemplate` |
| `js/main.js` | DOM wiring and rendering only |
| `test/*.test.js` | Node built-in test runner; no DOM |

A new badge value (a template author adds a `background_hint` or `lighting_hint`) needs one label line in `copy.pl.js`; an unknown value shows no badge.

## Screens and the API

| Screen | API |
| --- | --- |
| Gallery (S1): genres, templates, selection | `GET /api/customizer/templates` (one request on load; genre filtering is client-side) |

Later screens (S2–S5) add rows here.

## Tests

```bash
cd storefront && node --test      # Node 22.7+; runs test/*.test.js
go test ./storefront/ -count=1    # runs the same node tests and checks the embedded files
```

The `.js` files are ES modules without a `package.json`; Node finds that by syntax detection, on by default from 22.7 (earlier 22.x fails with "Cannot use import statement outside a module"). The Go test reads every file under `test/`, `js/` and `css/` before it starts node, so `go test`'s result cache re-runs it when any of them changes. `go test ./storefront/` fails when `node` is missing or older than 22.7, so `scripts/ci/unit.sh` runs the page tests in CI without a separate step. There is no browser E2E yet, so `main.js` (DOM wiring) has no automated test: S1 was checked by hand in headless Chrome at a phone width, including the error and retry state (see [CR-46](../docs/cr-rounds/CR-46-s1-shell-gallery.md)). An opt-in page smoke E2E comes with S2, which has a flow to drive.

## Local preview

See [`docs/runbooks/local-development.md`](../docs/runbooks/local-development.md): load and publish the templates, set a preview token, open `/customize?preview=<token>`.
