# S1 Customizer Shell and Gallery Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A hidden, mobile-first `/customize` page where a tester picks a genre, browses published templates by their Polish title, and chooses one.

**Architecture:** Three PRs. PR 1 adds a `title` language map to templates (domain, migration 019, store, public DTO). PR 2 embeds root `storefront/` files through `cmd/api` into the plugin, which serves them at `/customize` behind `customizer_public` or a preview token. PR 3 is the page: plain ES modules, tested with `node --test` run from a Go test.

**Tech Stack:** Go 1.26, PostgreSQL (plugin migrations), `net/http` + `io/fs` + `embed`, vanilla JS ES modules, Node 22 built-in test runner.

**Spec:** [`docs/superpowers/specs/2026-12-22-s1-shell-gallery-design.md`](../specs/2026-12-22-s1-shell-gallery-design.md)

## Global Constraints

- Production `plugins/metaldogs` imports only `pkg/*` and its own subpackages (`go test ./plugins/ -run ImportBoundary`).
- No framework, bundler, `package.json`, or npm dependency under `storefront/` (ADR-0002).
- The page never loads anything from another origin. No absolute `http://` / `https://` URL in `storefront/index.html` or `storefront/js/`.
- Node tests use only Node 22 features (CI `setup-node` is `"22"`).
- `customizer_public` defaults to false. `customizer_preview_token` has no default; when set it is at least 32 characters, and Init errors never contain its value.
- Every visible string is Polish and lives in `storefront/js/copy.pl.js`.
- Migrations are expand-only. Plugin migrations live in `plugins/metaldogs/migrations/NNN_*.sql`.
- Each PR: `bash scripts/ci/unit.sh`, `go test ./plugins/ -run ImportBoundary -count=1`, `SHOPANDA_TEST_DSN=… go test ./plugins/metaldogs/... -count=1`, `bash .github/scripts/check-upstream-deviations.sh`, `bash .github/scripts/check-product-docs-links.sh`, `SHOPANDA_PLATFORM=1 bash scripts/ci/docs-policy.sh` all pass.
- PR titles and descriptions follow the owner's Polish template (`typ(zakres): [S1] …`).

## Review Focus

- A request for a directory (`/customize/js/`) must be `404`, never a directory listing. Test in Task 6.
- Path traversal (`/customize/../go.mod`, `/customize/..%2fgo.mod`) must be `404`. Test in Task 6.
- A tester who opened `?preview=<token>` once must also get the page's CSS and JS (`/customize/js/main.js`) with the cookie alone. Test in Task 6.
- `sessionStorage` that throws (Safari private mode, storage disabled) must not break the page; state just isn't kept. Test in Task 8.
- A template title containing `<b>` or `&` must show as text, never as HTML. Test in Task 9.

---

## PR 1 — Template display title

Branch: `feature/s1-shell-gallery` (already holds the spec; add this plan to its first commit set).

### Task 1: Title in the template domain

**Files:**
- Modify: `plugins/metaldogs/domain/template.go` (struct `Template`, `FileDefinition`, `ToTemplate`, `Validate`, `hashPayload`, `ContentHashDigest`)
- Test: `plugins/metaldogs/domain/template_test.go`

**Interfaces:**
- Produces: `Template.Title map[string]string`; `FileDefinition.Title map[string]string` (`json:"title" yaml:"title"`); `const MaxTitleLength = 60`.

- [ ] **Step 1: Write the failing tests**

`TestTemplate_Validate_Title` (table, each case starts from the existing valid fixture in this file):
- `pl` missing → error containing `title.pl required`
- `pl` `"   "` → same error
- `pl` 61 runes (`strings.Repeat("ą", 61)`) → error containing `title.pl`
- `pl` 60 runes → no error
- extra key `"PL"` or `"pol1"` → error containing `title language`
- extra key `en` with empty value → error containing `title.en`
- `{"pl": "Portret z przodu", "en": "Front portrait"}` → no error

`TestTemplate_ContentHash_TitleChanges`: two otherwise equal templates with `pl` "A" and "B" have different `ContentHashDigest()`; the same title twice hashes equal.

`TestFileDefinition_ToTemplate_TrimsTitle`: `{"pl": "  Portret  "}` → `Title["pl"] == "Portret"`.

- [ ] **Step 2: Run to verify they fail**

Run: `go test ./plugins/metaldogs/domain/ -run 'Title' -count=1`
Expected: FAIL (compile error: unknown field `Title`).

