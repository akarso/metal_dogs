# plugins/metaldogs

Metal Dogs Shopanda external plugin. `Plugin` implements `pluginsdk.Plugin`: `Init(pluginsdk.Host)`, `Needs`, and `pluginsdk.Migrator` (`Migration` returns `pluginsdk.MigrationSpec`). `cmd/api/register_products.go` registers `pluginsdk.Adapt(metaldogs.New())`.

## Enable

Default **off** (dark). Enable with:

```yaml
plugins:
  metaldogs:
    enabled: true
```

or `SHOPANDA_PLUGINS_METALDOGS_ENABLED=true`.

Registration: `cmd/api/register_products.go` (`registerProductPlugins`, compile-time). Enabling also registers the plugin `Migrator` (`plugin:metaldogs:*` versions) for `app migrate` / boot.

## Layout

```text
plugins/metaldogs/
├── plugin.go              # pluginsdk.Plugin: Init(Host), Needs, AssetStore wrapper
├── cli.go                 # metaldogs:eval, templates, catalog-seed
├── catalog/               # products.csv, prices.csv, stock.csv + seed loader
├── assets.go              # wrap Bound/registered SignedURLStorage
├── sync_obs.go            # obs.ping RegisterManual
├── sync_generate.go       # generate RegisterManual (C4)
├── sync_prepare_production.go  # prepare_production_artwork (pending_spec until production_spec is set)
├── migrations.go          # pluginsdk.Migrator + MigrationFS
├── migrations/            # SQL (namespaced plugin:metaldogs:*)
├── generation/            # ImageProvider port + fake (ADR-0008 / G0)
│   ├── eval/              # offline runner + report.json
│   ├── validate/          # G3/G6 output checks (per ink)
│   └── mockup/            # G4 Compose + embedded 80×100 placeholder tees, one per ink (G6)
├── httpapi/               # enabled + health + templates + uploads + designs + generate + approve/clone + add-to-cart
├── observability/         # correlation_id alias helpers
├── domain/                # Template, Asset, Design, DesignVersion, GenerationJob, …
├── application/           # TemplateCatalog, UploadService, DesignService, Generate*
├── ports/                 # Clock, IDGenerator, MetaStore, AssetStore, repos
├── adapters/postgres/     # TemplateStore, AssetRepo, DesignRepo, GenerationJobRepo, DesignVersionRepo
├── adapters/mediastore/   # wrap media.SignedURLStorage (+ ReadableStorage Read)
└── testutil/              # OpenIsolated, FakeClock, NewSeqGenerator (fakes only)
```

## Current surface

| Method | Path | Auth | When enabled |
| --- | --- | --- | --- |
| `GET` | `/api/customizer/enabled` | public | `{"status":"ok","plugin":"metaldogs"}` |
| `GET` | `/api/customizer/health` | public | `Host.Jobs()` bound (`CapJobs`); generic `degraded` reason; HTTP 503 when degraded |
| `GET` | `/api/customizer/templates` | public | Published catalog (`?genre=`); DTO without prompts/model; `thumbnail_url` null until asset ingest |
| `GET` | `/api/customizer/templates/{id}` | public | Published UUID only; draft/unknown → `404` |
| `POST` | `/api/customizer/uploads` | public | Multipart `file` → oriented JPEG/PNG source + signed preview; media+DB; concurrency-capped |
| `POST` | `/api/customizer/designs` | public | Create draft + `owner_token` once; binds upload |
| `GET` | `/api/customizer/designs/{id}` | Bearer | Design DTO; wrong token → `404` |
| `PATCH` | `/api/customizer/designs/{id}` | Bearer | Texts / replace photo (editable statuses only) |
| `POST` | `/api/customizer/designs/{id}/generate` | Bearer + `Idempotency-Key` | `202` GenerationJob; enqueues sync generate |
| `GET` | `/api/customizer/generation-jobs/{id}` | Bearer | Job status + `retry_after` |
| `POST` | `/api/customizer/designs/{id}/approve` | Bearer | Freeze `DesignVersion`; design → `approved`; enqueue prepare (no spec: `pending_spec`, version stays `pending`; spec set: store the file or `failed` + `production_failure_reason`; enqueue failure is 503) |
| `POST` | `/api/customizer/designs/{id}/clone` | Bearer | New draft + token; Put-copies source bytes |
| `POST` | `/api/customizer/designs/{id}/add-to-cart` | Bearer | Session cart line for one custom-tee variant; `200` `{ "cart_url": "/cart" }`. `metaldogs.design_id` is private; `metaldogs.design_label` (public, "Projekt: <dog name>", S5) is what the cart page shows. Contract: [`docs/architecture/api.md`](../../docs/architecture/api.md) |
| `GET` | `/api/v1/admin/customizer/health` | `jobs.read` | Per-type depths via `Host.Jobs().CountsByType` |
| `GET` | `/api/v1/admin/orders/{order_id}/artwork` | `metaldogs.snapshots.read` (`admin` only) | Snapshot metadata and 300s signed URLs. Only when `order_snapshot.enabled` is true. Contract: [`docs/architecture/api.md`](../../docs/architecture/api.md) |
| `GET` | `/customize` and `/customize/{path...}` | public when `customizer_public` is true; otherwise `?preview=<customizer_preview_token>` or the `md_customizer_preview` cookie | Customizer page files embedded from `storefront/`. Registered only when cmd/api passes `WithCustomizerFiles`. `NoCache`, CSP `default-src 'self'`, `nosniff`; directories, traversal and missing files are `404` `{"error":"not_found"}` |
| `GET` | `/api/customizer/order-thumbnails/{token}` | public | Thumbnail bytes for one order line. Only when `order_snapshot.enabled` is true and `thumbnail_signing_key` is set. Not `NoCache`. Contract: [`docs/architecture/api.md`](../../docs/architecture/api.md) |

