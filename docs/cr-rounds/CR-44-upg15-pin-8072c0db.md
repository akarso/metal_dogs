# CR-44: Shopanda pin `8072c0db` (UPG15)

- Opened: 2026-12-21
- Pin: `8072c0db…` (shopanda#1022, `promote/2026-12-21`)
- Previous published pin: `98d67491…` (shopanda#670, PR-1607)
- `upstream/main` tip at fetch: `8072c0db` (this pin).
- `upstream/dev` tip at fetch: `8efcaaf7` (shopanda#1021). It differs from this pin only in `docs/phase-*` and one admin menu fix (`internal/interfaces/http/admin/menu_admin.go`). No commit on `dev` is missing from `main`.

Merge-base of this branch and the previous pin is `98d67491`.

## Ticket 00 — pin `8072c0db`

- Date: 2026-12-21

### Where the pin sits

`8072c0db` is the tip of `upstream/main`. The range `98d67491..8072c0db` is 20 merges onto `main` (shopanda#672 through #1022, mostly `promote/*`). About 2,000 files change upstream. Core migrations `114_create_vouchers.sql` to `165_add_product_attribute_group.sql` are new (52 files). Product migrations stay `plugins/metaldogs/migrations/001`–`018` (`plugin:metaldogs:<basename>`).

### Docs link guard

`PREVIOUS_PIN_FULL_SHA` in `.github/scripts/check-product-docs-links.sh` is the previous published pin on `origin/main` (`98d67491…`).

### Conflict resolution

| File | Kept |
| --- | --- |
| guides COMPLIANCE_EU, DEPLOYMENT, DEVELOPER, EXTENSION_POINTS, HEADLESS, INTEGRATOR_PLATFORM, MERCHANT, PLUGIN_COMPOSITION, THEME_SLOTS | Deleted (modify/delete). Stub `docs/guides/README.md` stays |
| diagrams c4-code, c4-component | Deleted (modify/delete). Stub `docs/diagrams/README.md` stays |
| guides LANGUAGE_PACKS | Deleted (new upstream guide; guides are not vendored) |

No conflict under `internal/`, `pkg/`, `cmd/api`, `migrations/`, `themes/`, or `templates/`. Those paths match the pin except the product files `cmd/api/register_products.go` and `cmd/api/register_plugins_metaldogs_test.go`.

`AGENTS.md`, `README.md`, `PLUGINS.md`, `RUNBOOK.md`, and `docs/README.md` keep the Metal Dogs text. Build and test commands did not change.

`.env.example`, `configs/config.example.yaml`, `scripts/ci/unit.sh`, `scripts/ci/integration.sh`, and their seed copies take upstream. Product lines stay in the companion files. Nothing was copied into those companions. No new deviation row.

`.gitignore` matches the pin outside the marker section.

### Allowlist after this bump

Same sixteen paths as [CR-33](CR-33-upg11-pin-e062d4d3.md). No path was added.

### Upstream changes on seams Metal Dogs uses

- **Checkout steps (PR-1913).** Core order is now `validate_cart`, `recalculate_pricing`, `check_payment_method`, `quote_shipping`, `reserve_inventory`, `create_order`, `select_shipping`, `initiate_payment`. `create_order` fails with `shipping not quoted` when `quote_shipping` has not run. The E3 step `metaldogs_design_sale` stays at `before:reserve_inventory`, so it still runs before the order exists. A plugin step at `before:quote_shipping` is remapped to `before:check_payment_method`. Metal Dogs does not use that anchor.
- **`order.created` (create_order).** `finishCreatedOrder` now links reservations to the order and runs the cart→order extension snapshot, then publishes `order.created`. A failure in either still publishes, then returns the error. The E4a/E4b contract is unchanged.
- **`DiscardEmptyGuestCart` (PR-1953).** A cart named by the request's own cart cookie is kept. Add-to-cart (`cart_place.go`) passes the `EnsureStorefrontCart` id as before. A failed first add no longer deletes a shopper's existing empty cart.
- **Catalog seed (PR-1954).** Stock import and catalog seed subtract held units. `metaldogs:catalog-seed` sets stock 0, so nothing changes.
- **Confirmation surfaces.** `order_confirmed.html`, `checkout_confirm.html`, and `account_order_detail.html` changed upstream and still render `ExtensionsList` rows with `Kind=image` as `<img>`. E6b needs no change.

New and unused by Metal Dogs: plugin shipping and payment methods with merchant settings (PR-2008), `CapPayments` with `Host.Payments()` `MarkPaid` / `MarkFailed` (PR-2009), promotion rules (PR-1981), line discounts (PR-1910), shipping weight (PR-1992), tax identifier types (PR-1201). ROADMAP §1 gets one row for the PR-2008/2009 seam as a P2/P3 candidate.

### Product test changes

The production plugin code compiled unchanged. Two root-package test files wire Shopanda internals directly and broke on new signatures:

| File | Change |
| --- | --- |
| `plugins/metaldogs/cart_harness_test.go` | `flatrate.NewProvider()` takes no amount; the 1500 PLN rate is the schema default, as upstream tests do. Shipping and payment `Register` take a `checkoutmethod.Schema`. `checkout.NewService` takes the cart repo twice (status writer). The harness adds `check_payment_method` and `quote_shipping` before `reserve_inventory` |
| `plugins/metaldogs/owner_token_auth_test.go` | `nopCustomers` matches the new `CustomerRepository`: `Update` replaced by `UpdateProfile`, plus `SetPendingEmailNonce`, `ConfirmEmailChange`, `MarkEmailVerified` |

Before the harness change, `TestCheckout_DesignSale` and `TestCheckout_OrderSnapshot` returned `500` (`create_order: shipping not quoted`).

## Ticket 01 — `unit.sh` green

- Date: 2026-12-21

`scripts/ci/unit.sh` already failed on `origin/main` before this merge, for two reasons unrelated to the pin:

- gofmt: `plugins/metaldogs/domain/template.go`, `domain/template_test.go`, and `generation/openai/smoke_test.go`. Whitespace and build-tag lines only.
- `go vet` `copylocks`: `errAssetRepo` in `application/design_test.go` embedded `designAssetRepo` (holds a `sync.Mutex`) by value. It now embeds a pointer. The map was already shared, so test behaviour is the same.

## Verification results

| Item | Result |
| --- | --- |
| `go build -o app ./cmd/api` | OK |
| `bash scripts/ci/unit.sh` | OK after ticket 01 (gofmt, `go vet`, unit tests, product-owned checks) |
| `go test ./plugins/ -run ImportBoundary -count=1` | OK |
| `SHOPANDA_TEST_DSN=… go test ./plugins/metaldogs/... ./cmd/api/ -count=1` | OK (local Postgres) |
| `bash .github/scripts/run-metaldogs-integration-tests.sh` | Exit 1: no failing test, but the script rejects two skips (`TestSmoke_OpenAI_Edits`, `TestOpenIsolatedWithCore_SkipsWithoutDSN`). Same result on `origin/main` before this merge |
| `bash .github/scripts/check-product-docs-links.sh` | Exit 0 |
| `bash .github/scripts/check-upstream-deviations.sh` | Exit 0 (16 listed paths) |
| `SHOPANDA_PLATFORM=1 bash scripts/ci/docs-policy.sh` | Exit 0 (`docs-policy OK`) |

Not done: staging deploy, `./app migrate` against a production-schema copy, Stripe test mode.

## Flags / migrations / rollback

No product flag or migration. Core migrations 114–165 run on the next `./app migrate`. Rollback is the previous image; core migrations are expand-only upstream.

## ROADMAP

§1 names this pin. The `order.created` row records the new checkout order. One new row for plugin shipping and payment methods. F0 "Current pin" no longer names `d9ccc21c`. No slice status changes.

## Follow-ups

- `run-metaldogs-integration-tests.sh` fails on two expected skips whenever a DSN is set. Pre-existing; separate fix.
