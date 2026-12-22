# S1 · Customizer shell and gallery — design

- Date: 2026-12-22
- Slice: `S1` ([ROADMAP](../../ROADMAP.md) track S)
- Decides: [ADR-0002](../../adr/0002-storefront-customizer-and-shopanda-checkout.md) serving choice (moves it to Accepted with E3 already closed)

## Intent

S1 is the first customer-facing screen of Metal Dogs. It is a hidden page at `/customize`. On a phone, a tester picks a music genre, browses the published designs for it, and chooses one. Everything before it (templates API C1, designs, generation) already works through the API; nothing yet shows it. S1 is the start of the M2 walking skeleton.

S1 ends when a design is chosen. The design form (colour pair, dog's name, bottom title, photo) is S2.

## Goals

- `/customize` serves a mobile-first page from the same origin as the shop.
- The page lists genres built from the published templates, then a gallery for the chosen genre.
- Each card shows a placeholder image, the template's Polish display title, and photo-requirement badges.
- Choosing a card records the choice. A reload returns to the same genre and choice.
- The page is unreachable unless `customizer_public` is on or the request carries the preview token.
- The frontend test tooling choice is made and written down (`storefront/README.md`), as §7 of the roadmap requires.

## Non-goals

- The design form, uploads, generation, preview (S2–S4).
- Real thumbnails. `thumbnail_url` stays `null`; cards use a placeholder.
- Languages other than Polish (track I). The data format leaves room for them.
- A browser end-to-end test in CI. It comes when there are more screens.
- Branding and visual polish (S6).
- The colour pair, bottom title, and tee colour work (G2b, G6, C8, E7; [ADR-0010](../../adr/0010-tee-colour-pairs-and-design-texts.md)). The gallery is colour-neutral.

## Anti-goals

S1 has failed, even if the page works, if:

- the page is reachable in production while `customizer_public` is off and no preview token is presented;
- the page loads anything from another origin (fonts, CDNs, analytics);
- a framework, bundler, or npm runtime dependency is added (ADR-0002);
- adding a template needs a frontend change. A new genre may need one line of Polish copy; without it the page still works (fallback label).

## Constraints found in the code

- **Import boundary.** Plugins may import only `pkg/*` and their own subpackages (`plugins/plugin_imports_test.go`, PR-1552). `go:embed` cannot reach outside the package directory.
- **Layout.** [ADR-0001](../../adr/0001-metal-dogs-as-shopanda-external-plugin.md) (Accepted) puts the customizer in the root `storefront/`, and its compliance line treats `storefront/` as a product tree like `plugins/metaldogs/` and `docs/`. `.github/scripts/check-upstream-deviations.sh` does not ignore `storefront/` yet: it lists `storefront/.gitkeep` and `storefront/README.md` as deviation rows. Every new file there would otherwise need a row.
- **Registration.** `cmd/api/register_products.go` is product-owned and may import anything. It registers `pluginsdk.Adapt(metaldogs.New())`. `New()` takes no arguments today.
- **Public routes.** `pluginsdk.Host.RegisterPublicRoute(pattern, handler, opts...)`, with `pluginsdk.NoCache()`. Existing customizer API routes use it via `mountCustomizerRoute`.
- **Settings.** `plugins.metaldogs.*` arrive as strings (`Host.ConfigValue` / Extra map). Booleans use `parseSettingBool` (`1/true/yes`, `0/false/no`). Secrets have an env override `SHOPANDA_PLUGINS_METALDOGS_<KEY>` and are documented in `configs/config.example.product.yaml` (see `thumbnail_signing_key`: at least 32 characters, value never in errors).
- **Templates API (C1).** `GET /api/customizer/templates` returns published templates with `id`, `slug`, `genre`, `style_category`, `version`, `photo_requirements {pose, background_hint, lighting_hint}`, `text_fields`, `output_config`, `thumbnail_url` (always `null`). There is no display name and no genre list endpoint. Responses are `no-store`.
- **Template versions.** The content hash covers the definition fields; a changed file loads as version N+1 `draft`; versions are immutable and designs pin a version ([runbook](../../runbooks/template-publishing.md)).
- **Tooling.** CI runs Node 22 (`.github/workflows/ci.yml`); Node 24 is installed locally. Tests use only Node 22 features. No `package.json` exists.
- **NoCache patterns.** `NoCache()` is refused on `GET /customize/{path...}` (`validateNoCachePattern` in `internal/platform/plugin/public_routes.go`). Registering `GET /customize` with `NoCache()` puts the `/customize` prefix on the no-store list, which covers the subtree.

## Approaches considered

| Approach | Trade-off | Outcome |
| --- | --- | --- |
| **A. Plugin serves files embedded in the binary** | One deploy; same origin; gate in Go next to other plugin settings; local dev equals production. Needs the files passed in from `cmd/api` | **Chosen** (owner, 2026-12-22) |
| B. Reverse proxy serves `storefront/` | No Go change, but the gate lives in proxy config, local dev needs the proxy, one more thing per environment | Rejected |
| C. Shopanda theme page via SSR templates and UI slots | ADR-0002 already rejects it: a multi-step flow needs its own page and state | Rejected |

Within A, where the files live:

| Option | Outcome |
| --- | --- |
| Root `storefront/` with a tiny Go package that embeds the files; `cmd/api` passes them to the plugin | **Chosen**: keeps ADR-0001's layout; the import boundary holds because only `cmd/api` imports it |
| Move the files under `plugins/metaldogs/` | Rejected: contradicts Accepted ADR-0001 decision 5 for a tooling reason |

Gallery content (owner's choice B, 2026-12-22): a display title in the template, placeholder image. Title format (owner, 2026-12-22): a language map with only `pl` required.

## Design

### 1. Template display title (backend)

- Template YAML gains `title`, a map from language code to text: `title: { pl: "Portret z przodu" }`.
- Domain `Template` gains `Title map[string]string`. `Validate` requires a non-empty `pl` (trimmed, at most 60 characters). Keys must match `^[a-z]{2,3}$`; every value must be non-empty and at most 60 characters.
- `title` is part of the content hash, so editing it loads a new version. That matches the rule that versions are immutable.
- Migration `019`: `metaldogs_templates.title JSONB NOT NULL DEFAULT '{}'`. Expand-only. Rows loaded before it have `{}`.
- The store writes and reads it. The public projection (`ListPublished`, `GetPublishedByID`) selects it.
- The public DTO gains `"title": "<pl text>"` (a string). When the stored map has no `pl` (an old row), the DTO uses the slug. A `lang` parameter is track I.
- **Rollout.** No published template exists yet (C1, G2: everything loads as `draft`). Because the hash changes, the next `metaldogs:templates load` creates version N+1 drafts. A database that does have published rows keeps showing the slug (DTO fallback) until an operator runs `load` and `publish` for each slug; the template runbook gets that step. `Validate` now needs `title.pl`, so a template file kept outside the repo must gain one before it loads. *(Builder call; settled from C1/G2.)*
- The five YAMLs under `plugins/metaldogs/templates/` get Polish titles. Proposed (owner may edit): `head-front-blackmetal` "Portret z przodu", `head-angle-thrash` "Portret pod kątem", `profile-deathmetal` "Sylwetka z profilu", `long-name-polish` "Długie imię", `short-name-punk` "Krótkie imię".

### 2. Serving and the gate (backend)

- New Go package at the repo root, `storefront` (`storefront/embed.go`), exporting `Files fs.FS`: the embedded `index.html`, `css/`, `js/`. Tests and the README are not embedded.
- `metaldogs.New(opts ...Option)` with `WithCustomizerFiles(fs.FS)`. `register_products.go` passes `storefront.Files`. Without the option (tests, CLIs) the page routes are not registered. Existing callers of `New()` keep compiling.
- Routes, registered in Init only when the plugin is enabled and files were given: `GET /customize` (serves `index.html`, registered with `pluginsdk.NoCache()`) and `GET /customize/{path...}` (serves the file; unknown path 404; registered without options, because the `/customize` prefix from the first route already makes it no-store).
- New settings:
  - `plugins.metaldogs.customizer_public` (bool, default false).
  - `plugins.metaldogs.customizer_preview_token` (secret, env `SHOPANDA_PLUGINS_METALDOGS_CUSTOMIZER_PREVIEW_TOKEN`, no default). When set it must be at least 32 characters or Init fails, without the value in the error. Absent means no preview access.
- The gate runs on every `/customize` request, including CSS and JS:
  - `customizer_public` true: serve.
  - Otherwise, `?preview=<token>` equal to the configured token (constant-time compare): serve, and set cookie `md_customizer_preview` = SHA-256 hex of the token, `Path=/customize`, `HttpOnly`, `SameSite=Lax`, `Secure` when the request is https.
  - Otherwise, that cookie equal to the hash of the configured token: serve.
  - Otherwise `404` with the same body as an unknown path. A configured-but-wrong token and no token look the same.
- Every `/customize` response carries `Content-Security-Policy: default-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'` and `X-Content-Type-Options: nosniff`. (As shipped after review: `form-action` added in PR #73; `img-src https:` dropped in PR #74 because the S1 page loads no images. C1b widens `img-src` to the storage host.)
- `/api/customizer/*` keeps its current access (plugin enabled). The gate hides the page, not the API; the API is already dark behind the plugin switch.
- `.github/scripts/check-upstream-deviations.sh` adds `storefront` to its ignored trees and drops the two `storefront/` rows. `docs/architecture/overview.md` matches (ignored-trees sentence and deviation table).

### 3. The page (frontend)

Files under `storefront/` (plain ES modules, no build step):

| File | Role |
| --- | --- |
| `index.html` | Shell: header, genre area, gallery area, status area; loads `js/main.js` as a module |
| `css/customizer.css` | Mobile-first dark styles; system font stack; no external assets |
| `js/api.js` | `listTemplates(fetchFn)`: same-origin `GET /api/customizer/templates`; maps the DTO to view models; errors become `{kind: "network"|"server"}` |
| `js/catalog.js` | Pure functions: genres from templates, filter by genre, badge list from `photo_requirements` |
| `js/state.js` | Load/save `{genre, templateId}` in `sessionStorage` under `metaldogs.customizer.v1`; reconcile with the fetched list |
| `js/copy.pl.js` | Every visible string, genre labels, badge labels |
| `js/main.js` | Wires DOM events to the pure modules; renders |

Behaviour:

- One request on load: all published templates. Genre filtering is client-side.
- Genres are the distinct `genre` values, sorted by their Polish label. The label comes from `copy.pl.js` (`black_metal` "Black metal", `thrash` "Thrash metal", `death_metal` "Death metal", `punk` "Punk"). An unknown code falls back to the code with `_` as space and the first letter upper-cased ("Black metal").
- Before a genre is chosen, the gallery shows nothing and a prompt to pick one. One genre only: still shown as a choice (no auto-select) so the screen behaves the same as the catalog grows.
- Card: placeholder block, title, badges, "Wybierz" button. Badges:
  - pose (domain `AllowedPoses`): `head_front` "Głowa z przodu", `head_angle` "Głowa pod kątem", `full_body_profile` "Cała sylwetka z profilu", `full_body_front` "Cała sylwetka z przodu"; `other` adds no pose badge;
  - hints are free text in the domain; the values in use get labels: `background_hint` `plain` "Gładkie tło"; `lighting_hint` `even` "Równe światło", `directional` "Światło z boku", `harsh` "Mocne światło";
  - an unknown hint adds no badge. A template author who adds a new hint value adds one label line. *(Builder call.)*
- Choosing a card marks it selected and shows "Wybrano: <title>" with "Zmień". There is no next step yet; the copy says the next step is coming.
- Browsing another genre keeps the choice: "Wybrano: <title>" stays and only "Zmień" clears it. On reload the open genre is restored; if it is no longer published, the chosen design's genre opens. *(Builder call after review, PR #74; [CR-46](../../cr-rounds/CR-46-s1-shell-gallery.md).)*
- States: loading; error with "Spróbuj ponownie" (retries the request); empty list ("Brak dostępnych projektów"); a genre with no templates cannot occur (genres come from templates).
- Reload: restores genre and selection when the template is still published (the selection may belong to another genre than the open one); a stored id no longer in the list clears the selection and keeps the genre if it still exists.
- Accessibility baseline (hardening is S6): genre buttons with `aria-pressed`; gallery is a list; visible focus; status area is `aria-live="polite"`; buttons are real `<button>` elements.

### 4. Tests

- Node built-in runner, no dependencies: `node --test storefront/test/`. Covers `api.js` mapping and error kinds (injected `fetchFn`), `catalog.js` (genres, labels, fallback, badges, filtering), `state.js` (save, load, reconcile; injected storage).
- A node test scans `storefront/js` and `index.html` for absolute `http://` or `https://` URLs and fails on any (ADR-0002 compliance).
- Go: gate table (public on; off with no token 404; right token 200 and cookie set; cookie 200; wrong token 404; wrong cookie 404; token setting absent and `?preview=` given 404); short token fails Init; route absent without files and when the plugin is disabled; CSP and nosniff on 200 and 404; embedded files include `index.html`.
- Go: title validation table, hash changes with title, migration, store round trip, DTO `title` and slug fallback.
- CI: `go test ./storefront/` runs `node --test` inside `storefront/` (fatal when node is missing), so `scripts/ci/unit.sh` covers it on the job's Node 22 with no `ci.yml` step. `AGENTS.md` lists the command.

### 5. Delivery

Three PRs, each runnable and dark:

1. **Template title.** Migration `019`, domain, store, DTO, five YAMLs, `api.md`, `domain-model.md`, template runbook.
2. **Serving and gate.** `storefront/embed.go` with a placeholder `index.html`, `New(opts...)`, routes, settings, headers, deviation checker and overview, config example, local-development runbook (how to open the preview).
3. **The page.** HTML, CSS, JS, node tests, CI step, `AGENTS.md`, `storefront/README.md` (structure, test tooling, screen-to-API map), ADR-0002 Accepted, ROADMAP S1 done, CR record.

The ROADMAP S1 card asks for thumbnails and a page-level smoke E2E. PR 3 rewrites the card to what ships: title and placeholder. It adds a proposed slice `C1b · Template thumbnails` (ingest an image per template, `thumbnail_url` becomes a signed URL), required before `customizer_public` is turned on in production, so in M3. The opt-in smoke E2E moves to S2, where there is a flow to drive. *(Builder call.)*

### Safe delivery and rollback

`customizer_public` defaults off and the token has no default, so production serves 404 at `/customize`. Rollback: turn `customizer_public` off or remove the token. Migration `019` is expand-only.

## Left to the builder

- Exact CSS, spacing, and placeholder look within "plain dark, mobile-first, system fonts".
- Final wording of status messages in `copy.pl.js` (Polish, short).
- Whether the Go gate is a middleware in the plugin root or in `httpapi`.
- Card grid breakpoints.
- How `index.html` references assets (`/customize/css/...` absolute paths are fine).