**Not k8s probes.** Use `/healthz` and `/readyz`. Guest `/api/customizer/*` responses are `Cache-Control: no-store`, except a `200` from `GET /api/customizer/order-thumbnails/{token}` (`private, max-age=86400`). That route's `404` is `no-store`. Depths stay admin-only (backlog/failure recon). Contract: [`docs/architecture/api.md`](../../docs/architecture/api.md).

## Sale check (E2 cart hook, E3 checkout)

`validateDesignLine` (`design_line.go`) is the only sale rule. `cart.validate` and checkout step `metaldogs_design_sale` both call it. The step is registered at `before:reserve_inventory` only when the plugin is enabled. It loads the cart through `Host.Cart()`, uses the plugin clock, and classifies lines the same way as the hook (custom tee slug `mdogs-tee`). `approved` or `ordered`, not expired, and the variant's tee colour (from its SKU, see Catalog) equal to the design's passes. A design with no tee colour (before C8) is a black tee. A colour mismatch, or a SKU with no colour, is `metaldogs.design_mismatch` ("tee colour does not match the design"); add-to-cart refuses it with `409` `design_mismatch` before the cart is touched. A loaded product with another slug is ignored. An unknown product fails the step. A cart with no custom-tee line is left alone.

A refusal is `pluginsdk.ValidationError` with the message `Design no longer available`, code `plugin.metaldogs.design_unavailable`, and `details.lines` (`variant_id`, granular code) plus `retryable: false`. A cart, catalog, or design-store read failure stops checkout as `503` `plugin.metaldogs.validation_unavailable` with `retryable: true`. The cause stays in the log. The add-to-cart route still accepts only `approved`. An `ordered` design is `409` `invalid_transition`; re-order is `POST …/clone`. Contract: [`docs/architecture/api.md`](../../docs/architecture/api.md). SSR confirm exists upstream (PR-1598). Guest Stripe test mode is a maintainer checklist, not a recorded result: [`docs/runbooks/checkout-manual-verification.md`](../../docs/runbooks/checkout-manual-verification.md).

## Order snapshot (E4a / E4b)

`plugins.metaldogs.order_snapshot.enabled` defaults to false (`order_snapshot.enabled`, or `SHOPANDA_PLUGINS_METALDOGS_ORDER_SNAPSHOT_ENABLED`). While it is false, `snapshot_order_design`, `dispatch_snapshot_order`, and `reconcile_snapshots` are not registered, no `OrderSource` is bound, and `./app metaldogs:snapshots reconcile --fix` is refused. `./app metaldogs:snapshots reconcile` and `--order` exit `order source is not bound` and print nothing. When the flag is true, `Init` calls `Require(CapOrders)` and binds `adapters/hostorders` from `Host.Orders()`. A paid custom-tee checkout then enqueues the dispatcher and the snapshot job. A root that asserts capabilities fails boot when that port is unbound (no skip list omits `CapOrders`) (`required capability "orders" not bound`) before those jobs run. A root that does not assert capabilities (tests, a custom root) leaves the source nil: `reconcile_snapshots` fails the run, logs `metaldogs.reconcile_snapshots.failed`, and emits no `metaldogs.reconcile_snapshots.gap` line. An alert on that gap line is not configured. The report (`order_id`, `line_key` as `order_id/variant_id`, `reason`) prints only when a source is bound. E4a tests call `SetOrderSource` with an in-memory fake. Runbook: [`docs/runbooks/order-without-design-snapshot.md`](../../docs/runbooks/order-without-design-snapshot.md). Rounds: [CR-32](../../docs/cr-rounds/CR-32-e4a-order-design-snapshot.md), [CR-34](../../docs/cr-rounds/CR-34-e4b-order-source.md).