- [ ] **Step 3: Implement**

Add the fields. `ToTemplate` copies `Title` with keys and values trimmed (nil stays nil). `Validate` checks: `pl` present and non-empty after trim; every key matches `^[a-z]{2,3}$`; every value non-empty after trim and `utf8.RuneCountInString <= MaxTitleLength`. `hashPayload` gains `Title map[string]string \`json:"title"\`` (encoding/json sorts map keys, so the hash is stable). `NormalizeForHash` turns a nil `Title` into an empty map.

- [ ] **Step 4: Run to verify they pass**

Run: `go test ./plugins/metaldogs/domain/ -count=1`
Expected: PASS. Existing fixtures that now fail `Validate` because they lack `title.pl` get `Title: map[string]string{"pl": "Test"}` in this file only.

- [ ] **Step 5: Commit**

`git commit -m "Give templates a display title map with Polish required."`

### Task 2: Store and public DTO

**Files:**
- Create: `plugins/metaldogs/migrations/019_template_title.sql`
- Modify: `plugins/metaldogs/adapters/postgres/template_store.go` (`InsertDraft`, `templateColumns`, `scanTemplate`, `publicTemplateColumns`, `scanPublishedTemplate`)
- Modify: `plugins/metaldogs/ports/published.go` (`PublishedTemplate`, `PublishedFromDomain`)
- Modify: `plugins/metaldogs/httpapi/templates.go` (`PublicTemplate`, `toPublicTemplate`)
- Test: `plugins/metaldogs/adapters/postgres/template_store_test.go`, `plugins/metaldogs/httpapi/templates_test.go`

**Interfaces:**
- Consumes: `domain.Template.Title` (Task 1).
- Produces: `ports.PublishedTemplate.Title map[string]string`; JSON field `"title"` (string) on `httpapi.PublicTemplate`.

- [ ] **Step 1: Write the failing tests**

`TestTemplateStore_TitleRoundTrip` (DSN): insert a draft with `Title{"pl":"Portret z przodu","en":"Front portrait"}`, read it back through the store read path the existing tests in this file use → equal map.

`TestTemplateStore_PublishedTitle` (DSN): publish it; `ListPublished(ctx, "")` and `GetPublishedByID` return `Title["pl"] == "Portret z przodu"`.

`TestListTemplates_Title` (httpapi, existing fake catalog): response JSON for a template with `pl` "Portret z przodu" has `"title":"Portret z przodu"`.

`TestGetTemplate_TitleFallsBackToSlug`: a published template with an empty `Title` returns `"title":"<slug>"`.

- [ ] **Step 2: Run to verify they fail**

Run: `SHOPANDA_TEST_DSN=… go test ./plugins/metaldogs/adapters/postgres/ ./plugins/metaldogs/httpapi/ -run 'Title' -count=1`
Expected: FAIL (unknown field / missing column).

- [ ] **Step 3: Implement**

Migration body, exactly:

```sql
-- Display title per language (S1). Only pl is required by the domain.
-- Tracked as plugin:metaldogs:019_template_title.sql
ALTER TABLE metaldogs_templates
    ADD COLUMN title jsonb NOT NULL DEFAULT '{}'::jsonb;
```

Store: `title` is marshalled like the other JSONB columns and added to `templateColumns`, the `INSERT`, and `publicTemplateColumns` (the public projection still omits prompts, model parameters, hash, asset ids, file paths). `toPublicTemplate` sets `Title` to `Title["pl"]` trimmed, or `Slug` when that is empty.

- [ ] **Step 4: Run to verify they pass**

Run: `SHOPANDA_TEST_DSN=… go test ./plugins/metaldogs/... -count=1`
Expected: PASS, including the existing secret-omission tests in `templates_test.go`.

- [ ] **Step 5: Commit**

`git commit -m "Store the template title and return the Polish title on the public templates API."`

### Task 3: Titles in the YAMLs, docs, PR 1

**Files:**
- Modify: `plugins/metaldogs/templates/{head-front-blackmetal,head-angle-thrash,profile-deathmetal,long-name-polish,short-name-punk}.yaml`
- Modify: `docs/architecture/api.md` (Templates C1: DTO example gets `"title": "Portret z przodu"`; one line on the slug fallback)
- Modify: `docs/architecture/domain-model.md` (Template: `title` map, `pl` required, ≤ 60, part of content hash)
- Modify: `docs/runbooks/template-publishing.md` (title is required; editing it loads a new version; rollout: run `load` then `publish` per slug where published rows exist)

