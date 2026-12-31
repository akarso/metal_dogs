# Metal Dogs roadmap

Status: living document. Updated at the close of every CR round (see [`cr-rounds/`](cr-rounds/README.md)).

This roadmap turns [`PROJECT_DESCRIPTION.md`](PROJECT_DESCRIPTION.md) into **tracks** of **vertical slices**. Every slice is a complete, thin path through storefront → API → domain → persistence/worker → external adapter (where relevant), with tests at each boundary, and it can be merged and deployed without breaking the live site.

No calendar dates are given. Ordering is expressed through dependencies and milestones; sizing is relative (S / M / L ≈ ≤2 days / ≤1 week / >1 week for one engineer).

---

## 1. Ground truth this plan is built on

Inspected against Shopanda source at pin [`8072c0db6cf9ce78cf8977b3311dc608f355afeb`](UPSTREAM_PIN.md) (explicit SHA; shopanda#1022; tip of `upstream/main`; [CR-44](cr-rounds/CR-44-upg15-pin-8072c0db.md)). **Inspected at pin** = code/docs read + ImportBoundary where noted; not a runtime contract suite. Promote a row to **Contract-tested** when F1/F2/E* add automated checks. Re-inspect on every upstream upgrade.

| Capability | Status | Consequence for Metal Dogs |
| --- | --- | --- |
| Go + PostgreSQL single binary; runtime modes `serve`, `worker`, `scheduler`, `dev` | Inspected at pin; `go build` exercised | No separate service; generation worker is a Shopanda worker process |
| Extensions are in-module, **compile-time** plugins registered in `cmd/api/register_products.go` | Inspected at pin | Metal Dogs backend is an external plugin `plugins/metaldogs` in a Shopanda fork tracked against upstream ([ADR-0001](adr/0001-metal-dogs-as-shopanda-external-plugin.md)) |
| Plugins may own tables (scoped, via `Bootstrap.DB`), register public HTTP routes, events (`Bus.On`/`OnAsync`), cart hooks, checkout steps, extension fields, permissions, admin config, CLI commands | Inspected at pin | Customizer API, snapshot creation, and admin tooling are all plugin-level; no core forks |
| Import boundary: plugins must not import `internal/infrastructure` or `internal/interfaces` (test-enforced) | Contract-tested (`ImportBoundary`) | Production `plugins/metaldogs` does not import `internal/*`. Shopanda ports are consumed through `pluginsdk.Host` ([CR-26](cr-rounds/CR-26-mig3b-pluginsdk-group-b2.md)) |
| PostgreSQL job queue with admin API and `jobs:*` CLI; cron scheduler | Inspected at pin | Generation, artwork preparation, retention sweeps run as queue jobs ([ADR-0003](adr/0003-async-generation-pg-job-queue-polling.md)) |
| Plugin on-demand enqueue + handlers | Inspected at pin (Phase 13 PR-1087–1088; PR-1592; PR-1593; PR-1595) | Use `RegisterManual` + `Enqueue`; queue types are `integration.sync.metaldogs.<name>` (no free-form `metaldogs.*` types). Generate and prepare call `SyncJobs.Enqueue` with `pluginsdk.WithJobID` (UUID). A stale generate processing claim is requeued with `WithRequeueMinAge` after that enqueue; fresh processing is left ([CR-26](cr-rounds/CR-26-mig3b-pluginsdk-group-b2.md)). Terminal requeue retries once ([CR-28](cr-rounds/CR-28-upg8-pin-d9ccc21c.md)). Admin health calls `pluginsdk.JobsPort.CountsByType` ([CR-26](cr-rounds/CR-26-mig3b-pluginsdk-group-b2.md)). Plugin CLI skips `CapJobs` and `CapMedia` ([CR-28](cr-rounds/CR-28-upg8-pin-d9ccc21c.md)) |
| Plugin-owned schema migrations | Inspected at pin (Phase 13 PR-1084–1086) | Implement `pluginsdk.Migrator` (`Migration` returns `pluginsdk.MigrationSpec`); versions `plugin:<name>:<basename>`; applied by `app migrate` / boot `InitAll` with advisory lock ([CR-26](cr-rounds/CR-26-mig3b-pluginsdk-group-b2.md)) |
| Extension fields with cart → order snapshot at checkout | Inspected at pin; E2 contract-tests the session-cart route, the plugin-only `403`, and `cart.validate` ([CR-19](cr-rounds/CR-19-e2-cart-design-attach.md)). E3 contract-tests `POST /api/v1/checkout` re-validation with manual payment ([CR-30](cr-rounds/CR-30-e3-checkout-validation.md)). Guest SSR pages and Stripe test mode are not recorded. Copy of snapshot-mode values onto the order line is core behaviour and, on this pin, runs before `order.created` is published (PR-1601, [CR-33](cr-rounds/CR-33-upg11-pin-e062d4d3.md)). `OrderPort` has `Lines`, `LinesForOrders`, and `ListCreatedSince` (PR-1600). E4b reads that copy through `Host.Orders()` when `plugins.metaldogs.order_snapshot.enabled` is true ([CR-34](cr-rounds/CR-34-e4b-order-source.md)). The flag defaults to false. | Line-level (`cart_item` / `order_item`); key `(order_id, variant_id)`; `metaldogs.design_id` is private, plugin-only write, snapshot storage ([CR-40](cr-rounds/CR-40-did1-hide-design-id.md)) ([ADR-0005](adr/0005-immutable-order-design-snapshot.md)) |
| Plugin-only extension writes | Inspected at pin ([shopanda#575](https://github.com/akarso/shopanda/pull/575), [#578](https://github.com/akarso/shopanda/pull/578), [#580](https://github.com/akarso/shopanda/pull/580); cart write order is phase PR-1549, merged in [#584](https://github.com/akarso/shopanda/pull/584)) | Untrusted writes of `Access.PluginOnlyWrite` fields return 403 `forbidden_plugin_only_field`. Trusted in-process code uses `App.PluginWriteContext` (error) or `App.WithPluginWrite` (panic). `Publish`, pricing, `checkout.Workflow.Execute`, and `jobs.Worker.safeHandle` strip the grant. Add-to-cart uses `Host.Cart()` and `Host.Catalog()` ([CR-20](cr-rounds/CR-20-mig1-cart-pluginsdk.md)). The owning plugin can write and read its own private `PluginOnlyWrite` field through `CartPort.Get`, `EnsureActive`, `EnsureStorefrontCart`, and `cart.validate` (PR-1606, shopanda#666, [CR-39](cr-rounds/CR-39-upg13-pin-7ab17606.md)). Unowned private fields stay forbidden on that path. `metaldogs.design_id` is private ([CR-40](cr-rounds/CR-40-did1-hide-design-id.md)). An untrusted write of that field is `403` `forbidden_private_field`. The owning plugin still reads it on `CartPort` and `Host.Orders()`. |
| Guest checkout, Stripe core plugin, S3 core plugin, media storage port | Inspected at pin | No account required for MVP; private S3 bucket ([ADR-0004](adr/0004-private-object-storage-signed-urls.md)). Checkout JSON errors can carry a plugin client code (`plugin.<slug>` via `pluginsdk.WithClientCode`), a `details` object (`WithDetails`), and HTTP 503 (`UnavailableError` / `IsUnavailable`; `httpx.ErrorBody.Details`) (PR-1597, shopanda#650). The E3 step uses that for `plugin.metaldogs.design_unavailable` and `plugin.metaldogs.validation_unavailable`. |
| SSR storefront with themes, UI slots, asset manifest | Inspected at pin | Cart and checkout pages are reused from Shopanda; only the customizer is custom ([ADR-0002](adr/0002-storefront-customizer-and-shopanda-checkout.md)). SSR checkout confirms a Stripe PaymentIntent (`themes/default/templates/checkout_confirm.html`, POST then 303 then GET, `payment.stripe.publishable_key`, `GET /checkout/payment/return`) (PR-1598, shopanda#651). That return route is out-of-scope in `PublicProductVisibilityRoutes` (PR-1599, shopanda#653). This row does not record a Stripe test-mode run. On this pin, `order_confirmed` lines and the storefront order pages (`checkout_confirm.html`, `account_order_detail.html`) include `VariantID`, `SKU`, and public `order_item` extensions (PR-1603, [CR-38](cr-rounds/CR-38-upg12-pin-084d1206.md)). The filter is visibility-only. `metaldogs.design_id` is private, so that email and both pages omit it ([CR-40](cr-rounds/CR-40-did1-hide-design-id.md)). Hook `order.line.display` appends derived fields, and `Kind=image` is an https-only `<img>` (PR-1605, [CR-39](cr-rounds/CR-39-upg13-pin-7ab17606.md)). The payload includes `language` (`OrderLineDisplayLanguage()`): request language on storefront pages, `orders.language` on the confirmation email, store language when that column is null (PR-1607, [CR-41](cr-rounds/CR-41-upg14-pin-98d67491.md)). Metal Dogs registers `order.line.display` when the plugin is enabled, `order_snapshot.enabled` is true, `thumbnail_signing_key` is set, and `public_base_url` is https, and that hook appends `OrderThumbnailURL` ([CR-42](cr-rounds/CR-42-e6b-order-thumbnail-display.md)). |
| `order.created` / `order.failed` published | Inspected at pin (PR-1088, PR-1601). `finishCreatedOrder` snapshots cart→order extensions, then publishes `order.created` (`internal/application/checkout/create_order_step.go`). A snapshot error still publishes, then returns the error. `Workflow.Execute` retries `create_order` once before compensate. On this pin `check_payment_method` and `quote_shipping` run before `reserve_inventory` (PR-1913), so the E3 step still runs before `create_order` ([CR-44](cr-rounds/CR-44-upg15-pin-8072c0db.md)). Payload is `OrderCreatedData` (order id, customer id, contact email, currency, item count) and has no line extensions | Prefer `order.paid` for fulfilment; tolerate `order.created` followed by `order.failed` if checkout compensates. E4b subscribes when `plugins.metaldogs.order_snapshot.enabled` is true ([CR-34](cr-rounds/CR-34-e4b-order-source.md)). That flag defaults to false, so a real order gets no snapshot until it is turned on |
| Plugin shipping and payment methods, async payment settlement | Inspected at pin (PR-2008, PR-2009; [CR-44](cr-rounds/CR-44-upg15-pin-8072c0db.md)) | `RegisterShippingMethod` / `RegisterPaymentMethod` with merchant settings; `CapPayments` and `Host.Payments()` `MarkPaid` / `MarkFailed` after a verified provider webhook. Not used by Metal Dogs. Candidate seam for P2/P3 only if a POD flow needs it |
| Plugin shipment status update | Inspected at pin (PR-1400) | `IntegrationShipmentStatusUpdater.ApplyShipmentStatus` for POD status sync (track P) |
| Public catalog price and on-hand stock | Inspected at pin ([shopanda#573](https://github.com/akarso/shopanda/pull/573)); E1 guest product and variant offer reads contract-tested (CR-18) | Guest product and variant reads include a `PublicOffer` sibling (`amount` in minor units or `null`, `currency`, `in_stock`, `variant_id` only when `amount` is set). List and category lists use `meta.offers[<product id>]`; product detail uses `meta.offer`; variant list uses `offers[<variant id>]`; variant detail uses `offer`. Search and admin reads omit offers. E1 feature tests read the custom tee through these guest responses (PLN host; `amount` is the stored net price; stock 0 is `in_stock: false`). |

Product assumptions still open (section 10 of the project description) are resolved by slices `G1`, `P0`, `O1`, and `S6`; each closes with an ADR.

---

## 2. Delivery rules for every slice

A slice is **done** only when all of the following hold:

1. **Dark by default.** New behaviour is unreachable in production until explicitly enabled: plugin config flag (`plugins.metaldogs.*`), route returns `404` when disabled, template `status = draft`, provider adapter `fake` unless configured.
2. **Expand/contract migrations only.** Add columns/tables first, backfill, switch reads, remove later in a separate slice. Workers and HTTP servers may run mixed versions during deploy.
3. **Idempotent commands.** Anything that can be retried (generate, approve, attach to cart, snapshot, submit to POD) carries an idempotency key or natural unique constraint, and a duplicate returns the first result.
4. **No paid calls in CI.** AI and POD adapters have a `fake` implementation used by default in tests and local dev. Real calls are opt-in smoke tests.
5. **Tests at the right level** (see §7): domain unit tests, feature tests through HTTP/worker with real PostgreSQL, contract tests with sanitized fixtures for every adapter touched.
6. **Observability for every async boundary:** structured log with `design_id`, `job_id`, `correlation_id`, attempt, duration, terminal reason.
7. **Docs updated in the same change:** API contract, status transitions, ADR if a decision was made, runbook if a new failure mode exists.
8. **Rollback path stated** in the PR: flag off, or revert with the migration remaining compatible.

---

## 3. Tracks

```mermaid
flowchart LR
    F[F · Foundation & platform]
    G[G · Generation quality]
    C[C · Customizer domain & API]
    S[S · Storefront]
    E[E · Commerce integration]
    P[P · Fulfillment / POD]
    O[O · Trust, privacy, cost, ops]
    X[X · Expansion]
    D[D · Documentation cadence]

    F --> G & C & E
    G --> C
    C --> S
    C --> E
    E --> P
    G --> P
    F --> O
    C --> O
    E --> X
    P --> X
    D -.-> F & G & C & S & E & P & O & X
```

| Track | Owns | Public API it exposes to other tracks |
| --- | --- | --- |
| **F** Foundation | Repo layout, Shopanda fork/upstream sync, plugin skeleton, config flags, CI, test harness, storage, observability | `plugins/metaldogs` skeleton, feature flags, test helpers |
| **G** Generation quality | Template definition format, provider port + adapters, prompt versioning, output validation, mockup compositing, production artwork | `generation` module: `Generate(ctx, GenerationRequest) → GenerationResult`, `Validate`, `ComposeMockup`, `PrepareProductionArtwork` |
| **C** Customizer | Templates catalog, uploads, designs, generation jobs orchestration, approval, assets | REST `/api/customizer/*`; application services used by E |
| **S** Storefront | Vanilla JS customizer UI, mobile capture, polling, previews, accessibility | Static assets served under the shop origin |
| **E** Commerce | Shopanda catalog setup, cart attach, checkout validation, order design snapshot, admin views | Cart line extension `metaldogs.design_id`; `OrderDesignSnapshot` read API for P |
| **I** Plugin copy (proposed) | Customizer UI strings and API error messages. E6b localizes only the order-line thumbnail label and alt | Not scheduled. Not on the milestone graph. Not part of M3 or M4 |
| **P** Fulfillment | POD selection, artwork spec, manual fulfillment, automated submission, status sync | Fulfillment status on snapshot |
| **O** Trust & ops | Consent copy, retention/deletion, cost caps, rate limits, monitoring, backups | Policies enforced in C/G; dashboards; runbooks |
| **X** Expansion | Template authoring at scale, hoodies, Etsy decision, accounts, SSE | — |
| **D** Documentation | Diagrams, ADRs, runbooks, READMEs at every CR-round closure | — |

---

## 4. Milestones

```mermaid
timeline
    title Capability milestones (ordered, undated)
    M0 Bootstrap : Fork builds and runs locally : Plugin registered behind flag : CI runs tests on PostgreSQL
    M1 Generation validated : Provider chosen (ADR-0008) : 5 templates pass quality bar on real photos : Cost per accepted artwork known
    M2 Walking skeleton : Template gallery → upload → generate → preview : Fake provider by default, real behind flag : Hidden route, not purchasable
    M3 Purchasable MVP : Approve → cart → Shopanda checkout → order with snapshot : Production artwork prepared : Manual POD fulfillment via runbook : Public launch candidate
    M4 Operational : Retention and deletion enforced : Cost caps and alerts : Automated POD submission and status sync : Game-day verified runbooks
    M5 Scale catalog : 100+ templates via authoring workflow : Hoodies : Etsy channel decided
```

| Milestone | Closes when these slices are done | User-visible result |
| --- | --- | --- |
| **M0** | F0 F1 F2 F3 F4 D0 | Nothing visible; deployable fork with inert plugin (F0–F4 closed; D0 open) |
| **M1** | G0 G1 G2 | Internal: evaluation report, accepted provider ADR, template format v1 |
| **M2** | C1 C2 C3 C3b C4 C5 C8 S1 S2 S3 S4 G2b G3 G4 G6 O1 | Hidden `/customize` flow works end to end with previews |
| **M3** | C1b C6 C7 E1 E2 E3 E4a E4b E5 E6a E7 S5 S6 G5 P0 P1 O2 O4 | Customers can buy; orders carry immutable artwork; fulfilment manual |
| **M4** | P2 P3 P4 O3 O5 O6. E6b is done ([CR-42](cr-rounds/CR-42-e6b-order-thumbnail-display.md)); M4 stays open for the rest | Hands-off fulfilment, cost and privacy controls, monitoring. The confirmation email and both order pages can show the design thumbnail when the snapshot flag, the signing key, and an https `public_base_url` are set |
| **M5** | X1 X2 X3 (X4 X5 only if justified) | Catalog growth, second product, channel decision |

---

## 5. Slice dependency graph

```mermaid
flowchart TD
    subgraph F[Foundation]
        F0[F0 Repo & Shopanda baseline]
        F1[F1 Plugin skeleton + flag]
        F2[F2 CI & PostgreSQL test harness]
        F3[F3 Observability baseline]
        F4[F4 Private object storage]
    end
    subgraph G[Generation]
        G0[G0 Offline evaluation harness]
        G1[G1 Provider spike on real photos]
        G2[G2 Template format v1 + prompt versioning]
        G3[G3 Output validation]
        G4[G4 Mockup compositing]
        G5[G5 Production artwork prep]
        G2b[G2b Design texts + per-ink prompts]
        G6[G6 Per-ink generation + mockups]
    end
    subgraph C[Customizer API]
        C1[C1 Templates read API]
        C1b[C1b Template thumbnails]
        C2[C2 Uploads]
        C3[C3 Designs + ownership token]
        C4[C4 Generate job + polling]
        C5[C5 Preview assets]
        C6[C6 Approve]
        C7[C7 Regeneration limits]
        C8[C8 Colour pair + bottom title]
    end
    subgraph S[Storefront]
        S1[S1 Shell + gallery]
        S2[S2 Design form + upload]
        S3[S3 Progress + resume]
        S4[S4 Preview + approve]
        S5[S5 Size + add to cart]
        S6[S6 Mobile & a11y hardening]
    end
    subgraph E[Commerce]
        E1[E1 Catalog product + variants]
        E2[E2 Cart line design attach]
        E3[E3 Checkout validation]
        E4a[E4a Order snapshot, flag off]
        E4b[E4b Real order source]
        E5[E5 Admin snapshot & artwork access]
        E6a[E6a Order thumbnail link]
        E6b[E6b Confirmation display]
        E7[E7 Tee colour variants]
    end
    subgraph P[Fulfillment]
        P0[P0 POD selection + spec + sample]
        P1[P1 Manual fulfillment]
        P2[P2 Automated submission]
        P3[P3 Status sync]
        P4[P4 Failure & cancellation handling]
    end
    subgraph O[Trust & ops]
        O1[O1 Consent & privacy copy]
        O2[O2 Retention & deletion]
        O3[O3 Cost tracking & caps]
        O4[O4 Rate limiting & abuse]
        O5[O5 Monitoring & game day]
        O6[O6 Backup & restore]
    end

    F0 --> F1 --> F2 --> F3
    F1 --> F4
    F0 --> G0 --> G1 --> G2
    G2 --> G3 --> G4
    F2 --> C1
    G2 --> C1
    F4 --> C2
    C1 --> C3
    C2 --> C3
    C3 --> C4
    G2 --> C4
    F3 --> C4
    C4 --> C5
    G3 --> C5
    G4 --> C5
    C5 --> C6
    C4 --> C7
    C1 --> S1 --> S2 --> S3 --> S4 --> S5
    C1 --> C1b
    C1b --> S6
    C2 --> S2
    C3 --> S2
    C4 --> S3
    C5 --> S4
    C6 --> S4
    E2 --> S5
    S5 --> S6
    F1 --> E1
    E1 --> E2
    C6 --> E2
    E2 --> E3 --> E4a --> E4b --> E5
    E4b --> E6a --> E6b
    G2 --> G2b
    G2b --> G6
    G3 --> G6
    G4 --> G6
    C8 --> G6
    G6 --> C5
    G6 --> G5
    G2b --> C8
    C3 --> C8
    C8 --> S2
    G6 --> S4
    E1 --> E7
    E2 --> E7
    C8 --> E7
    E7 --> S5
    P0 --> G5
    G4 --> G5
    C6 --> G5
    G5 --> P1
    E5 --> P1
    P1 --> P2 --> P3 --> P4
    F1 --> O1
    C2 --> O2
    E4a --> O2
    C4 --> O3
    C4 --> O4
    F3 --> O5
    F4 --> O6
```

---

## 6. Slices

Each slice uses the same card. "Safe delivery" explains why the site does not break when the slice is merged and deployed alone.

### Track F — Foundation & platform

#### F0 · Repository and Shopanda baseline — size M — **DONE** (CR-01, 2026-11-05)

- **Goal:** This repository builds and runs Shopanda unchanged, pinned to a specific upstream commit, with an `upstream` remote and a documented sync procedure.
- **Scope:** Fork layout per ADR-0001; `storefront/` and `plugins/metaldogs/` directories created empty; `.gitignore` for IDE and local files; Metal Dogs owns `docs/` (upstream docs not vendored).
- **Out of scope:** Any Metal Dogs code.
- **Depends on:** —
- **Tests:** Upstream ImportBoundary passes on the pin; full upstream suite remains available via upstream CI workflow in-tree.
- **Safe delivery:** No behaviour change.
- **Docs:** ADR-0001 → Accepted; runbook `shopanda-upgrade.md` gets real commands; `AGENTS.md` gets the real build/test commands; [`UPSTREAM_PIN.md`](UPSTREAM_PIN.md).
- **Exit:** `go build -o app ./cmd/api` succeeds; `./app dev` serves the default Shopanda storefront locally (after `./app setup`).
- **Pin (F0):** `56818946…`. **Current pin:** see [`UPSTREAM_PIN.md`](UPSTREAM_PIN.md) (`8072c0db…`, shopanda#1022). Ticket 02 removed `cmd/api/metaldogs_catalog.go`. Ticket 00d: `metaldogs:catalog-seed` is bound by upstream `runPluginCLICommand` (`register_products.go` only registers the plugin). Ticket 00e: pin includes `WithRequeueTerminal`, `Host.PlatformConfig`, and `cmd/api/plugin_boot.go`. Ticket 03b calls `Queue.Requeue` with `WithRequeueTerminal`, `pluginsdk.RequireQueueDriver`, and `bootServePlugins` / `bootWorkerPlugins`. Ticket 00f: non-UUID job ids are not-found on the pin; `job_queue.go` is not a Metal Dogs edit. Ticket 00g: `ReadableStorage.Read` takes a context; `localfs/storage.go` matches the pin. Ticket 05: cart extension tests are race-free (`go test -race ./internal/application/cart/` in `scripts/ci/unit.sh`).

#### F1 · Plugin skeleton behind a flag — size S — **DONE** (CR-02, 2026-11-06)

- **Goal:** `plugins/metaldogs` registers as an external plugin, enabled by `plugins.metaldogs.enabled` (default `false`), exposes `GET /api/customizer/enabled` only when enabled (not a process probe).
- **Scope:** `Plugin` implementation; config struct; registration line in `cmd/api/register_products.go` (F1 landed it in `register_plugins.go`); internal layout `domain/`, `application/`, `ports/`, `adapters/`, `httpapi/`; **verification tasks** for custom job types and plugin migrations with the result written into ADR-0003.
- **Tests:** Import-boundary; `registerPlugins` enabled/disabled (route + CollectMigrations); Cache-Control `no-store` for `/api/customizer/*` via shared prefix list.
- **Safe delivery:** Flag default off; `/api/customizer` on no-cache prefix list.
- **Docs:** `architecture/overview.md` module layout confirmed; ADR-0003 verification notes.

#### F2 · CI and PostgreSQL test harness — size S — **MERGED** (CR-03 + fixes, 2026-11-06)

- **Goal:** CI runs unit + feature tests against a real PostgreSQL; a shared test helper creates a unique schema per `OpenIsolated` call and runs plugin migrations into it.
- **Scope:** CI workflow; `testutil` with DB fixture, fake clock, fake ID generator; coverage reporting; dedicated `integration-metaldogs` job (decoupled from Shopanda DSN suite).
- **Tests:** The harness itself is exercised by a trivial repository round-trip test plus pool/same-slug/cleanup canaries.
- **Safe delivery:** CI only.
- **Docs:** `runbooks/local-development.md` test section; `AGENTS.md` commands.
- **Open gate:** Origin Actions billing still blocks live green proof of `CI / integration-metaldogs` on `origin`. When billing returns: require that check name on `main` branch protection, confirm green, then close CR-03. Shopanda DSN reds cannot fail this job.

#### F3 · Observability baseline — size S — **DONE** (CR-04, 2026-11-06; pin absorb 2026-11-08)

- **Goal:** Structured logging with `correlation_id` propagated from HTTP request to enqueued job; metrics hooks for job duration/attempts; health reports queue readiness (depths on admin).
- **Platform (Shopanda):** `request_id` injection on Enqueue, `SyncJobContext.Attempts`, `JobResult` metrics, `CountsByType` — [shopanda#568](https://github.com/akarso/shopanda/pull/568) merge at pin `a8cbcb18`.
- **Platform residuals (Metal Dogs only until upstreamed):** `App.BoundQueue()` is unused by the plugin after MIG3b ([CR-26](cr-rounds/CR-26-mig3b-pluginsdk-group-b2.md)). Sync-handler payload `request_id`→ctx reinjection remains; product correlation depends on it.
- **Vendor (Metal Dogs):** `correlation_id` log alias; public `GET /api/customizer/health` (`Host.Jobs()` bound / `CapJobs` only); admin depths via `Host.Jobs().CountsByType` (`jobs.read`); `obs.ping` (Enqueue + ctx reinjection + log fields; HTTP→worker E2E follow-up).
- **Tests:** Enqueue `request_id`; sync handler ctx reinjection; public `Host.Jobs()` probe; admin counts-error path; worker `JobResult` after Complete/Fail.
- **Safe delivery:** Additive; flag still default off. Public health does not run `CountsByType` or expose typed degrade reasons.
- **Docs:** runbook diagnosis; CR-04. Upstream guide: [SYNC_JOB_OBSERVABILITY](https://github.com/akarso/shopanda/blob/8072c0db6cf9ce78cf8977b3311dc608f355afeb/docs/guides/SYNC_JOB_OBSERVABILITY.md).

#### F4 · Private object storage — size S — **DONE** (CR-05, 2026-11-07; pin absorb 2026-11-08)

- **Goal:** Plugin `AssetStore` over platform `media.SignedURLStorage` with namespaced private keys.
- **Scope:** Keys `private/blobs/metaldogs/...` enforced in mediastore; TTL cap; inline signed GET; no product shim ([shopanda#570](https://github.com/akarso/shopanda/pull/570) + [shopanda#571](https://github.com/akarso/shopanda/pull/571) at pin `a8cbcb18`). Local prefer `./var/media` (never FileServer). C2 landed Put + EXIF strip; ownership → C3; retention sweep → O2.
- **Tests:** Prefix reject; localfs ObjectKey→Put→GET contract; Init on fake SignedURLStorage.
- **Safe delivery:** Nothing writes yet. ADR notes remaining ops limits (S3 bucket policy, log redaction).
- **Docs:** ADR-0004 Accepted (with honest limits); CR-05.

### Track G — Generation quality

#### G0 · Offline evaluation harness — size M — **DONE** (CR-07, 2026-11-08)

- **Goal:** A CLI (`metaldogs:eval`) that takes a template definition, a set of local photos, and a provider name, runs generation, writes outputs + a JSON report (latency, cost if reported, validation results) to a local folder. Default provider is `fake` (returns deterministic fixture images).
- **Scope:** `plugins/metaldogs/generation`: `ImageProvider` port, `fake` adapter, `PhotoBytes` + dimension cap, length-prefixed digest/`ProviderReqID`; `generation/eval` runner + JSON report (root parameters); CLI `metaldogs:eval` (no DB). Template file stub (JSON/YAML) until G2.
- **Tests:** Fake determinism / seed collision / empty photo bytes / cancel; distinct output names; CLI registration (media optional) + non-zero exit on sample fail.
- **Safe delivery:** CLI only for eval. Without media: eval CLI registers, customizer HTTP/AssetStore stay off (fail-closed). With media: full plugin surface.
- **Docs:** ADR-0008 remains Proposed (provider TBD at G1); evaluation criteria unchanged; CR-07.

#### G1 · Provider spike on real photos — size M (opt-in, paid) — **SCAFFOLD DONE** (CR-08, 2026-11-08); **exit gate open**

- **Goal:** Answer project-description questions 1, 2, 3, 7: fidelity of dog + pattern + text, cost per accepted artwork, print usability (transparency/background), typography correctness for Polish names of varied length.
- **Scope (shipped):** OpenAI Images adapter (`gpt-image-2.5-sunburst`, `image[]`, no `response_format`); 5 spike templates; scorecard example; OCR name heuristic stub; `metaldogs:eval -provider openai`.
- **Scope (operator):** ≥20 local photos; paid runs; human scorecards; ADR accept if pass.
- **Tests:** Contract httptest fixtures (MIME / no `response_format` / 400); smoke behind `METALDOGS_SMOKE=1` (not default CI).
- **Safe delivery:** Never runs in CI; no production route; keys via `METALDOGS_OPENAI_API_KEY`.
- **Docs:** ADR-0008 Proposed with OpenAI candidate; [`architecture/generation-quality.md`](architecture/generation-quality.md); CR-08.
- **Exit gate:** Quality bar met for ≥4 of 5 templates; cost per accepted artwork acceptable including failed attempts. Both inks are evaluated per template: white artwork for the black tee and black artwork for the white tee, each generated from its own prompt ([ADR-0010](adr/0010-tee-colour-pairs-and-design-texts.md)). If not met, iterate within G1 before continuing M2.

#### G2 · Template definition format v1 and prompt versioning — size M — **DONE** (CR-09, 2026-11-09)

- **Goal:** Declarative `Template` with: id, status (`draft|published|retired`), genre, style category, reference pattern asset, prompt instructions and model parameters, photo requirements (`head_front|head_angle|full_body_profile|...`, background and lighting hints), editable text fields (name, max length, allowed characters) and fixed texts, output configuration (canvas size, print area, monochrome), `version`.
- **Scope:** `metaldogs_templates` migration; domain Validate + content hash; `metaldogs:templates validate|load|publish|retire`; five YAML under `plugins/metaldogs/templates/`; eval accepts v1 + `-dog-name`.
- **Tests:** Table-driven validation; hash sensitivity; postgres load/version bump/publish/retire; eval v1 fake run.
- **Safe delivery:** Templates load as `draft`; nothing published in this CR.
- **Docs:** `architecture/domain-model.md` Template section; `runbooks/template-publishing.md`; CR-09.

#### G2b · Design texts and per-ink prompts in the template format — size S — **DONE** (CR-47, 2026-12-22)

- **Goal:** The template format gains what the design form needs ([ADR-0010](adr/0010-tee-colour-pairs-and-design-texts.md)). Each editable text field has a `role`: `top_name` (the dog's name, top of the artwork) or `bottom_title`. A `bottom_title` field has `options` (predefined titles, printed as written) and `allow_custom` with `max_length` (default 30) and the charset. `prompt_instructions` has one entry per ink, `white` and `black`; publishing needs both.
- **Decided (owner, 2026-12-22):** predefined titles live on each template; every template has a bottom title.
- **Out of scope:** the display `title` shown in the gallery (S1). Translating the titles (track I).
- **Tests:** Validation table: publish without both inks fails; `bottom_title` with no options and `allow_custom` false fails; `max_length` bounds; content hash changes with options and per-ink prompts.
- **Safe delivery:** No migration (jsonb). Stored rows keep serving; their single prompt is read as white. Publish re-validates, so an old draft cannot be published. Until C8, generation uses the white prompt, and the design API and the public DTO take only `dog_name`.
- **Docs:** `architecture/domain-model.md` Template; `runbooks/template-publishing.md`; `plugins/metaldogs/templates/README.md`.

#### G3 · Output validation — size M — **DONE** (CR-10, 2026-11-09)

- **Goal:** Deterministic checks on provider output before it becomes a preview: exact canvas WxH, monochrome tolerance (un-premultiplied 16-bit), transparency warning, PNG decode integrity with IHDR size cap, near-uniform blank detection; dog-name OCR remains heuristic-only.
- **Scope:** `generation/validate.Validate` (hard fail: `decode_failed`, `dimensions_mismatch`, `not_monochrome`, `blank_or_low_detail`; `no_transparency` warning-only until ADR-0008 Accept; hard since G6, [CR-49](cr-rounds/CR-49-g6-per-ink-generation.md)). Wired into `metaldogs:eval` (`error_class=validation_failed`); job wiring deferred to C4. Not in G3: aspect-only checks beyond WxH, deeper “garbage” classifiers, byte-reading OCR, background-removal.
- **Tests:** Unit tests with fixture images for each rule; negative cases; eval fake run asserts `validation.status=pass`.
- **Safe delivery:** Pure functions; wired into the job in C4.
- **Docs:** Validation codes listed in `architecture/flows/generation-pipeline.md`; CR-10.



#### G4 · Mockup compositing — size S — **partial** (CR-15; web-sized base still open)

- **Goal:** Compose validated artwork onto a prepared black-tee mockup image (G6 added a white-tee placeholder base, [CR-49](cr-rounds/CR-49-g6-per-ink-generation.md)) within a defined print area, producing a web-sized preview PNG/WebP. No customer interaction with placement.
- **Scope (partial):** `generation/mockup.Compose` (contain-scale + center; dimension cap; longest-edge ≤1024 when base exceeds it). Embedded fixture is still an **80×100 placeholder** — not a real web-sized garment base; template `output_config.print_area` not yet driving placement. Close when a real web-sized base lands (or docs stop calling the preview web-sized).
- **Tests:** Unit: placement/bounds/letterbox+alpha; worker asserts mockup asset on fake preview_ready.
- **Safe delivery:** Pure function; wired from generate worker in C5.
- **Docs:** Pipeline stage contract; CR-15.

#### G5 · Production artwork preparation — size M — **partial** (G5a / [CR-36](cr-rounds/CR-36-g5a-production-artwork.md); open until P0)

- **Goal:** From the approved artwork, produce the production file matching the POD specification (resolution, dimensions, transparency, colour profile), compute checksum, store as `production` asset linked to the approved design version.
- **Status:** G5a runs that pipeline when `plugins.metaldogs.production_spec` is present and complete (`width_px`, `height_px`, `dpi`, `require_transparency`, `color_profile` = `srgb` only, `upscale_policy` = `reject|upscale`). No defaults and no printer numbers in the repo. The section absent: the job still errors `pending_spec` and the version stays `pending`. The section present with any field missing or invalid ends that plugin's Init: worker, scheduler, and the jobs CLI refuse to start; `serve` starts with metaldogs inactive (no routes and no jobs). G5 stays open until P0 records the real provider and file values ([ADR-0009](adr/0009-pod-provider-and-catalog-modelling.md)).
- **Scope:** `production.Prepare` fits the approved PNG (aspect within 1%, Lanczos downscale, `reject` or `upscale` when smaller, transparency check). Job `integration.sync.metaldogs.prepare_production_artwork` enqueues with `MaxRetries=3`. Permanent failures (`too_small`, `aspect_mismatch`, `transparency_required`, `artwork_unreadable`) set `production_status=failed` and `production_failure_reason` (migration `017`) and end that delivery (`max_retries = attempts`). Storage or database errors retry. Reclaim of `failed`/`cancelled` may set `attempts=0` and raise `max_retries` together; stale `processing` leaves `attempts` alone. A version already `ready` is a no-op. When the handler sets `ready`, it calls `(*metaldogs.Plugin).FillSnapshotProduction` (E4a, [CR-32](cr-rounds/CR-32-e4a-order-design-snapshot.md)); that error is logged and does not fail the job. The `reconcile_snapshots` cron still fills NULL production columns later, and only with an `OrderSource` bound (E4b).
- **Tests:** `production.Prepare` rules, DPI/sRGB, checksum; settings absent, complete, each missing field, bad profile/policy; Postgres seam `TestPrepareProductionJob` (ready and filled snapshots, `too_small`, upscale, aspect, transparency, unreadable, spec absent, rerun no-op, storage retry, fill error). [CR-36](cr-rounds/CR-36-g5a-production-artwork.md).
- **Safe delivery:** No new flag. Without the spec section the path is the previous `pending_spec` stub. A failed prepare job stays on that job ([`runbooks/generation-job-stuck-or-failed.md`](runbooks/generation-job-stuck-or-failed.md)) and does not block checkout until P2 requires it. E5 ([CR-35](cr-rounds/CR-35-e5-artwork-access.md)) returns `production: null` when the snapshot has no production asset.
- **Docs:** [`architecture/flows/checkout-snapshot-and-fulfillment.md`](architecture/flows/checkout-snapshot-and-fulfillment.md); [`runbooks/generation-job-stuck-or-failed.md`](runbooks/generation-job-stuck-or-failed.md); [ADR-0006](adr/0006-design-and-job-status-model.md); [ADR-0009](adr/0009-pod-provider-and-catalog-modelling.md); `configs/config.example.product.yaml`; [CR-36](cr-rounds/CR-36-g5a-production-artwork.md).

#### G6 · Per-ink generation, validation, and mockups — size M — **DONE** (CR-49, 2026-12-23)

- **Goal:** The generate job uses the design's colour pair (C8): the template prompt for that ink. The artwork is never recoloured to make the other pair ([ADR-0010](adr/0010-tee-colour-pairs-and-design-texts.md)). Validation hard-fails `no_transparency` (warning-only since G3) and a new `ink_mismatch` when opaque pixels are not the pair's ink. The mockup uses the base for the pair's tee colour: white artwork on the black tee, black artwork on the white tee.
- **Depends on:** G2b, G3, G4, C8.
- **Tests:** White-ink and black-ink transparent fixtures pass. An opaque background fails `no_transparency`. The wrong ink fails `ink_mismatch`. The mockup for each pair uses its base. The fake provider returns a per-ink fixture.
- **Safe delivery:** Plugin flag; fake provider by default.
- **Status:** `validate.Validate` takes the job's ink: `ink_mismatch` (over 1% of ink pixels more than 64 levels off the ink), `no_transparency` hard, blank when solid ink covers under 0.3% or over 90% of the canvas, colour check from alpha 16. The fake draws the request's ink on transparency. The mockup base follows the job's ink (`BasePNGFor`); the white-tee base is a placeholder like the black one, so G4 stays partial. The thresholds are not calibrated on real output (G1 exit gate). [CR-49](cr-rounds/CR-49-g6-per-ink-generation.md).
- **Docs:** `architecture/flows/generation-pipeline.md` validation codes; [ADR-0010](adr/0010-tee-colour-pairs-and-design-texts.md).

### Track C — Customizer domain & API

#### C1 · Templates read API — size S — **DONE** (CR-11 / PR #23)

- **Goal:** `GET /api/customizer/templates?genre=` and `GET /api/customizer/templates/{id}` returning only `published` templates with DTOs (no prompts, no model parameters, no reference pattern URLs beyond a thumbnail signed URL).
- **Scope:** Public-read SQL projection (`ListPublished` / `GetPublishedByID` never select prompt/model/hash/path columns); http-owned DTOs; catalog wired in plugin Init; `thumbnail_url: null` until asset ingest; `404` for draft/retired/unknown; platform `Cache-Control: no-store`.
- **Tests:** Feature tests for filtering, draft/retired exclusion, list+get secret omission, nil-catalog `503`, store-error `500`, caching headers (`no-store` prefix).
- **Safe delivery:** Flagged; no published templates exist yet.
- **Docs:** API contract in `architecture/api.md` (created here); CR-11.

#### C1b · Template thumbnails — size S — proposed

- **Goal:** Ingest one preview image per template version (operator CLI, private storage); `thumbnail_url` in the templates API becomes a short-TTL signed URL instead of `null`; the S1 gallery shows it in place of the placeholder block.
- **Tests:** Ingest validation (type, size, dimensions), signed URL TTL, `null` when absent, DTO contract.
- **Safe delivery:** Gallery keeps the placeholder while `thumbnail_url` is null. Required before `customizer_public` is turned on in production. The `/customize` CSP allows images from `'self'`, `data:` and the hosts in `plugins.metaldogs.customizer_image_hosts` (S4), so thumbnails signed on the bucket need no further CSP change.
- **Docs:** `architecture/api.md`, template publishing runbook.

#### C2 · Uploads — size M — **DONE** (CR-12 / PR #24)

- **Goal:** `POST /api/customizer/uploads` (multipart) → `SourceAsset` in private storage; server-side checks: size limit, real MIME by sniffing, decode to verify format and dimensions, min/max dimensions, EXIF stripped, re-encoded; returns `upload_id` and a short-lived signed preview URL; uploads expire if not attached to a design (O2).
- **Scope:** Migration `003` `metaldogs_assets` (`owner_ref` nullable, `UNIQUE(storage_key)`); `DecodeConfig` OOM gate + Orientation normalize + EXIF strip; SoftDelete-first compensating cleanup; in-process concurrency cap (`replicas × 4`, not IP — O4); retention stub only (sweep + orphan-blob reconcile = O2).
- **Tests:** Feature: happy / wrong MIME / WebP / dims / corrupt / 413 / missing / nil 503; unit: IHDR bomb, Orientation=6, cleanup paths; DSN Insert/Get/SoftDelete + unique key.
- **Safe delivery:** Flagged; storage private; unauthenticated until C3 (`owner_ref` reserved); no sweep yet — ops must treat unattached uploads as sticky until O2.
- **Docs:** Limits + split TTL fields in `architecture/api.md`; ADR-0004 Put call site; CR-12.

#### C3 · Designs and ownership token — size M — **DONE** (CR-13 / PR #28)

- **Goal:** `POST /api/customizer/designs` with `template_id`, texts, `upload_id` → `Design` in `draft` with a capability token (ADR-0007) returned once; `GET /api/customizer/designs/{id}` requires the token; `PATCH` texts/upload allowed only in `draft`/`generation_failed`/`preview_ready`.
- **Scope:** Migration `004` `metaldogs_designs`; domain Design + text charset validation; Bearer token (hash only stored); bind upload `owner_ref` to design id; signed source preview on DTO.
- **Tests:** Unit: status transitions, texts, token hash; feature: create+token, Bearer GET/PATCH, 404 auth, unpublished template 422; DSN CreateBound + bind exclusivity.
- **Safe delivery:** Flagged.
- **Docs:** ADR-0006, ADR-0007 → Accepted; api.md designs; CR-13.

#### C3b · Create retry returns the same design — size S — **DONE** ([CR-51](cr-rounds/CR-51-c3b-create-retry.md), 2026-12-28)

- **Goal:** A create whose answer was lost and is sent again **from the same page** returns the design it made, not `upload_already_attached` and a second design (found in S2 review, CR-50). After a reload the token is gone: S3 keeps the pending create.
- **Scope:** Optional client-minted `owner_token` on create; replay when the token authorizes the upload's design and the inputs match (`200`); the customizer mints a token per upload. No migration.
- **Tests:** Application replay rules; DSN: concurrent creates with one token make one design; page token, retry and smoke with a cut create response.
- **Docs:** ADR-0007 amendment; api.md; CR-51.

#### C4 · Generate job and status polling — size L — **DONE** (CR-14)

- **Goal:** `POST /api/customizer/designs/{id}/generate` (with `Idempotency-Key`) creates a `GenerationJob`, enqueues `integration.sync.metaldogs.generate`, moves design to `generating`; `GET /api/customizer/generation-jobs/{id}` returns status, attempt, user-facing error code, `retry_after`. Worker: prepare input → provider call (fake by default) → validation (G3) → store artwork asset → `preview_ready` or `generation_failed`.
- **Scope:** Retry policy (transient only, bounded, backoff); per-design mutex so two jobs cannot run concurrently; provider/model/prompt version recorded on the job; cost and latency recorded.
- **Tests:** Unit: job state machine, retry classification; feature: HTTP → job row → worker run with fake provider → preview_ready; duplicate request with same key returns same job; concurrent requests create one job; permanent failure terminal; worker crash mid-job (simulated) is recovered by queue lease expiry.
- **Safe delivery:** Flagged; provider `fake` unless `plugins.metaldogs.generation.provider` set (C4 accepts only `fake`).
- **Docs:** `architecture/flows/generation-pipeline.md`; runbook `generation-job-stuck-or-failed.md` → real content; ADR-0003 Accepted.

#### C5 · Preview assets — size S — **partial** (CR-15; blocked on G4 web-sized base)

- **Goal:** Design response includes signed URLs (short TTL) for `artwork_preview` and `mockup_preview`; mockup produced in the generate job after validation (G4).
- **Scope (partial):** Worker persists artwork before mockup (`PersistArtwork`); compose/key/decode permanent; mockup Put transient; prior mockup/artwork blobs deleted after soft-delete; design GET signs only when job.DesignID, asset owner_ref, and type match (lookup I/O → 500). Still blocked on G4 web-sized base for customer-quality mockups.
- **Tests:** Unit: ownership/type/signer/I/O cases; worker mockup; Postgres CompleteSuccess mockup replace.
- **Safe delivery:** Flagged.
- **Docs:** `architecture/api.md` design DTO; pipeline compose stage; CR-15.

#### C6 · Approve — size M — **DONE** (CR-16)

- **Goal:** `POST /api/customizer/designs/{id}/approve` (idempotent) freezes the current artwork as `DesignVersion` with checksum, template version, texts, provider/model/prompt versions; design → `approved`; enqueues `integration.sync.metaldogs.prepare_production_artwork`. G5a runs that job when `production_spec` is set ([CR-36](cr-rounds/CR-36-g5a-production-artwork.md)); with no spec the handler still errors `pending_spec` and leaves the version `pending`. Approved designs reject further edits and regeneration; "change it" creates a new design cloned from the approved one.
- **Tests:** Unit: approve only from `preview_ready`; immutability enforced; feature: double approve returns same version; clone creates new draft with new token (source bytes Put-copied). DSN: `ApproveBound` unique + status race.
- **Safe delivery:** Flagged; migrations `013`/`014` (versions + append-only/FK). C6 enqueued prepare with `MaxRetries=1`. G5a enqueues with `MaxRetries=3`; `pending_spec` and validation still end that delivery (`max_retries = attempts`). Approve conflict never uses `Admin.Retry` (type-scoped cancelled/stale-processing UPDATEs; failed/done stay terminal).
- **Docs:** ADR-0005 Accepted for DesignVersion/approve. OrderDesignSnapshot is implemented in E4a ([CR-32](cr-rounds/CR-32-e4a-order-design-snapshot.md)). E4b reads it from `Host.Orders()` when the flag is on ([CR-34](cr-rounds/CR-34-e4b-order-source.md)). The flag defaults off.

#### C7 · Regeneration limits — size S — **DONE** (CR-17)

- **Goal:** Max attempts per design (config, default 3) enforced in the domain; UI-visible remaining count; cooldown between attempts; exceeding → `429` with `limit_reached` code.
- **Scope:** Design DTO exposes attempt budget + `retry_after` (cooldown lockout only); config `cooldown_seconds` (default 30, `0` disables); hard cap checked before cooldown; spent budget → `429` `limit_reached` (no `Retry-After`); cooling down → `429` `cooldown` with header + JSON `retry_after` + `job_id` when known. Cooldown anchor is terminal `finished_at` only (active latest → full-window wait; null `finished_at` / missing latest → `503` `unavailable`). Design `GET`/`PATCH`/`approve` view match that fail-closed rule (`PATCH` preflights before write; post-commit view failure includes committed `design` + preflight `retry_after`; approve preview I/O → `503` + `version_id`; post-commit source metadata I/O → `500`, retry safe). **Policy:** every `RequestGeneration` (including after `generation_failed`) consumes budget and cooldown; provider-fault refunds are a follow-up.
- **Tests:** Unit: limit boundary + `finished_at` CooldownAnchor; feature: 4th attempt inside window → `limit_reached`; cooldown then success; missing latest / null `finished_at` / job I/O → `503` with cause + ids; design GET/PATCH fail-closed + active `retry_after`; approve view / post-commit source `500`; HTTP `429` bodies include `job_id`.
- **Safe delivery:** Lower risk once enabled; purely restrictive. Config-only (no migration).
- **Docs:** `architecture/api.md`; [`CR-17`](cr-rounds/CR-17-c7-regen-limits.md).

#### C8 · Design colour pair and bottom title — size M — **DONE** (CR-48, 2026-12-22)

- **Goal:** A design has `tee_colour` (`black` with white ink, or `white` with black ink) and a checked bottom title before anything is generated ([ADR-0010](adr/0010-tee-colour-pairs-and-design-texts.md)).
- **Shipped (two PRs):**
  - **Bottom title (PR 1):** `dog_name` and `bottom_title` are normalised (NFC, trim, inner spaces collapsed). A title matching an option ignoring case and spacing is stored as written; anything else is custom, needs `allow_custom`, and is checked for `max_length`, the charset and blocked words (embedded starter list plus `plugins.metaldogs.blocked_words`; whole words after folding accents and lookalike letters; the narrower `latin` charsets refuse small capitals and fullwidth forms). Errors are `422 invalid_texts` with `field` and `reason`. Generate re-checks stored texts. The template DTO shows roles, options and `allow_custom`. The adapter prompt places the name at the top and the title at the bottom; the shipped templates moved to `prompt_version: c8-v1`.
  - **Tee colour (PR 2):** migration `020` adds nullable `tee_colour` to designs, versions and snapshots and `ink` to generation jobs, and replaces both append-only triggers so the new columns are frozen. Create (optional) and PATCH (editable statuses; preview back to `draft`) take `tee_colour`; a white tee needs the template's black prompt (`tee_colours` on the template DTO). Generate refuses a design without one (`invalid_tee_colour`), records the ink on the job and compares it on replay and on the insert race; the worker uses that ink's prompt. Approve copies the tee colour into the version, the snapshot copies it from the version, and both DTOs show it (`null` before C8).
- **Records before C8:** null tee colour reads as black, null ink as white. Designs saved before C8 without a tee colour or `bottom_title` cannot generate until patched; no default is invented.
- **Out of scope:** checks per ink and the white-tee mockup (G6; until then a white-tee design previews on the black-tee mockup). Catalog variants per tee colour (E7). The design form (S2).
- **Safe delivery:** Expand-only migration (nullable columns). No new flag: the customizer is still hidden.
- **Docs:** `architecture/api.md`; `architecture/domain-model.md`; [ADR-0005](adr/0005-immutable-order-design-snapshot.md) amendment; ADR-0010 compliance; `plugins/metaldogs/README.md`; [CR-48](cr-rounds/CR-48-c8-colour-pair-bottom-title.md).

### Track S — Storefront

The customizer is a vanilla HTML/CSS/JS application served under the shop origin at `/customize` (ADR-0002). Each slice adds one screen and is hidden until `plugins.metaldogs.customizer_public = true`; before that, the route is reachable only with a preview query token for internal testing.

#### S1 · Shell and gallery — size M — **DONE** ([CR-46](cr-rounds/CR-46-s1-shell-gallery.md) / PR #72, #73, #74)

- **Goal (as shipped):** Mobile-first page at `/customize`, genre selector, template gallery with each template's Polish display `title` and a placeholder block (thumbnails are C1b), photo-requirement badges, one selection; state in `sessionStorage`. Templates gain a `title` language map (migration `019`). The plugin serves the files embedded from `storefront/` behind `customizer_public` or a preview token.
- **Tests:** Node built-in runner on the pure modules (API mapping and errors, catalog, state with throwing storage), no-external-URL and render-safety checks, run by `go test ./storefront/`. Go: gate, routes, settings, title validation, store round trip. The page smoke E2E moved to S2.
- **Safe delivery:** `customizer_public` false and no token by default: `/customize` is 404. A bad preview setting closes only the page.
- **Docs:** `storefront/README.md` (structure, conventions, test tooling, screen-to-API map); ADR-0002 Accepted.

#### S2 · Design form and upload — size M — **DONE** ([CR-50](cr-rounds/CR-50-s2-design-form.md), 2026-12-28)

- **As shipped:** the form ends at a created design ("Projekt zapisany"); Generate is S3. Photos over 2048 px or 20 MiB, and types other than JPEG/PNG, are shrunk in the browser and sent as JPEG. The created design (id, owner token, template) is kept in `sessionStorage` under `metaldogs.design.v1` for S3 to resume. Blocked words are checked on the server only. The opt-in page smoke is `storefront/e2e/smoke.mjs` (headless Chrome over the DevTools protocol, no npm).
- **Goal:** Colour pair choice (black tee with white artwork, or white tee with black artwork, C8); dog's name (top of the artwork); bottom title as a select of the template's titles plus "Inne" with a counter up to `max_length` (default 30); live validation mirroring template rules; template-specific photo instructions; `<input type="file" accept="image/*" capture="environment">` with gallery fallback; client-side preview before upload with change option; upload progress; server error mapping to friendly messages.
- **Tests:** Unit tests for validation mirror and error mapping; E2E happy path with fake provider. Adds the opt-in page smoke E2E moved from S1 (headless browser against `./app dev`, fake provider).
- **Safe delivery:** Hidden route.

#### S3 · Generation progress and resume — size S — **DONE** ([CR-52](cr-rounds/CR-52-s3-generation-progress.md), 2026-12-29)

- **As shipped:** "Utwórz podgląd" saves and starts generation; the flow ends at "Podgląd gotowy" without the picture (CSP `img-src` for the storage host is S4). A reload resumes the same job (stored `Idempotency-Key`), and a pending create is replayed. Failures offer "Spróbuj ponownie" (cooldown countdown, attempts left) or "Zmień zdjęcie". The smoke's failure path answers one job poll as failed through DevTools; the fake provider has no failure switch.

- **Goal:** Polling with backoff and jitter against C4; progress copy per job status; resume on page reload from stored design token; failure states with actionable options (retry within limit, change photo). From C3b (CR-51): keep the pending create (`upload_id`, `owner_token`, texts, tee colour) in `sessionStorage` until the save succeeds, and on reload replay it, so a lost answer followed by a reload also gets its design back. Before replaying, if a design id is stored, `GET /designs/{id}` first: a design that is no longer `draft` is refused as a replay (`upload_already_attached`), and resending the photo would make the duplicate C3b prevents.
- **Tests:** Unit tests for the polling state machine (timers injected); E2E failure path with fake provider forced to fail.

#### S4 · Preview and approve — size M — **DONE** ([CR-53](cr-rounds/CR-53-s4-preview-approve.md), 2026-12-29)

- **As shipped:** "Podgląd gotowy" shows two labelled pictures, *Na koszulce* (the mockup) and *Grafika* (the artwork on the tee's colour). "Wygeneruj ponownie (zostało: n)" while attempts remain, with the cooldown counted down and a confirmation that the current artwork is replaced for good. "Zatwierdź projekt" opens an inline confirmation that the artwork is final; the approved (or ordered) view is locked and survives a reload. Pictures load in production through `plugins.metaldogs.customizer_image_hosts` in the page CSP `img-src`, required with S3 media.

- **Goal:** Side-by-side or tabbed views clearly labelled *Artwork* and *On the tee* (the tee in the design's colour, G6); regenerate (remaining count); approve with explicit confirmation copy that the artwork is final; approved view locked.
- **Tests:** E2E approve; unit tests for view state.

#### S5 · Size selection and add to cart — size M — **DONE** (CR-55, 2026-12-30)

- **Goal:** Size picker from Shopanda variants in the design's tee colour (E1, E7); add to cart through E2; redirect to Shopanda cart page; design thumbnail visible in cart line via UI slot `cart.items` if feasible (**verify**), otherwise text label.
- **Tests:** E2E through to the Shopanda cart page with design attached (fake provider, test DB).
- **Safe delivery:** Hidden route until E2 and E3 are also enabled.
- **As shipped:** text label, not a thumbnail. The cart line carries public field `metaldogs.design_label` ("Projekt: <dog name>", snapshot, so the order line has it too). The approved view lists sizes in the design's tee colour by the SKU rule, adds the picked one and opens `/cart`; no price on the page. The page smoke runs through to the cart page. [CR-55](cr-rounds/CR-55-s5-size-add-to-cart.md).

#### S6 · Mobile and accessibility hardening — size M

- **Goal:** Verify camera capture on target iOS Safari and Android Chrome versions (project question 6); keyboard operation, focus order, labels, contrast, reduced-motion; error announcements; large-file upload resilience on mobile networks.
- **Tests:** Accessibility checks in E2E; manual device matrix recorded in `storefront/README.md`.
- **Safe delivery:** Non-functional improvements.

### Track E — Commerce integration

#### E1 · Catalog product and variants — size S — **DONE** (CR-18, 2026-11-12)

- **Goal:** One Shopanda product "Metal Dogs custom tee" with size variants and SKUs, pricing, tax class, and stock policy (ADR-0009). Delivered as a seed/CSV import and documented, not hand-edited in admin.
- **Tests:** Import script idempotent; feature test reads variants through Shopanda API.
- **Safe delivery:** Product unpublished/hidden in Shopanda until M3. Draft status and zero stock are independent protections; launch clears both.
- **Docs:** [ADR-0009](adr/0009-pod-provider-and-catalog-modelling.md) catalog modelling Accepted (fulfilment stays Proposed until P0); plugin README catalog section; [CR-18](cr-rounds/CR-18-e1-catalog.md). UPG4 ticket 02 runs the same command through `Host.CatalogSeed().Import` ([CR-21](cr-rounds/CR-21-upg4-pin-7c982b00.md)).

#### E2 · Cart line design attach — size M — **DONE** (CR-19, 2026-11-16)

- **Goal:** `POST /api/customizer/designs/{id}/add-to-cart` puts an approved design the caller owns onto the session cart as one line for a custom-tee size. The line carries `metaldogs.design_id` (private, plugin-only write, snapshot storage). The route does not accept or return a cart id. The same design on the same variant again changes nothing. A different design on that variant, or a custom-tee line that already exists with no design id, is `409`. `cart.validate` blocks a custom-tee line whose design is missing, unknown, expired, or neither `approved` nor `ordered`. It does not check ownership. The add route still accepts only `approved`. A design that does not match the custom tee is `metaldogs.design_mismatch`: since E7, a variant whose tee colour is not the design's; X2 will add another garment.
- **Tests:** Feature tests call the route and the public cart API on an isolated database ([CR-19](cr-rounds/CR-19-e2-cart-design-attach.md)).
- **Safe delivery:** The plugin master switch. The field, the route, and the hook exist only when the plugin is enabled. The hook skips a loaded product with a different slug. A parent outside the catalog read scope is a blocking issue, not a skip. A custom-tee line with no `design_id` blocks that line. "Inert without design id" applies to other loaded products only.
- **Docs:** [`architecture/api.md`](architecture/api.md); [`architecture/flows/design-to-order.md`](architecture/flows/design-to-order.md); [CR-19](cr-rounds/CR-19-e2-cart-design-attach.md). Cart and catalog reads go through `pkg/pluginsdk` ([CR-20](cr-rounds/CR-20-mig1-cart-pluginsdk.md)). `pending_line`, `ClassifyProductSlug`, and `DiscardEmptyGuestCart` ([CR-21](cr-rounds/CR-21-upg4-pin-7c982b00.md) ticket 04).

#### E3 · Checkout validation — size S — **DONE** (CR-30, 2026-11-22)

- **Goal:** When the plugin is enabled, checkout step `metaldogs_design_sale` runs at `before:reserve_inventory` and re-checks every custom-tee line with `validateDesignLine` (the same rules as `cart.validate`). `approved` and `ordered` designs that have not expired pass. A refusal stops checkout before stock is reserved and before an order is created. A cart with no custom-tee line is unchanged. The plugin master switch is the flag.
- **Tests:** `TestCheckout_DesignSale` calls `POST /api/v1/checkout` on an isolated database with the manual payment provider ([CR-30](cr-rounds/CR-30-e3-checkout-validation.md)). A refused design is `422` `plugin.metaldogs.design_unavailable` with every failing line. A port failure is `503` `plugin.metaldogs.validation_unavailable` and `retryable: true`. A logged-in cart is refused the same way.
- **Safe delivery:** The step exists only when the plugin is enabled. It does nothing to a cart whose lines are other loaded products.
- **Manual verification:** Not recorded. SSR confirm exists upstream (PR-1598). Guest checkout with Stripe test mode is still a maintainer checklist ([`runbooks/checkout-manual-verification.md`](runbooks/checkout-manual-verification.md)). E3 is not an end-to-end Stripe proof until that checklist is filled in.
- **Known limits:** A cart line does not extend a design's lifetime, so a design can expire between add and pay (retention is O2). Reorder of an `ordered` design through the add-to-cart route stays `409` `invalid_transition`; re-order is a clone, then a new approval (E4a, [CR-32](cr-rounds/CR-32-e4a-order-design-snapshot.md)). A race between this step and order creation is the E4a snapshot plus reconciliation. E4b binds that source when the flag is on ([CR-34](cr-rounds/CR-34-e4b-order-source.md)). The flag still defaults off. Merging a guest cart copies `metaldogs.design_id` without hooks; this step is the check.
- **Docs:** [`architecture/api.md`](architecture/api.md); [`architecture/flows/design-to-order.md`](architecture/flows/design-to-order.md); [CR-30](cr-rounds/CR-30-e3-checkout-validation.md).

#### E4a · Order design snapshot (plugin) — size M — **DONE** (CR-32, 2026-11-23)

- **Goal:** After an order id is known, write one immutable `OrderDesignSnapshot` per custom-tee line, move the design `approved → ordered`, and keep snapshot artwork and production assets out of plugin deletion. The line key is `(order_id, variant_id)`. Delivery is `order.created` → one `dispatch_snapshot_order` job → one `snapshot_order_design` job (UUID v5 of the order id) → idempotent insert. A periodic report finds design lines with no snapshot. The operator's `--fix` is the only enqueue from that report.
- **Status:** E4a code is in the tree. `plugins.metaldogs.order_snapshot.enabled` defaults to false (`configs/config.example.product.yaml`). While it is false the handler and the `reconcile_snapshots` cron are not registered, and `metaldogs:snapshots reconcile --fix` is refused. E4a bound no adapter. E4b ([CR-34](cr-rounds/CR-34-e4b-order-source.md)) binds `hostorders` when the flag is on. With the flag off, `metaldogs:snapshots reconcile` (with or without `--order`) exits `order source is not bound` and prints nothing. If the flag is on and `Host.Orders()` is unbound, a root that asserts capabilities fails boot (`required capability "orders" not bound`) before that cron runs. A root that does not assert capabilities leaves the source nil, and the cron logs `metaldogs.reconcile_snapshots.failed`, not `metaldogs.reconcile_snapshots.gap`. An alert on the gap line is not configured. The report runs only when a source is bound. E4a tests use an in-memory fake. The real checkout path is E4b.
- **Scope:** Migration `015` `metaldogs_order_design_snapshots` (append-only; production columns once, from NULL). Plugin port `ports.OrderSource` (`Lines`, `ListCreatedSince`). Retention helper `AssetsReferencedBySnapshots` on every plugin deletion path. `FillSnapshotProduction` for a later `ready` version. Nothing under `internal/*`, `pkg/*`, or core `cmd/api/*`.
- **Tests:** Postgres seam runs `snapshot_order_design` for an order id with the fake source ([CR-32](cr-rounds/CR-32-e4a-order-design-snapshot.md)). With that fake source bound, `metaldogs:snapshots reconcile` reports a seeded line with no snapshot and `--fix` enqueues one job. The cron logs `metaldogs.reconcile_snapshots.gap` and, when the flag is on and the source is bound, fills production columns once. Without a bound source the command prints nothing.
- **Safe delivery:** Flag off. Rollback is the flag, or leave it off. Migration `015` stays.
- **Known limits:** `Host.Orders()` on this pin has `Lines`, `LinesForOrders`, and `ListCreatedSince` (PR-1600). E4b calls them when the flag is on ([CR-34](cr-rounds/CR-34-e4b-order-source.md)). The flag still defaults off. `order.created` is published after the cart→order extension snapshot (PR-1601). The payload still has no extension values. A snapshot error still publishes, so a handler can run before every line is copied. `OrderSource.Lines` does not tell a missing order from an order with no design lines; both end the job `done`. The sweep looks back 30 days (`ReconcileLookback`); older orders need `--order`. With `production_spec` set, `prepare_production_artwork` calls `FillSnapshotProduction` when it sets `production_status=ready` (G5a, [CR-36](cr-rounds/CR-36-g5a-production-artwork.md)); a fill error is logged and does not fail the job. Without that section the job still ends `pending_spec` and fills nothing. Deletion functions are not scheduled (O2). After-`shipped` retention is O2. Add-to-cart of an `ordered` design stays `409`; re-order is a clone. E6a is [CR-37](cr-rounds/CR-37-e6a-order-thumbnail.md). E6b and track P are out of this slice. E5 is [CR-35](cr-rounds/CR-35-e5-artwork-access.md).
- **Docs:** [ADR-0005](adr/0005-immutable-order-design-snapshot.md) decision 4; [`architecture/flows/checkout-snapshot-and-fulfillment.md`](architecture/flows/checkout-snapshot-and-fulfillment.md); [`architecture/domain-model.md`](architecture/domain-model.md); [`architecture/flows/design-to-order.md`](architecture/flows/design-to-order.md); runbooks [`order-without-design-snapshot.md`](runbooks/order-without-design-snapshot.md) (last exercised: never) and [`asset-retention-and-deletion.md`](runbooks/asset-retention-and-deletion.md); [CR-32](cr-rounds/CR-32-e4a-order-design-snapshot.md).

#### E4b · Order source adapter — size S — **DONE** (CR-34, 2026-11-23)

- **Goal:** Bind `ports.OrderSource` to `Host.Orders()` (`adapters/hostorders`). Give `order.created` a payload-derived dispatcher job id. Page the sweep with the SDK keyset. Prove one paid custom-tee checkout writes its snapshot.
- **Status:** Code is in the tree and dark. `plugins.metaldogs.order_snapshot.enabled` defaults to false. While it is false, snapshot jobs and `reconcile_snapshots` are not registered and no source is bound. When it is true, `Init` calls `Require(CapOrders)` and sets `hostorders.FromHost`. A root that asserts capabilities fails boot if that port is unbound (`required capability "orders" not bound`). A root that does not assert capabilities leaves the source nil; the jobs fail closed (`order source is not bound`). Turn the flag on when M3 starts.
- **Pin:** `e062d4d3` ([CR-33](cr-rounds/CR-33-upg11-pin-e062d4d3.md)).
  1. `pluginsdk.OrderPort` has `Lines`, `LinesForOrders` (extension values; line key `(order_id, variant_id)`), and `ListCreatedSince` (limit 1..100). Core migration `112_orders_created_at_id_asc_index.sql`.
  2. `finishCreatedOrder` snapshots cart→order extensions, then publishes `order.created`. A snapshot error still publishes, then returns the error. `Workflow.Execute` retries `create_order` once when `created_order_id` is set and `order_created_published` is not, then compensates with `order.failed`. The payload has no line extensions. Delivery is at-least-once. `dispatch_snapshot_order` calls `pluginsdk.WithEventJobID` (PR-1602): UUID v5 of the dispatcher job type and the order id, different from the snapshot job id. A blank id fails enqueue in `NewSyncJobEnvelopeWithID` (`job id requires a non-empty UUID`).
- **Tests:** `TestCheckout_OrderSnapshot` calls `POST /api/v1/checkout` on isolated Postgres, then runs the queued dispatcher and snapshot handlers (`RegisterSyncJobHandlers`). Flag off enqueues nothing. A custom tee writes one snapshot with the copied fields and sets the design `ordered`. The same design in two sizes writes two snapshots. A second `order.created` keeps one dispatcher job and one snapshot. Another product writes no snapshot. [CR-34](cr-rounds/CR-34-e4b-order-source.md).
- **Safe delivery:** Flag off. Rollback is the flag. Nothing under `internal/*`, `pkg/*`, or core `cmd/api/*`.
- **Known limits:** A missing order and an order whose lines have no design id both yield no lines; the job ends `done`. A non-string `metaldogs.design_id` fails the read. Sweep lookback is 30 days. `prepare_production_artwork` fills production columns when the version becomes `ready` and a spec is configured (G5a, [CR-36](cr-rounds/CR-36-g5a-production-artwork.md)); without the spec it does not. E6a is [CR-37](cr-rounds/CR-37-e6a-order-thumbnail.md). E6b and track P are out of this slice. E5 is [CR-35](cr-rounds/CR-35-e5-artwork-access.md).
- **Docs:** [ADR-0005](adr/0005-immutable-order-design-snapshot.md); [`architecture/flows/checkout-snapshot-and-fulfillment.md`](architecture/flows/checkout-snapshot-and-fulfillment.md); [`runbooks/order-without-design-snapshot.md`](runbooks/order-without-design-snapshot.md); [CR-34](cr-rounds/CR-34-e4b-order-source.md).

#### E5 · Admin snapshot and artwork access — size S — **DONE** (CR-35, 2026-11-23)

- **Goal:** Permission `metaldogs.snapshots.read`; admin route and CLI `metaldogs:order-artwork <order_id>` yielding signed URLs to production and approved artwork plus snapshot metadata; one audit row per issued URL.
- **Status:** Code is in the tree and dark. `plugins.metaldogs.order_snapshot.enabled` still defaults to false. While it is false the route, the permission, and the CLI command are not registered. When it is true, `Init` registers `metaldogs.snapshots.read` for role `admin` only, `GET /api/v1/admin/orders/{order_id}/artwork`, and `metaldogs:order-artwork`. Both call `OrderArtworkAccess`. TTL is 300s. `production` is null when the snapshot has no production asset. Unknown order is not found; an order with no snapshot lines is an empty `lines` array. A failed audit write returns no URL. The log table is `metaldogs_artwork_access_log` (migration `016`): no URL and no storage key. CLI actor is `cli` and skips the permission check. HTTP actor is the admin user id (`pluginsdk.CustomerID`). Turn the flag on when M3 starts.
- **Tests:** `TestOrderArtworkAdminRoute` on isolated Postgres through `RequirePermission`: `401`, `403`, `200` with metadata and both URLs, `Fetch` works before expiry and fails after `FakeClock` advances 300s + 1s, body has no storage key, one audit row per URL, `production: null`, unknown order `404`, empty lines `200`, audit failure `503` with no URL. `TestOrderArtworkAdmin_RegisteredOnlyWhenFlagOn`. `TestOrderArtworkCLI` is the same service with actor `cli`; flag off refuses. [CR-35](cr-rounds/CR-35-e5-artwork-access.md).
- **Safe delivery:** Flag off. Rollback is the flag. Migration `016` stays. Nothing under `internal/*`, `pkg/*`, or core `cmd/api/*`.
- **Known limits:** No admin theme page. The public thumbnail link is E6a ([CR-37](cr-rounds/CR-37-e6a-order-thumbnail.md)). Showing it in email and order pages is E6b. Listing orders and recording a POD id are P1. Without `production_spec`, G5a does not fill production columns, so `production` stays null. With a spec, the prepare job fills them when the version is `ready` ([CR-36](cr-rounds/CR-36-g5a-production-artwork.md)). Plugins have no audit port; the row is the plugin table (already on the Shopanda roadmap; not re-opened here).
- **Docs:** [ADR-0004](adr/0004-private-object-storage-signed-urls.md); [`architecture/api.md`](architecture/api.md); [`runbooks/manual-pod-fulfillment.md`](runbooks/manual-pod-fulfillment.md); [CR-35](cr-rounds/CR-35-e5-artwork-access.md).

#### E6a · Order thumbnail link — size S — **DONE** (CR-37, 2026-11-24)

- **Goal:** When a snapshot is written, keep the approved mockup and a small PNG made from it. Serve that PNG at a stable public URL for one order line. The URL does not expire and does not reveal a storage path. `(*Plugin).OrderThumbnailURL` is the only function that builds it. The confirmation email and the order pages receive that URL through `order.line.display` (E6b, [CR-42](cr-rounds/CR-42-e6b-order-thumbnail-display.md)).
- **Status:** Code is in the tree and dark. `plugins.metaldogs.order_snapshot.enabled` still defaults to false. While it is false the thumbnail route is not registered and `OrderThumbnailURL` returns empty. When the flag is true and `plugins.metaldogs.thumbnail_signing_key` is absent, the same: no route, empty link, no boot error. A key shorter than 32 characters fails plugin Init. The key is not included in that error. Migration `018` adds nullable `mockup_asset_id` and `thumbnail_asset_id` (both set or both null; insert-only). The snapshot job looks up the mockup of the generation job that stored the approved artwork, then the design's latest mockup with the same artwork checksum. It stores a PNG whose longest edge is at most 320 px (no metadata) as asset type `thumbnail` with a null `owner_ref`. The asset id is a UUID v5 of the order id and variant id. No mockup, a read/encode/store failure, or a thumbnail dropped at commit: the snapshot is still written with both columns null and logs `metaldogs.snapshot_order_design.thumbnail` with order id and variant id only. The object from that attempt is deleted unless a live asset row still has that storage key. A rolled-back commit deletes the same way. `GET /api/customizer/order-thumbnails/{token}` logs `metaldogs.order_thumbnail` on a snapshot, asset, or object read error (`order_id`, `variant_id`, `cause` only). `GET /api/customizer/order-thumbnails/{token}` is public and registered without `NoCache`. `200` sets `Cache-Control: private, max-age=86400`. `404` sets `Cache-Control: no-store`. Bad token, unknown snapshot, no thumbnail, or a missing object is `404` `{"error":"not_found"}`. `OrderThumbnailURL` returns `<public_base_url>/api/customizer/order-thumbnails/<token>` when the line has a thumbnail. `plugins.metaldogs.public_base_url` is required for that string; the plugin cannot read `server.public_base_url`. Turn the flag on when M3 starts. Set the key and the base URL in the same change.
- **Tests:** `TestSnapshotOrder_Thumbnail` on isolated Postgres: mockup sets both columns, longest edge ≤ 320, no metadata; no mockup or a failed encode/store still writes the snapshot with null columns; a rerun keeps one thumbnail object; two sizes of one design get distinct thumbnail ids; an existing thumbnail id still commits the snapshot with null columns and the thumbnail warning; that object is deleted when no live row has its key, and kept when one does; a rolled-back commit deletes the thumbnail objects. `TestOrderThumbnailBytes_FaultsStayOutOfTheMiss`. `TestRetention_MockupAndThumbnailSurviveEachPath`. `TestOrderThumbnailHTTP`: the URL from `OrderThumbnailURL` returns the bytes and the four headers, and the storage key is absent from headers, body, and log; changed order id, changed variant id, random, and truncated tokens, a line with no thumbnail, and a missing object share one `404` body and `Cache-Control: no-store`; the missing object logs `metaldogs.order_thumbnail` with order id, variant id, and cause `object`. `TestOrderThumbnail_NotRegisteredWithoutFlagOrKey`. `TestOrderThumbnail_ShortKeyIsSettingsError`. [CR-37](cr-rounds/CR-37-e6a-order-thumbnail.md).
- **Safe delivery:** Flag off. Absent key leaves the route off even when the flag is on. Rollback is the flag, or remove the key. Migration `018` stays. Nothing under `internal/*`, `pkg/*`, or core `cmd/api/*`. No email or page template calls the link.
- **Known limits:** The confirmation surfaces call `OrderThumbnailURL` from `order.line.display` (E6b, [CR-42](cr-rounds/CR-42-e6b-order-thumbnail-display.md)). Confirmation email lines and those order pages include `VariantID`, `SKU`, and public `order_item` extensions (PR-1603, [CR-38](cr-rounds/CR-38-upg12-pin-084d1206.md)). The upstream filter is visibility-only. `metaldogs.design_id` is private, so the copy stays on the order line and the email and both pages omit it ([CR-40](cr-rounds/CR-40-did1-hide-design-id.md)). Hook `order.line.display` and `Kind=image` exist (PR-1605, [CR-39](cr-rounds/CR-39-upg13-pin-7ab17606.md)). The payload includes `language` (`OrderLineDisplayLanguage()`): request language on storefront pages, `orders.language` on the confirmation email, store language when that column is null (PR-1607, [CR-41](cr-rounds/CR-41-upg14-pin-98d67491.md)). Metal Dogs registers that hook when the snapshot flag, the signing key, and an https `public_base_url` are set ([CR-42](cr-rounds/CR-42-e6b-order-thumbnail-display.md)). A snapshot written before the mockup existed stays without a thumbnail; nothing backfills it. The token does not expire and cannot be revoked. `public_base_url` empty with a thumbnail present returns an error from `OrderThumbnailURL` rather than an empty string.
- **Docs:** [ADR-0004](adr/0004-private-object-storage-signed-urls.md); [`architecture/api.md`](architecture/api.md); [`architecture/flows/checkout-snapshot-and-fulfillment.md`](architecture/flows/checkout-snapshot-and-fulfillment.md); [`architecture/domain-model.md`](architecture/domain-model.md); [`runbooks/asset-retention-and-deletion.md`](runbooks/asset-retention-and-deletion.md); `configs/config.example.product.yaml`; [CR-37](cr-rounds/CR-37-e6a-order-thumbnail.md).

#### E6b · Confirmation display — size S — **DONE** (CR-42, 2026-11-25)

- **Goal:** Order confirmation email and order pages show the thumbnail for each custom line by calling `OrderThumbnailURL`. The rendered mail contains no storage key.
- **Status:** The plugin registers `order.line.display` only when it is enabled, `plugins.metaldogs.order_snapshot.enabled` is true, `thumbnail_signing_key` is set, and `public_base_url` is https. The handler appends one image field, code `metaldogs.thumbnail`, whose value is `OrderThumbnailURL`. Label and alt come from one table: en, pl, de, fr, es. The language is the BCP 47 primary subtag (`pl-PL` is pl). An unknown or empty language is en. No snapshot, a snapshot without a thumbnail, or a lookup error skips the field and logs the order id and variant id only. The handler returns nil. When the flag, the key, and a base URL are set but the base is not https, Init logs `metaldogs.order_line_display.public_base_url` once and does not register the hook. The thumbnail route still follows E6a. Shopanda renders `Kind=image` on the confirmation email and on both order pages. This slice does not edit those templates. The flag still defaults to false. DID1 is not this slice.
- **Tests:** `TestOrderLineDisplay_HookOnPostgres` on isolated Postgres invokes the registered hook through the hook registry. A line with a thumbnail gets the image field, and `GET` on that URL returns the image from the E6a handler. Labels cover en, pl, de, fr, es, `pl-PL`, an unknown tag, and an empty language. A missing snapshot, a snapshot without a thumbnail, and another variant with no snapshot add no field. A closed database skips, logs, and does not fail the hook. `TestOrderLineDisplay_NotRegisteredWhileDark`. `TestOrderLineDisplay_HTTPBaseWarnsAndSkipsRegistration`. The account order page is not rendered from this package: storefront fixture helpers are unexported, and this slice does not edit `internal/*`. Upstream `TestStorefrontHandler_AccountOrderDetail_OrderLineDisplayImage` already renders `<img>` for `Kind=image`. [CR-42](cr-rounds/CR-42-e6b-order-thumbnail-display.md).
- **Safe delivery:** Flag off, missing key, or a non-https base: the hook is not registered. Rollback is the flag, the key, or the base URL. No migration. Nothing under `internal/*`, `pkg/*`, or core `cmd/api/*`. No template edits.
- **Known limits:** The platform drops an image URL whose host is not public, so `localhost` does not show the picture. The hook also requires https, so a local http origin never registers. A missing snapshot when the confirmation email is rendered leaves that email without the picture; the message is not rewritten later. A snapshot written before a mockup existed stays without a thumbnail. The lookup does not require the order to be paid. `metaldogs.design_id` stays private ([CR-40](cr-rounds/CR-40-did1-hide-design-id.md)). Other plugin copy is proposed track I.
- **Docs:** [ADR-0004](adr/0004-private-object-storage-signed-urls.md); [`architecture/api.md`](architecture/api.md); [`architecture/flows/checkout-snapshot-and-fulfillment.md`](architecture/flows/checkout-snapshot-and-fulfillment.md); `plugins/metaldogs/README.md`; `configs/config.example.product.yaml`; [`runbooks/local-development.md`](runbooks/local-development.md); [`runbooks/order-without-design-snapshot.md`](runbooks/order-without-design-snapshot.md); [CR-42](cr-rounds/CR-42-e6b-order-thumbnail-display.md).

#### E7 · Tee colour variants — size S — **DONE** ([CR-54](cr-rounds/CR-54-e7-tee-colour-variants.md), 2026-12-30)

- **Goal:** The tee product gets a second variant attribute, tee colour (`black`, `white`), so colour × size ([ADR-0010](adr/0010-tee-colour-pairs-and-design-texts.md)). The E1 seed's black-only size variants are replaced; the product is still `draft` with stock 0, so nothing live changes. The SKU scheme is decided here. Add-to-cart accepts only a variant whose tee colour matches the design's `tee_colour`. `cart.validate` and the E3 checkout step block a mismatch with `metaldogs.design_mismatch`. Until E7, C8 hides the white tee (`white_tee_enabled` off) and refuses every white-tee design that way (all variants are black); E7 replaces that blanket refusal with the colour match ([CR-48](cr-rounds/CR-48-c8-colour-pair-bottom-title.md)).
- **Depends on:** E1, E2, C8.
- **Tests:** Seed idempotent with ten variants. Add-to-cart with the other colour is `409` `design_mismatch` (the code C8 already returns for a white tee). A mismatched line in the cart blocks `cart.validate` and checkout.
- **Safe delivery:** Draft product; plugin flag.
- **Docs:** [ADR-0009](adr/0009-pod-provider-and-catalog-modelling.md) catalog note; `plugins/metaldogs/README.md` catalog section; [ADR-0010](adr/0010-tee-colour-pairs-and-design-texts.md).
- **As shipped:** ten variants `MDOGS-TEE-<BLK|WHT>-<size>` with attributes `size` and `tee_colour`, still draft with stock 0. The catalog port returns no variant attributes, so the plugin reads the colour from the SKU; the seed refuses a SKU outside that scheme, and a line on a SKU with no colour is refused. The E1 size-only SKUs stay in seeded databases and are refused ("variant has no tee colour"); Shopanda cannot archive or delete one variant, so the README gives the one SQL delete to run before launch. The SKU is the only colour source: S5 filters sizes with the same rule. `white_tee_enabled` stays as the page switch for the white tee; the cart no longer reads it.

### Track I — Plugin copy (proposed)

Not on the milestone graph. Not part of M3 or M4. E6b does not cover this track.

#### I1 · Remaining plugin copy — size S — proposed

- **Goal:** Localize customizer UI strings and API error messages. E6b localizes only the order-line thumbnail label and alt.
- **Status:** Not scheduled.

### Track P — Fulfillment / POD

#### P0 · POD selection, file specification, physical sample — size M (external, paid sample)

- **Goal:** Choose provider; record print technology, file format, DPI, dimensions per size, transparency, colour profile, for both pairs (white ink on a black tee usually needs an underbase; record the price of each pair), API capabilities (order creation, status webhooks, cancellation window), data-processing terms; order a physical sample from a G1 artwork.
- **Status:** in progress: [production-spec.md](architecture/production-spec.md) ([CR-43](cr-rounds/CR-43-p0a-production-spec.md)), sample not ordered
- **Docs:** ADR-0009 → Accepted (provider); spec stored in `architecture/production-spec.md`.
- **Safe delivery:** No code.

#### P1 · Manual fulfillment — size S

- **Goal:** Operator can fulfil an order by hand: list paid orders with snapshots lacking fulfilment, download production artwork (E5), record external POD order id and status manually (CLI or admin form).
- **Tests:** Feature: status transitions `pending → submitted_manually → shipped`; idempotent record.
- **Docs:** runbook `manual-pod-fulfillment.md`.

#### P2 · Automated submission — size L

- **Goal:** `FulfillmentProvider` port + adapter; job `integration.sync.metaldogs.submit_fulfillment` after payment confirmed and production artwork ready; idempotent on `(order_id, variant_id)`; configurable manual-approval gate (default on) before submission.
- **Tests:** Contract tests with sanitized fixtures; feature: paid order → job → `submitted` with external id; provider 5xx → retry; 4xx validation → `submission_failed` terminal with reason.
- **Safe delivery:** Flag off; gate on when flag first enabled.
- **Docs:** runbook `pod-submission-failed.md`.

#### P3 · Status sync — size M

- **Goal:** Webhook endpoint (signature-verified) and/or polling job maps provider statuses to `in_production → shipped (tracking)`; updates Shopanda shipment/fulfilment state through its application API; customer notification via Shopanda mailer.
- **Tests:** Feature: replayed webhook is idempotent; invalid signature rejected; out-of-order status ignored.

#### P4 · Failure and cancellation handling — size S

- **Goal:** Cancellation within provider window from Shopanda order cancellation; re-submission after artwork fix; reconciliation sweep for stale `submitted`.
- **Tests:** Feature per path.

### Track O — Trust, privacy, cost, ops

#### O1 · Consent and privacy copy — size S

- **Goal:** Before upload, the customer is informed that the photo is processed by an external AI provider and how long it is kept; privacy page updated; copy reviewed against ADR-0008 provider terms.
- **Tests:** E2E asserts the notice precedes the file input and is not dismissible by default.
- **Safe delivery:** Content only.

#### O2 · Retention and deletion — size M

- **Goal:** Scheduler job enforces policy: unattached uploads (hours), source photos of unordered designs (days), unordered designs (days), ordered artwork (kept until fulfilled + N days, then source deleted, approved/production artwork retained per legal/warranty policy); GDPR delete request hook removes customer-linked assets; every deletion logged (ids only).
- **Entry:** The only retention deletion paths are `postgres.CleanupDueAssets`, `postgres.CleanupUnattachedUploads`, and `postgres.ExpireDesigns` (E4a, [CR-32](cr-rounds/CR-32-e4a-order-design-snapshot.md)). O2 schedules those three and applies policy, including after `shipped`, by calling them. It does not add its own `UPDATE` of `deleted_at` on the same rows. The GDPR hook in the goal is separate from that sweep.
- **Tests:** Unit: policy decision table; feature: sweep deletes exactly the expected rows/objects; ordered designs never swept.
- **Safe delivery:** Dry-run mode first (logs what would be deleted), then enable.
- **Docs:** runbook `asset-retention-and-deletion.md`; policy table in `architecture/domain-model.md`.

#### O3 · Cost tracking and caps — size S

- **Goal:** Per-job cost recorded (provider-reported or configured estimate); daily/monthly cap in config; when reached, generation returns `temporarily_unavailable` and alerts fire; dashboard of attempts, success rate, cost per accepted artwork.
- **Tests:** Unit: cap evaluation at boundaries; feature: cap reached → no job created.
- **Docs:** runbook `ai-provider-outage-and-cost-cap.md`.

#### O4 · Rate limiting and abuse protection — size S

- **Goal:** Per-IP and per-design limits for uploads and generation; limits on repeated rejected custom bottom titles (C8 blocks listed words; O4 adds the rate limit and an operator review list); upload throttling; optional challenge on repeated failures; bot-friendly `429` with `Retry-After`.
- **Tests:** Feature tests with injected clock.
- **Before launch (hard gate, from S4 / CR-53):** approve must name the artwork the customer saw. The design answer carries the latest artwork's id, approve sends it back, and the server answers `409` on a mismatch. Today two tabs on one design can regenerate in one and approve the newer artwork in the other.
- **Before launch (hard gate, from S4 / CR-53):** check `customizer_image_hosts` against the store. The customizer health check signs a probe key and compares its host with the list; a mismatch is reported, not silent. Until that exists, run the page smoke once against an https S3 endpoint before turning `customizer_public` on.
- **Before launch (hard gate, from S2 / CR-50):** the default limiter is per IP and counts the customizer's own files (`/customize` is not under `/static/`, so `IsStaticAssetRequest` does not skip them): one page load is about 12 requests against the local burst of 20 (about 22 since S5: the size list and the cart round trip; the product config example gives the page's module files their own bucket as a stopgap, CR-55). Mobile carriers put many phones behind one address (CGNAT). Exempt the customizer's static files and set limits for upload and design creation that a shared address survives, then check them with a phone on mobile data.

#### O5 · Monitoring and game day — size M

- **Goal:** Alerts: queue depth, job failure rate, provider latency, storage errors, snapshot reconciliation gaps, POD submission failures; run a game day executing every runbook against a staging environment; fix gaps.
- **Docs:** Every runbook gets "last exercised" date.

#### O6 · Backup and restore — size S

- **Goal:** PostgreSQL and object storage backup schedule; restore rehearsal proves an ordered design's production artwork and snapshot survive.
- **Docs:** runbook `backup-and-restore.md`.

### Track X — Expansion (after M4)

- **X1 · Template authoring at scale** — bulk import/validation CLI, preview rendering with the fake provider, publish/retire workflow, version migration for in-flight designs (pinned versions mean no migration is needed; document the policy). Target 100+ templates with no per-template code.
- **X2 · Hoodies** — second product with its own mockup and print area; template output configuration per product; POD spec per product. Any new `cart.validate` check must also be made in add-to-cart (`Place`) before the add: a check that blocks only in the hook reaches the shopper as `503` with "try again" (CR-55), because the SDK cannot yet recognise the cart's blocked-validation error.
- **X3 · Etsy channel** — decide between manual order transfer and pipeline reuse (project question 9); ADR.
- **X4 · Customer accounts and design history** — only if conversion data shows need.
- **X5 · SSE for job status** — only if polling cost or UX measurably justifies it.

### Track D — Documentation cadence

Executed at the close of **every** CR round, as a checklist in [`cr-rounds/README.md`](cr-rounds/README.md):

1. Update `ROADMAP.md`: mark slices closed, adjust dependencies, record new verify-results.
2. Update architecture diagrams touched by the round (context/container/module, ER, state machines, swimlanes).
3. Write or supersede ADRs for decisions taken in the round.
4. Add or update runbooks for new async boundaries, external dependencies, or failure modes introduced.
5. Update READMEs (`docs/README.md`, `storefront/README.md`, plugin README, `AGENTS.md` commands).
6. Record the round in `cr-rounds/CR-NN-*.md` with the slices included, test evidence, and rollout/rollback notes.

---

## 7. Test strategy per layer

| Level | What | Rules |
| --- | --- | --- |
| Domain unit | `Design`, `GenerationJob`, `DesignVersion`, `OrderDesignSnapshot`, value objects (`DogName`, `TemplateVersion`, `Checksum`, `PrintArea`), policies (retry, retention, attempt limits, cost cap) | No I/O, injected clock/IDs, table-driven, invalid transitions and duplicate commands covered |
| Application unit | Use-case orchestration with in-memory ports | Idempotency, transaction boundaries, event/job emission |
| Feature | HTTP handlers and worker handlers against real PostgreSQL and the local storage adapter | Validation, authorization (token/permission), persistence, response DTO contract, job creation, duplicate delivery |
| Contract | Shopanda extension points used (cart hook, checkout step, extension field, events), AI provider adapter, POD adapter | Sanitized fixtures recorded from documented behaviour; break loudly on upstream contract drift |
| Storefront unit | Pure JS modules (state, polling, validation mirror, API client) | No DOM required; timers injected |
| E2E | Full flow with fake provider on a test database | Happy path, failure path, resume, approve, add to cart, checkout |
| Smoke (opt-in) | Real AI provider, real POD sandbox, real S3 | Never in default CI; env-gated; costs recorded |
| Regression | Every bug fix | Test fails before the fix |

Frontend test tooling (S1, [CR-46](cr-rounds/CR-46-s1-shell-gallery.md)): Node's built-in test runner, no npm, run by `go test ./storefront/`; documented in `storefront/README.md`. Page smoke E2E (S2, [CR-50](cr-rounds/CR-50-s2-design-form.md)): `storefront/e2e/smoke.mjs`, headless Chrome over the DevTools protocol with Node's built-in `WebSocket`; opt-in, against a running `./app dev`.

---

## 8. Risks and how slices contain them

| Risk | Containment |
| --- | --- |
| Provider cannot render names reliably | G1 exit gate before any customer-facing work; G3 OCR warning; ADR-0008 may mandate a separate text layer for some templates |
| Shopanda upstream changes break extension points | F0 pins a tag; contract tests on extension points; `shopanda-upgrade.md` runbook; upgrades are their own slice |
| Verify-items in §1 turn out false | Fallbacks listed per item; decided in F1 before C-track starts |
| Cost blow-up from retries or abuse | C4 per-design mutex and bounded retries; C7 attempt limits; O3 caps; O4 rate limits |
| Private photos leaked via URLs or logs | F4 private bucket; short-TTL signed URLs; logging rules in `AGENTS.md`; O2 retention |
| Order references artwork that later changes | C6 frozen `DesignVersion` with checksum; E4a snapshot plus E4b `Host.Orders()` when `plugins.metaldogs.order_snapshot.enabled` is true ([CR-34](cr-rounds/CR-34-e4b-order-source.md)); the flag defaults off; retention helper keeps assets a snapshot names |
| Print quality differs from preview | P0 physical sample before M3; G5 validates against the spec; explicit preview vs production wording in S4 |
| Mobile camera capture inconsistent | S2 always offers gallery; S6 device matrix |
| Recolouring one image for the other tee colour inverts the shading | [ADR-0010](adr/0010-tee-colour-pairs-and-design-texts.md): generate per ink, never recolour; G1 evaluates both inks; G6 `ink_mismatch` |
| A customer's own bottom title is offensive and gets printed | C8 charset, length, and blocked words on the server; O4 limits and review |