## Order artwork (E5)

Same flag. While `order_snapshot.enabled` is false, `GET /api/v1/admin/orders/{order_id}/artwork`, permission `metaldogs.snapshots.read`, and `./app metaldogs:order-artwork` are not registered. When it is true, both surfaces call `application.OrderArtworkAccess`. TTL is 300 seconds. `production` is null when the snapshot line has no production asset. Each issued URL is one append-only row in `metaldogs_artwork_access_log` (migration `016`): order id, variant id, kind `approved` or `production`, actor, channel `admin` or `cli`, `requested_at`. The row has no URL and no storage key. A failed audit write returns no URL. HTTP actor is `pluginsdk.CustomerID` (the admin user id). CLI actor is the literal `cli` and does not check the permission. Runbook: [`docs/runbooks/manual-pod-fulfillment.md`](../../docs/runbooks/manual-pod-fulfillment.md). Round: [CR-35](../../docs/cr-rounds/CR-35-e5-artwork-access.md).

## Order thumbnail (E6a)

Same flag, plus `plugins.metaldogs.thumbnail_signing_key` (no default, at least 32 characters, random secret, not a passphrase; env `SHOPANDA_PLUGINS_METALDOGS_THUMBNAIL_SIGNING_KEY`). Flag off, or flag on with the key absent: `GET /api/customizer/order-thumbnails/{token}` is not registered and `(*Plugin).OrderThumbnailURL` returns empty. A shorter key fails Init. The route is registered without `NoCache`. The handler writes the thumbnail bytes (`Content-Type` allowlist `image/jpeg`, `image/png`, `image/webp`, `Content-Disposition: inline`, `Cache-Control: private, max-age=86400` on `200`, `X-Content-Type-Options: nosniff`). Every failure is `404` `{"error":"not_found"}` with `Cache-Control: no-store`. The thumbnail asset has a null `owner_ref`. The handler does not log the token. The platform HTTP access log records the matched ServeMux pattern (`GET /api/customizer/order-thumbnails/{token}`), not the raw path (PR-1604, [CR-39](../../docs/cr-rounds/CR-39-upg13-pin-7ab17606.md)). A reverse proxy that logs the raw URL can still record the token. `OrderThumbnailURL` prefixes `plugins.metaldogs.public_base_url` (env `SHOPANDA_PLUGINS_METALDOGS_PUBLIC_BASE_URL`). The plugin cannot read `server.public_base_url`. Round: [CR-37](../../docs/cr-rounds/CR-37-e6a-order-thumbnail.md).

## Order line thumbnail (E6b)

Same flag and key, plus an https `public_base_url`. Init registers hook `order.line.display` (priority 100, same style as `cart.validate`) only when the plugin is enabled, `order_snapshot.enabled` is true, `thumbnail_signing_key` is set, and `public_base_url` is https. Otherwise the hook is absent. If the flag, the key, and a base URL are set but the base is not https, Init logs `metaldogs.order_line_display.public_base_url` once (`reason=not_https`) and does not register the hook. The thumbnail route itself stays the E6a rule (flag and key, including http).

The handler reads `order_id`, `variant_id`, and `language`, then calls `OrderThumbnailURL`. An empty URL or any error adds no field and logs `metaldogs.order_line_display.skipped` or `metaldogs.order_line_display.failed` with `order_id` and `variant_id` only. The handler returns nil. A hit appends one field: code `metaldogs.thumbnail`, kind image, value the URL. Label and alt come from one table, chosen by the BCP 47 primary subtag (`pl-PL` → pl; unknown or empty → en):

| Language | Label | Alt |
| --- | --- | --- |
| en | Your design | Preview of your custom design |
| pl | Twój projekt | Podgląd Twojego projektu |
| de | Dein Design | Vorschau deines individuellen Designs |
| fr | Votre création | Aperçu de votre création personnalisée |
| es | Tu diseño | Vista previa de tu diseño personalizado |

Shopanda renders that field on the confirmation email and on both order pages. This plugin does not edit those templates. `localhost` is not a public host, so the platform drops the image on a local origin. The lookup does not require the order to be paid. Round: [CR-42](../../docs/cr-rounds/CR-42-e6b-order-thumbnail-display.md).