- [ ] **Step 1:** Add `title: { pl: "…" }` under `slug:` in each YAML: "Portret z przodu", "Portret pod kątem", "Sylwetka z profilu", "Długie imię", "Krótkie imię" (same order as the file list).
- [ ] **Step 2:** Run `./app metaldogs:templates validate -file <each file>` (with the local DSN). Expected: each exits 0.
- [ ] **Step 3:** Update the three docs.
- [ ] **Step 4:** Run the Global Constraints check list. Expected: all pass.
- [ ] **Step 5:** Commit (`Add Polish titles to the five templates and document the title field.`), push, open PR 1 into `main`.

---

## PR 2 — Serving `/customize` behind the gate

Branch: `feature/s1-customizer-serving` from `main`. Independent of PR 1.

### Task 4: Gate settings

**Files:**
- Modify: `plugins/metaldogs/settings.go`
- Test: `plugins/metaldogs/settings_test.go`

**Interfaces:**
- Produces: `Settings.CustomizerPublic bool`; `Settings.CustomizerPreviewToken string`; `const customizerPreviewTokenMinLen = 32`.

- [ ] **Step 1: Write the failing test**

`TestSettings_CustomizerGate` (table over `SettingsFrom`):
- nothing set → `CustomizerPublic == false`, token `""`, no error
- `customizer_public: "true"` → true; `"maybe"` → error containing `customizer_public`
- `customizer_preview_token` 32 chars → kept (trimmed)
- 31 chars → error containing `customizer_preview_token must be at least 32 characters`; error text does not contain the value
- `"   "` → token `""`, no error

- [ ] **Step 2:** `go test ./plugins/metaldogs/ -run TestSettings_CustomizerGate -count=1` → FAIL.
- [ ] **Step 3:** Parse `metalDogsKey("customizer_public")` with `parseSettingBool`, and the token like `parseThumbnailSigningKey`.
- [ ] **Step 4:** Same command → PASS.
- [ ] **Step 5:** Commit (`Add the customizer_public and customizer_preview_token settings.`).

### Task 5: Embedded files and the plugin option

**Files:**
- Create: `storefront/embed.go`, `storefront/index.html` (placeholder: `<!doctype html><html lang="pl"><head><meta charset="utf-8"><title>Metal Dogs</title></head><body><p>Metal Dogs</p></body></html>`), `storefront/embed_test.go`
- Modify: `plugins/metaldogs/plugin.go` (`New`, new `Option`, field `customizerFiles fs.FS`)
- Modify: `cmd/api/register_products.go` (`registerMetalDogs`)
- Test: `plugins/metaldogs/plugin_test.go`

**Interfaces:**
- Produces: package `storefront` with `var Files fs.FS` (backed by `//go:embed index.html`; Task 9 widens it); `type Option func(*Plugin)`; `func WithCustomizerFiles(files fs.FS) Option`; `func New(opts ...Option) *Plugin`; test helper `initMetalDogsWith(t, app, opts ...metaldogs.Option) *metaldogs.Plugin` in `plugin_test.go`.

- [ ] **Step 1: Write the failing tests**

`TestFiles_HasIndex` (`storefront/embed_test.go`): `fs.ReadFile(storefront.Files, "index.html")` succeeds and contains `<html lang="pl">`.

`TestNew_WithCustomizerFiles` (`plugin_test.go`): `metaldogs.New()` and `metaldogs.New(metaldogs.WithCustomizerFiles(fstest.MapFS{...}))` both compile and return a plugin with `Name() == metaldogs.PluginName`.

- [ ] **Step 2:** `go test ./storefront/ ./plugins/metaldogs/ -run 'TestFiles_HasIndex|TestNew_WithCustomizerFiles' -count=1` → FAIL.
- [ ] **Step 3:** Implement. Add `initMetalDogsWith` next to `initMetalDogs` (same body, passes `opts` to `New`). `register_products.go`: `registry.Register(pluginsdk.Adapt(metaldogs.New(metaldogs.WithCustomizerFiles(storefront.Files))))`.
- [ ] **Step 4:** Same command → PASS; `go test ./plugins/ -run ImportBoundary -count=1` → PASS.
- [ ] **Step 5:** Commit (`Embed the storefront files and pass them to the plugin from cmd/api.`).

### Task 6: The gated page handler and routes