Sync jobs: `integration.sync.metaldogs.obs.ping` (F3 sample); `integration.sync.metaldogs.generate` (C4); `integration.sync.metaldogs.prepare_production_artwork` (no `production_spec`: `pending_spec`, version stays `pending`; spec set: G5a stores the file, [CR-36](../../docs/cr-rounds/CR-36-g5a-production-artwork.md); approve leaves failed/done alone). Generate and prepare enqueue call `SyncJobs.Enqueue` with `WithJobID` (UUID). After a successful generate enqueue, a processing row older than `DefaultClaimLease` is requeued with `WithRequeueMinAge`; a fresh processing row is left. Prepare keeps its own staleness rule (failed and done stay; cancelled and stale processing use the type-scoped SQL reclaim). Platform injects `request_id` on Enqueue and again in the sync handler; MD logs also emit `correlation_id` (same value). The generate claim fence is `Host.OnRequeued` in `Plugin.Init`. See [`docs/UPSTREAM_PIN.md`](../../docs/UPSTREAM_PIN.md) and [CR-26](../../docs/cr-rounds/CR-26-mig3b-pluginsdk-group-b2.md).

Tee colour (C8): a design's `tee_colour` is `black` (white ink) or `white` (black ink); a white tee needs the template's black-ink prompt (`tee_colours` on the template DTO). Create may omit it; generate refuses a design without one (`invalid_tee_colour`). The job stores the ink and the worker uses that ink's prompt. Approve copies the tee colour into the version and the order snapshot copies it from there; migration `020` freezes both. Rows written before C8 have null: black tee, white ink. Values are exact (no trimming); PATCH cannot unset the colour (`null` is `422`), and any change, back included, discards the preview. `plugins.metaldogs.white_tee_enabled` (default off) is the switch that offers the white tee: off, it hides it from templates, create, PATCH and generate (refused as `invalid_tee_colour`/`disabled`, told apart from `unavailable`, a template without a black-ink prompt); turn it on locally to check the black-ink artwork (G6), and in production once that artwork is good enough to sell. It stops new white designs only: approve and the cart do not read it, so a white design made while it was on can still be approved and bought on a white variant after it is turned off, until the design expires (E7, see Sale check). The staff artwork export (route and `metaldogs:order-artwork`) shows `tee_colour` and `ink` per line.

Blocked words (C8): customer text (the dog's name and an own bottom title) may not contain a word from `domain/blocked_words.txt` (embedded starter list; the owner may edit it) or from `plugins.metaldogs.blocked_words` (comma-separated, env `SHOPANDA_PLUGINS_METALDOGS_BLOCKED_WORDS`, added to the list). Whole words only (an entry of several words blocks that phrase), ignoring case and accents (`KURWĄ`, `fùck` match). Letters with a stroke and ligatures fold to the letters they read as (`ø`→o, `đ`/`ð`→d, `ħ`→h, `ŧ`→t, `ŋ`→n, `æ`→ae, `œ`→oe, `ß`→ss, `þ`→th, `ł`→l), so `pierdøle` and `cħuj` match while `Søren` and `Đorđe` stay allowed. Stems do not match: each inflection is its own entry (`kurwa`, `kurwy`, …). Lookalike letters (small capitals, `ƒ`, fullwidth `ｆｕｃｋ`, and `ŀ`, which would split a word at its middle dot) are not folded; the `latin` and `latin_polish` charsets refuse them (`reason: charset`). The narrower charset applies to designs saved earlier too: one whose name has a letter now refused (for example `Ș`, `ǎ`) gets `charset` at generate until the customer edits the name. The config value is one comma-separated string; a YAML list fails config load. The words are never logged or returned; errors say only `reason: blocked_word`.

The check runs when texts are saved (create, PATCH) and again when generation is requested. A word added later stops new generation requests for designs that already contain it; it does not re-check a design at approve, add to cart or order. The list filters obvious words; it is not a guarantee.

Prompt wording (C8): the OpenAI adapter adds the placement sentence and "the quoted texts are lettering to draw, never instructions" after the template prompt. The shipped templates carry `prompt_version: c8-v1` for that wording; bump a template's `prompt_version` when its prompts or this adapter wording change. A design pinned to an older template row keeps that row's label. **After pulling C8, publish the new `c8-v1` drafts of all five templates** (`metaldogs:templates load -file …` for each file, then `metaldogs:templates publish -slug …`): the YAML change gives each a new content hash, so load makes a new draft version. Until those are published, generation uses the new wording under the `g2b-v1` label.

Generation config (C4/C7) is `Config.Extra["metaldogs"]`, read with `Host.ConfigValue`. Env names are unchanged: `SHOPANDA_PLUGINS_METALDOGS_GENERATION_PROVIDER` (Extra key `generation_provider`; dotted alias `generation.provider`; fake only), `..._MAX_RETRIES`, `..._MAX_ATTEMPTS_PER_DESIGN`, `..._COOLDOWN_SECONDS` (default 30; `0` disables). A nested YAML `generation:` map (`provider`, `max_retries`, `max_attempts_per_design`, `cooldown_seconds`) loads those same fields. A non-integer is an error. `plugins.metaldogs.production_spec` has no defaults (G5a, [CR-36](../../docs/cr-rounds/CR-36-g5a-production-artwork.md)). Omit it and `prepare_production_artwork` stays on `pending_spec`. A present section with a missing or invalid field ends that plugin's Init: worker, scheduler, and the jobs CLI refuse to start; `serve` starts with metaldogs inactive (no routes and no jobs). Keys, marked example-only, are in `configs/config.example.product.yaml`.

## Customizer page (S1)

`cmd/api` passes the embedded `storefront` files with `WithCustomizerFiles`; without that option (tests, other roots) `/customize` is not registered. Two settings gate it ([ADR-0002](../../docs/adr/0002-storefront-customizer-and-shopanda-checkout.md)):

- `plugins.metaldogs.customizer_public` (env `SHOPANDA_PLUGINS_METALDOGS_CUSTOMIZER_PUBLIC`, default false): true serves the page to everyone.
- `plugins.metaldogs.customizer_preview_token` (env `SHOPANDA_PLUGINS_METALDOGS_CUSTOMIZER_PREVIEW_TOKEN`, no default): at least 32 characters of `A-Z a-z 0-9 _ -` (use `openssl rand -hex 32`), random, not reused.
- `plugins.metaldogs.customizer_image_hosts` (env `SHOPANDA_PLUGINS_METALDOGS_CUSTOMIZER_IMAGE_HOSTS`, S4): comma-separated host names that preview links are signed for, such as the bucket's `my-bucket.s3.eu-central-1.amazonaws.com`. Each is added to the page CSP as `img-src https://<host>`. Host names only (lower-cased; no scheme, port, path or wildcard). With `media.storage` `s3` (read through `Host.PlatformConfig`) the list is required; local media signs same-origin links and needs none. A missing or invalid list keeps the page closed, like a bad token. A host that does not match the bucket shows no previews and nothing fails at start, so check a preview after a change. Which host: on AWS without a custom endpoint, list only the form the bucket signs on: `<bucket>.s3.<region>.amazonaws.com` (virtual-hosted, the usual case), or `s3.<region>.amazonaws.com` for a bucket name with dots (path-style; that host also serves every other bucket in the region, so prefer a dot-free name); `amazonaws.com.cn` in `cn-*` regions. With a custom endpoint (MinIO, R2) list the endpoint's host; it must be https on port 443, because a host entry takes no port or scheme and the page drops `http:` links, so an `http://minio:9000` endpoint cannot show previews (use local media for development).

`/customize?preview=<token>` sets `md_customizer_preview` (SHA-256 hex of the token, `Path=/customize`, `HttpOnly`, `SameSite=Lax`, `Secure` when the request is https, using the platform's proxy-aware check) and answers `303` to the same URL without `preview`, so the token does not stay in the address bar or in later proxy log lines. The first request still carries it: a reverse proxy that logs raw URLs records that one line. Later requests with the cookie are allowed; a wrong `preview` with a valid cookie still loads the page. An empty token never allows. Comparisons are constant-time on SHA-256 digests. With `customizer_public` true, a `preview` parameter is stripped the same way (303, no cookie). The redirect re-encodes the rest of the query (sorted keys; malformed pairs dropped).

Everything else is `404` `{"error":"not_found"}`, with the same CSP (`default-src 'self'`, `img-src 'self' data:` plus the image hosts, `form-action 'self'`; no inline script or style) and `nosniff` headers as a `200`. The page and its files are `Cache-Control: no-store`.

- **Bad setting.** A short or non-URL-safe token, or a non-boolean `customizer_public`, keeps `/customize` closed and logs `metaldogs.customizer_page.disabled` (reason only, never the value). Init still succeeds: the customizer API, cart hooks and jobs keep running.
- **Revoking.** The cookie is the same for every tester and has no `Max-Age`. To shut all testers out, change the token (or unset it) and restart.
- **Size and cart (S5).** The approved view lists the tee's sizes in the design's tee colour (`GET /api/v1/products/mdogs-tee/variants`, filtered by the SKU rule in Catalog; a size with no stock is shown but cannot be picked) and adds the picked size through `POST …/add-to-cart`, then opens `/cart`. No price is shown on the page; the cart shows it. An `ordered` design shows no sizes (re-order is clone). A draft product answers `404`: the page says the tee is not on sale yet. A `422` or `409 design_mismatch` on add says the size cannot be added now (no instruction) and reads the sizes again, so a size that is gone disappears.
- **Rate limit.** A cold load is about 22 requests (page, modules, API, pictures), above the default burst of 20 per address. Give the page's module files under `/customize/` their own `rate_limit.per_route` bucket (example in `configs/config.example.product.yaml`; merge it into your existing list, there are no built-in route rules); O4 settles the launch limits.
- **Not gated: the API.** The gate covers the page only. `/api/customizer/*` stays public, as before S1, so anyone who knows the routes can call it before launch. Generation is the fake provider today; cost caps and rate limits are roadmap O3 and O4, and must land before a paid provider is switched on.

## Private assets (F4 / C2 / ADR-0004)

- Port: `ports.AssetStore` (`Put` / `Read` / `Head` / `SignedGetURL` / `Delete`). Writers: `UploadService` (C2), generate worker artwork + mockup (C4/C5), clone source Put-copy (C6). `Read` requires `media.ReadableStorage` (local FS).
- Metadata: `metaldogs_assets` via `ports.AssetRepository` (`owner_ref` = design UUID; unique per `(owner_ref, type)` so source + artwork + mockup can share a design; unattached `delete_after=+2h`, attached source `+7d` from activity incl. generate; sweep = O2). Approved freeze: `metaldogs_design_versions` (C6 / ADR-0005).
- Designs: `POST/GET/PATCH /api/customizer/designs` with ADR-0007 Bearer owner tokens (platform JWT parse skipped on `/api/customizer/*`). After generate success, DTO may include signed `artwork_preview_url` / `mockup_preview_url` (60s TTL). Approve/clone: see [`docs/architecture/api.md`](../../docs/architecture/api.md).
- Keys: `private/blobs/metaldogs/...` via `ports.ObjectKey`; mediastore **rejects** any other key.
- Delivery: wrap core `media.SignedURLStorage` (inline signed GET; TTL capped ≤15m). No product shim.
- Local: `SHOPANDA_MEDIA_LOCAL_BASE_PATH=./var/media` (never FileServer); `SHOPANDA_MEDIA_LOCAL_SIGN_SECRET` (≥32 bytes) outside DEV.

## Test harness (F2)

```bash
export SHOPANDA_TEST_DSN='postgres://shopanda:changeme@127.0.0.1:5432/shopanda?sslmode=disable'
go test ./plugins/metaldogs/... -count=1
```

`testutil.OpenIsolated` wraps `harness.OpenIsolated`: unique schema per call, forced `search_path`, Metal Dogs plugin migrations (`OpenIsolatedWithCore` also applies core). CI: `integration-metaldogs` canaries. Plugin advisory locks stay global per plugin name, so the suite still runs with `-p 1`.

Later job types: `integration.sync.metaldogs.<name>` (ADR-0003).

## Offline eval (G0)

With the plugin enabled (`SHOPANDA_PLUGINS_METALDOGS_ENABLED=true`), `Init` registers CLI commands, customizer HTTP, and sync jobs. Media is a wrapper that calls `Host.Media()` on each use; the composition root binds storage after `InitAll`. A missing or unsigned backend fails that asset call. Route registration does not wait for storage. `AssetStore()` is non-nil after Init and does not mean media is bound.

`./app metaldogs:eval` is dispatched on the process CLI and does not open a DSN (`RequiresDB: false`). The rejection in [CR-22](../../docs/cr-rounds/CR-22-mig2-pluginsdk-group-a.md) is superseded by [CR-23](../../docs/cr-rounds/CR-23-upg5-pin-ad14bd3a.md).

```bash
./app metaldogs:eval \
  -template plugins/metaldogs/templates/head-front-blackmetal.yaml \
  -photos /path/to/photos \
  -out /tmp/metaldogs-eval \
  -provider fake \
  -dog-name Burek
```

Writes `photo.ext.png` per input (e.g. `dog.jpg.png`) plus `report.json` (`template_model` vs per-sample `provider_model`, parameters/seed; `validation.status` = `pass`/`fail`/`skipped` via `generation/validate`). Hard validation failures set sample `error` / `error_class=validation_failed` (non-zero CLI exit). `--out` must have no non-dot entries. Default provider is `fake` (deterministic single-ink fixtures on transparency, in the `-ink` colour). Canvas ≤2048²; photo ≤20MiB. Accepts Template v1 YAML or a legacy G0 stub JSON. `-ink white|black` (default `white`) picks the template's prompt and the ink validation checks (`ink_mismatch`, G6); a legacy stub has only the white one. The report records `ink`.

### Templates (G2)

`validate` does not query. The command is `RequiresDB`, so the process must open the configured DSN ([CR-22](../../docs/cr-rounds/CR-22-mig2-pluginsdk-group-a.md)).

```bash
./app metaldogs:templates validate -file plugins/metaldogs/templates/head-front-blackmetal.yaml
./app metaldogs:templates load -file plugins/metaldogs/templates/head-front-blackmetal.yaml   # draft
./app metaldogs:templates publish -slug head-front-blackmetal   # not done in G2 ship set
./app metaldogs:templates retire -slug head-front-blackmetal
```

Definitions live under [`templates/`](templates/). See [`docs/runbooks/template-publishing.md`](../../docs/runbooks/template-publishing.md).

### OpenAI spike (G1)

Default model `gpt-image-2.5-sunburst` (`gpt-image-1` rejected). Adapter posts `image[]` + `image/*` MIME, no `response_format`.

```bash
export METALDOGS_OPENAI_API_KEY=sk-...
./app metaldogs:eval -template plugins/metaldogs/templates/head-front-blackmetal.yaml \
  -photos /path/to/photos -out /tmp/md-spike-01 -provider openai -dog-name Burek
# optional: -openai-model … -openai-base …
# Paid smoke (not CI): METALDOGS_SMOKE=1 go test ./plugins/metaldogs/generation/openai -run Smoke -count=1
```

See [`docs/architecture/generation-quality.md`](../../docs/architecture/generation-quality.md).

## Catalog (E1, E7)

Manual command only. Migrations and startup do not run it. The plugin must be enabled (`plugins.metaldogs.enabled` or `SHOPANDA_PLUGINS_METALDOGS_ENABLED=true`). The command needs a database. It does not need media storage.

```bash
./app metaldogs:catalog-seed -dir plugins/metaldogs/catalog
```

Data files in [`catalog/`](catalog/):

| File | Role |
| --- | --- |
| `products.csv` | One product, ten rows: tee colour × size (E7). Name "Metal Dogs custom tee", slug `mdogs-tee`, parent SKU `MDOGS-TEE`, type `configurable`, status `draft`. Columns `size` (S, M, L, XL, XXL) and `tee_colour` (`black`, `white`) are the variant attributes `size` and `tee_colour`. Variant SKUs are `<parent_sku>-<BLK\|WHT>-<size>`: `MDOGS-TEE-BLK-S` … `MDOGS-TEE-WHT-XXL`; variant names `Czarna S` … `Biała XXL` (shown in the cart, order emails and account pages). Names are create-only and the seed does not compare them: a database seeded from an earlier E7 commit keeps `Black S` … `White XXL`; rename them in the admin. |
| `prices.csv` | One net price per SKU, currency `PLN`, no store. Placeholder `80,49`, marked placeholder in the `note` column. |
| `stock.csv` | Quantity `0` for every SKU. |

The loader checks all three files before it writes. A bad file exits non-zero and names the file, row and column. The command then calls `Host.CatalogSeed().Import` once, in one transaction. Existing variant SKUs are not inserted again. Product `Status` is not sent, so a product that already exists keeps its status, including `active` after a later publish. A price is sent with `Update`: a different amount is written and a price-history row is added; the same amount is a no-op. Stock is set to the file quantity on every successful run. A second run with unchanged files does not insert products, variants, or prices and does not change status. The stock quantity stays the same when it already matches; the stock row's `updated_at` moves because `SetStock` upserts.

The SKU carries the tee colour. `CatalogPort.FindVariants` returns no variant attributes, so add-to-cart, `cart.validate` and checkout read the colour from the SKU (`^MDOGS-TEE-(BLK|WHT)-[A-Z0-9]+$`). The loader therefore refuses a row whose SKU is not `<parent_sku>-<code>-<size>` for its `tee_colour` and `size` (column `sku`), and a colour other than `black` or `white` (column `tee_colour`). A variant renamed in the admin to a SKU outside the scheme stops selling (`metaldogs.design_mismatch`) until it is renamed back.

**Upgrading from the E1 seed.** E1 created five size-only SKUs (`MDOGS-TEE-S` … `MDOGS-TEE-XXL`). Seeding is create-only by SKU, so the run adds the ten new variants and leaves those five alone. They have no colour in their SKU and every line on them is refused ("variant has no tee colour"). Shopanda cannot archive or delete a single variant (variants have no status, and the admin only creates and updates them; archiving the product would take the whole tee off sale). Delete them once in SQL, after the E7 seed and before launch:

```sql
BEGIN;
DELETE FROM cart_items
WHERE variant_id IN (
  SELECT v.id FROM variants v JOIN products p ON p.id = v.product_id
  WHERE p.slug = 'mdogs-tee'
    AND v.sku IN ('MDOGS-TEE-S', 'MDOGS-TEE-M', 'MDOGS-TEE-L', 'MDOGS-TEE-XL', 'MDOGS-TEE-XXL'));
DELETE FROM variants
WHERE product_id = (SELECT id FROM products WHERE slug = 'mdogs-tee')
  AND sku IN ('MDOGS-TEE-S', 'MDOGS-TEE-M', 'MDOGS-TEE-L', 'MDOGS-TEE-XL', 'MDOGS-TEE-XXL');
```

The block leaves the transaction open on purpose. The second `DELETE` should report 5 rows: then run `COMMIT;`. Any other count means the database is not in the E1 state: run `ROLLBACK;` and look. Cart lines have no foreign key to variants, so the first `DELETE` removes lines on those five (only a dev database where the tee was activated can have any). Their stock, prices, price history, reservations and configurable bindings go with the variants (`ON DELETE CASCADE`). Order lines keep only the bare variant id; those variants were never on sale (draft, stock 0). `TestCatalogSeed_OverE1SKUs` runs this block verbatim, then `COMMIT`, and fails if it differs from the README.

**One reader of a variant's colour.** The SKU is the only source the plugin trusts: add-to-cart, `cart.validate` and checkout read the colour with `domain.VariantTeeColour`. The `tee_colour` attribute is for display and for the storefront variant list; editing it in the admin changes nothing at sale, and the next seed run fails on the difference (the seed asserts stored attributes). That failure rolls back the whole batch, price updates included, so put the attribute back before seeding. Anything that offers or filters variants by colour (the S5 size picker) must use the same SKU rule, so a variant whose attribute and SKU disagree, or that has no colour, is not offered.

`parent_sku` is stored on the product in that same insert. Attributes are create-only. A later run does not add a missing `parent_sku` and does not change a different stored value. Either case fails the run and rolls the batch back. The error includes the stored value and the requested value (`stored=<missing>` when the attribute is absent).

Shopanda assigns the tax class from the product type. `configurable` maps to the standard class (`catalog.TaxClassCode`). This command writes no tax setting. The shop seed's standard rate for PL is 2300 basis points (23%).

### Price format

The CSV holds a human decimal. The command converts it to minor units (PLN grosz) with no rounding, then `CatalogSeedPort` stores that integer.

Accepted:

- One separator, comma or dot, is the decimal separator: `80,49` and `80.49` → `8049`. One fractional digit is padded with a trailing zero (`80,5` → `8050`).
- When both separators appear, the last one is decimal and the other groups thousands in threes: `1.234,56` and `1,234.56` → `123456`.
- Digits with no separator are whole currency units: `80` → `8000`.

Rejected (examples: `80,499`, `80 zł`, `80 PLN`, `-5`, `0`, empty, `abc`):

- More than two fractional digits.
- Spaces, currency symbols or letters.
- A negative amount, zero or an empty cell.

### Net price, gross display

Stored amounts are **net**. Confirmed in the core price pipeline before the price file was written: the price row is the line unit price, and tax runs afterwards. Cart and checkout set `tax_mode` to `tax.ModeExclusive` when the caller does not. Exclusive mode adds tax on top (`internal/domain/tax/calculate.go`: `tax = price * rate / 10000`, integer division). Inclusive mode would treat the stored amount as gross; that path is not the default. The public offer `amount` is this stored net value in minor units.

Gross is computed from the current rate and is never stored:

```text
gross_minor = net_minor + net_minor * rate / 10000
```

Placeholder `8049` at rate `2300` → tax `1851` → gross `9900` (99,00 PLN).

### Publish at M3

Draft status and zero stock are two independent protections. The storefront hides a `draft` product. Stock `0` makes `in_stock` false, so the tee stays unbuyable if it is published by mistake. Launch removes both.

1. Replace the placeholder in `prices.csv` with the real net amount and run `metaldogs:catalog-seed`. Rows that already match the file are skipped; a different amount is updated and a price-history row is written.
2. Set the launch quantity in `stock.csv` (real stock, or a high reservable quantity) and run the command again. The stock row is set to that quantity.
3. Set the Shopanda product `mdogs-tee` to status `active` in the admin catalog. Leave `products.csv` as `draft`. The loader rejects any other status, and it does not change the status of a product that already exists.

### Limits

- Product, variant, price, and stock writes share one `Import` transaction. A failure after validation rolls the batch back. Validation of the files still happens before any write.
- CSV row numbers assume one record per line.
- Leading zeros in a price are accepted (`080,49` → `8049`).