**Files:**
- Create: `plugins/metaldogs/httpapi/customizer_page.go`, `plugins/metaldogs/httpapi/customizer_page_test.go`
- Modify: `plugins/metaldogs/plugin.go` (Init mounts the routes)
- Create: `plugins/metaldogs/customizer_routes_test.go`

**Interfaces:**
- Consumes: `Settings.CustomizerPublic`, `Settings.CustomizerPreviewToken`, `Settings.PublicBaseURL` (Task 4), `customizerFiles` (Task 5).
- Produces: `const CustomizerPreviewCookie = "md_customizer_preview"`; `type CustomizerGate struct { Public bool; PreviewToken string; SecureCookie bool }`; `func CustomizerPage(files fs.FS, gate CustomizerGate) http.Handler`; exported route patterns `metaldogs.CustomizerPageRoute = "GET /customize"` and `metaldogs.CustomizerAssetsRoute = "GET /customize/{path...}"`.

- [ ] **Step 1: Write the failing tests**

`TestCustomizerPage_Gate` (table, `fstest.MapFS` with `index.html`, `js/main.js`, `js/` dir), token `strings.Repeat("t", 32)`:

| Gate | Request | Want |
| --- | --- | --- |
| Public | `GET /customize` | 200, body is `index.html` |
| Public | `GET /customize/js/main.js` | 200, `Content-Type` starts `text/javascript` |
| not public, token set | `GET /customize` | 404 |
| not public, token set | `GET /customize?preview=<token>` | 200; `Set-Cookie` `md_customizer_preview=<sha256 hex of token>`, `Path=/customize`, `HttpOnly`, `SameSite=Lax` |
| same, `SecureCookie: true` | same | cookie has `Secure` |
| not public, token set | `GET /customize/js/main.js` with that cookie | 200 |
| not public, token set | `GET /customize?preview=wrong` | 404, same body as no token |
| not public, token set | cookie with wrong hash | 404 |
| not public, token `""` | `GET /customize?preview=<any 32 chars>` | 404 |
| Public | `GET /customize/js/` | 404 (no listing) |
| Public | `GET /customize/../go.mod` and `/customize/..%2fgo.mod` | 404 |
| Public | `GET /customize/missing.css` | 404 |

Every row also asserts `Content-Security-Policy: default-src 'self'; img-src 'self' data: https:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'` and `X-Content-Type-Options: nosniff`.

`TestCustomizerRoutes_Registration` (`customizer_routes_test.go`, uses `testApp` and `initMetalDogsWith`): with files both patterns appear in `app.PublicRoutes()` and InitAll succeeds (proves the NoCache pattern is accepted); without the option neither appears; plugin disabled → neither.

- [ ] **Step 2:** `go test ./plugins/metaldogs/httpapi/ ./plugins/metaldogs/ -run 'Customizer' -count=1` → FAIL.
- [ ] **Step 3: Implement**

`CustomizerPage`: compute `allowed` (Public, or `?preview` equals token via `subtle.ConstantTimeCompare` and then set the cookie, or cookie equals `hex(sha256(token))` via constant-time compare; an empty token never allows). Not allowed → `404` `{"error":"not_found"}`. Path: `/customize` and `/customize/` serve `index.html`; otherwise the `{path}` value, rejected with 404 when `!fs.ValidPath(p)` or it names a directory; serve with `http.ServeFileFS`. Headers are set before the gate so 404s carry them too.

Init, after the existing customizer routes, only when `p.customizerFiles != nil`: `RegisterPublicRoute(CustomizerPageRoute, handler, pluginsdk.NoCache())` and `RegisterPublicRoute(CustomizerAssetsRoute, handler)`. `SecureCookie` is true when `Settings.PublicBaseURL` starts with `https://` (the plugin has no access to the platform's trusted-proxy check).

- [ ] **Step 4:** Same command → PASS.
- [ ] **Step 5:** Commit (`Serve /customize from the embedded files behind customizer_public or a preview token.`).

### Task 7: Deviation checker, docs, PR 2

**Files:**
- Modify: `.github/scripts/check-upstream-deviations.sh` (add `':!storefront'` next to `':!plugins/metaldogs'`; drop the `storefront/.gitkeep` and `storefront/README.md` rows; header comment lists `storefront`)
- Delete: `storefront/.gitkeep`
- Modify: `docs/architecture/overview.md` (ignored-trees sentence adds `storefront/**`; drop the two `storefront/` rows from the deviation table)
- Modify: `configs/config.example.product.yaml` (`customizer_public: false`, `customizer_preview_token:` with the same style of comment as `thumbnail_signing_key`, env `SHOPANDA_PLUGINS_METALDOGS_CUSTOMIZER_PREVIEW_TOKEN`)
- Modify: `docs/runbooks/local-development.md` (open `http://localhost:<port>/customize?preview=<token>`)
- Modify: `plugins/metaldogs/README.md` (settings list)

- [ ] **Step 1:** Make the edits.
- [ ] **Step 2:** `bash .github/scripts/check-upstream-deviations.sh` → `upstream-deviations OK (… 14 listed path(s) …)`.
- [ ] **Step 3:** Manual: `./app dev` with the plugin enabled and a token; `/customize` is 404, `/customize?preview=<token>` shows the placeholder.
- [ ] **Step 4:** Run the Global Constraints check list → all pass.
- [ ] **Step 5:** Commit (`Treat storefront/ as a product tree and document the customizer gate.`), push, open PR 2.

---

## PR 3 — The page

Branch: `feature/s1-customizer-page` from `main` after PR 1 and PR 2 merge.

### Task 8: Pure modules and node tests

**Files:**
- Create: `storefront/js/copy.pl.js`, `storefront/js/catalog.js`, `storefront/js/api.js`, `storefront/js/state.js`
- Create: `storefront/test/catalog.test.js`, `storefront/test/api.test.js`, `storefront/test/state.test.js`, `storefront/test/no_external_urls.test.js`
- Create: `storefront/node_test.go`

**Interfaces:**
- Produces (ES module exports):
  - `copy.pl.js`: `copy` (UI strings object), `genreLabels`, `poseLabels`, `backgroundLabels`, `lightingLabels` (plain objects keyed by code).
  - `catalog.js`: `genreLabel(code: string): string`; `listGenres(templates): {code, label}[]` sorted by `label.localeCompare(other, "pl")`; `templatesForGenre(templates, code): Template[]`; `badgesFor(photoRequirements): string[]` (pose, then background, then lighting).
  - `api.js`: `class ApiError extends Error { kind: "network" | "server" }`; `listTemplates(fetchFn = globalThis.fetch): Promise<Template[]>` where `Template = {id, slug, title, genre, photoRequirements: {pose, backgroundHint, lightingHint}}`.
  - `state.js`: `STATE_KEY = "metaldogs.customizer.v1"`; `loadState(storage): {genre: string|null, templateId: string|null}`; `saveState(storage, state): void`; `reconcile(state, templates): state`.
  - Go: `TestStorefront_Node` runs `node --test test/` in `storefront/` (copy the shape of `internal/interfaces/http/admin/cache_admin_ui_node_test.go`: fatal when node is missing, 2-minute timeout).

- [ ] **Step 1: Write the failing tests**

`catalog.test.js`:
- `genreLabel("black_metal") === "Black metal"`, `"thrash" → "Thrash metal"`, `"death_metal" → "Death metal"`, `"punk" → "Punk"`, unknown `"doom_metal" → "Doom metal"`.
- `listGenres` of templates with genres `punk, black_metal, punk` → `[{code:"black_metal",label:"Black metal"},{code:"punk",label:"Punk"}]`.
- `templatesForGenre` keeps the API order and only that genre.
- `badgesFor({pose:"head_front", backgroundHint:"plain", lightingHint:"even"})` → `["Głowa z przodu","Gładkie tło","Równe światło"]`; `head_angle` "Głowa pod kątem", `full_body_profile` "Cała sylwetka z profilu", `full_body_front` "Cała sylwetka z przodu", lighting `directional` "Światło z boku", `harsh` "Mocne światło"; `pose:"other"` and unknown hints add nothing.

`api.test.js` (fake `fetchFn`):
- calls `"/api/customizer/templates"` (relative, no genre query) and maps `photo_requirements.background_hint` → `photoRequirements.backgroundHint`, keeps `title`.
- `fetchFn` rejects → `ApiError` with `kind === "network"`.
- status 500, status 404, and a 200 body that is not JSON → `kind === "server"`.

`state.test.js`:
- save then load round-trips through a `Map`-backed fake storage under `STATE_KEY`.
- load with nothing stored or invalid JSON → `{genre:null, templateId:null}`.
- a storage whose `getItem`/`setItem` throw: `loadState` returns the empty state and `saveState` does not throw.
- `reconcile`: unknown `templateId` → `templateId:null`, genre kept when a template still has it; genre gone → both null; template whose genre differs from state genre → genre set to the template's genre.

`no_external_urls.test.js`: reads `../index.html` and every `../js/*.js`; fails when `/https?:\/\//` matches.

- [ ] **Step 2:** `cd storefront && node --test test/` → FAIL (modules missing).
- [ ] **Step 3:** Implement the four modules. All network access goes through the `fetchFn` argument; no module touches the DOM.
- [ ] **Step 4:** `cd storefront && node --test test/` → PASS; `go test ./storefront/ -count=1` → PASS.
- [ ] **Step 5:** Commit (`Add the customizer catalog, API, state and copy modules with node tests.`).

### Task 9: The page shell

**Files:**
- Modify: `storefront/index.html` (real shell), `storefront/embed.go` (`//go:embed index.html css js`)
- Create: `storefront/css/customizer.css`, `storefront/js/main.js`, `storefront/test/render_safety.test.js`
- Modify: `storefront/embed_test.go`

**Interfaces:**
- Consumes: every export from Task 8.
- Produces: `storefront.Files` now contains `index.html`, `css/customizer.css`, `js/*.js`.

- [ ] **Step 1: Write the failing tests**

`TestFiles_HasPageAssets` (`embed_test.go`): `css/customizer.css` and `js/main.js` are readable from `storefront.Files`; `test/` files are not (`fs.Stat` fails).

`render_safety.test.js`: `main.js` contains no `innerHTML`, `outerHTML`, `insertAdjacentHTML`, or `document.write` (API strings such as a title containing `<b>` are set with `textContent`).

- [ ] **Step 2:** `go test ./storefront/ -count=1` → FAIL.
- [ ] **Step 3: Implement**

`index.html`: `<html lang="pl">`, viewport meta, `<link rel="stylesheet" href="/customize/css/customizer.css">`, `<script type="module" src="/customize/js/main.js">`, regions: header, genre list (`role="group"`, label from `copy`), gallery (`<ul>`), selection summary, status (`aria-live="polite"`). `main.js` follows spec §3 behaviour exactly: one `listTemplates()` on load; loading / error with retry / empty states; genre buttons with `aria-pressed`; nothing in the gallery before a genre is picked; card = placeholder block, title, badges, "Wybierz" button; selected card marked, summary "Wybrano: <title>" with "Zmień"; `saveState` on every change, `loadState` + `reconcile` on load. CSS: dark, mobile-first, system font stack, visible focus outline.

- [ ] **Step 4:** `go test ./storefront/ -count=1` → PASS. Manual on a phone-sized window (`./app dev`, plugin enabled, five templates loaded and published locally, `?preview=<token>`): genres appear sorted, gallery filters, badges show, selection survives reload, DevTools Network shows only same-origin requests.
- [ ] **Step 5:** Commit (`Add the customizer shell and gallery page.`).

### Task 10: Close S1 and PR 3

**Files:**
- Modify: `storefront/README.md` (structure, ES modules without a build step, `node --test` through `go test ./storefront/`, screen-to-API map: gallery → `GET /api/customizer/templates`)
- Modify: `AGENTS.md` (commands: `cd storefront && node --test test/`; note that `go test ./storefront/` runs it)
- Modify: `docs/adr/0002-storefront-customizer-and-shopanda-checkout.md` (Status Accepted; decision 1 records "plugin public route serving files embedded from `storefront/` via `cmd/api`"; compliance lists `no_external_urls.test.js`) and `docs/adr/README.md` row
- Modify: `docs/ROADMAP.md` (S1 card: DONE with CR-46, goal rewritten to title + placeholder; new proposed card `C1b · Template thumbnails` (ingest one image per template; `thumbnail_url` becomes a short-TTL signed URL; required before `customizer_public` is on in production), added to M3 and to the graph as `C1 --> C1b` and `C1b --> S6`; S2 card gains the opt-in page smoke E2E)
- Modify: `docs/superpowers/specs/2026-12-22-s1-shell-gallery-design.md` (§4 CI line: node tests run inside `go test ./storefront/`, no `ci.yml` step)
- Create: `docs/cr-rounds/CR-46-s1-shell-gallery.md` (closure checklist pasted), row in `docs/cr-rounds/README.md`

- [ ] **Step 1:** Make the edits.
- [ ] **Step 2:** Run the Global Constraints check list → all pass.
- [ ] **Step 3:** Commit (`Close S1: accept ADR-0002 and record the round.`), push, open PR 3.
