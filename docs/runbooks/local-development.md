# Runbook: local development environment

- **Introduced by slice:** `F0`, `F2`
- **Last exercised:** 2026-11-06 — `go build`, `ImportBoundary`, docs-policy + govuln baseline presence, `./app help` with the `.env` edits below; Metal Dogs DSN harness (`OpenIsolated` + `TestMetaStore_RoundTrip`) against compose Postgres on a published host port. Full `./app setup` / `./app dev` still need Postgres 17.
- **Severity when triggered:** low
- **Owner:** every developer

## Purpose

Bring up Shopanda with the (future) `metaldogs` plugin, PostgreSQL, local object storage, and the fake AI/POD providers; run the test suites.

## Prerequisites

- Go toolchain: **1.26.x** (matches root `go.mod`).
- PostgreSQL **17** (matches `docker-compose.yml` / CI image). Native Postgres is fine if you match that major.
- Object storage: local filesystem adapter by default; MinIO optional for S3 contract tests (`F4`).
- No AI or POD credentials are needed; providers default to `fake` once generation lands.

## Remotes and branches

```bash
git remote -v
# origin    → git@github.com:akarso/metal_dogs.git   (this product; push here)
# upstream  → https://github.com/akarso/shopanda.git (Shopanda; fetch upgrades only)
```

Metal Dogs is **main-only**. Do not create a Shopanda-style `dev` branch or run `scripts/promote-dev-to-main.sh` here (upstream tooling; unused).

Pin: [`docs/UPSTREAM_PIN.md`](../UPSTREAM_PIN.md).

## Bring-up (copy-paste)

```bash
cp .env.example .env

# JWT is always required (even when DEV_MODE is false).
# DEV_MODE=true is required for the example DB password + sslmode=disable.
# Generate a secret, then set both:
SECRET="$(openssl rand -hex 32)"
# Portable .env edits (GNU and BSD sed): rewrite via temp file, not `sed -i`.
set_env() { # set_env KEY VALUE
  local key="$1" val="$2" tmp
  tmp="$(mktemp)"
  if grep -q "^${key}=" .env; then
    awk -v k="${key}" -v v="${val}" 'BEGIN{FS=OFS="="} $1==k{$0=k"="v} {print}' .env >"${tmp}"
  else
    cat .env >"${tmp}"
    printf '%s=%s\n' "${key}" "${val}" >>"${tmp}"
  fi
  mv "${tmp}" .env
}
set_env SHOPANDA_AUTH_JWT_SECRET "${SECRET}"
set_env SHOPANDA_DEV_MODE true

# Postgres 17 (compose) — or point .env at a native instance
docker compose up -d postgres

go build -o app ./cmd/api
./app help                      # needs the .env edits above; DB optional
./app setup                     # migrate + seed (needs Postgres)
./app dev                       # HTTP + embedded worker + scheduler
```

Open the default Shopanda storefront on the configured HTTP port (see `.env.example`).

Enable the plugin (optional for local customizer work):

```bash
set_env SHOPANDA_PLUGINS_METALDOGS_ENABLED true
# or YAML: plugins.metaldogs.enabled: true
# SHOPANDA_PLUGINS_METALDOGS_ENABLED= (empty) disables the plugin even when that YAML is true.
# Leave the variable unset to keep the YAML value.
./app dev
# GET /api/customizer/enabled → 200 when enabled; 404 when disabled
# GET /api/customizer/health → coarse ok|degraded (F3; 503 when degraded; no depths)
# Customizer page (S1): set a preview token of at least 32 random characters, e.g.
#   set_env SHOPANDA_PLUGINS_METALDOGS_CUSTOMIZER_PREVIEW_TOKEN "$(openssl rand -hex 32)"
# then open http://localhost:<port>/customize?preview=<token> (sets the preview cookie and
# redirects to /customize). A bad token value keeps the page 404 and logs
# metaldogs.customizer_page.disabled; the rest of the plugin still runs.
# /customize without the token or cookie is 404 until customizer_public is true.
# Page smoke (S2, opt-in): with the page open as above, run
#   MD_E2E_BASE_URL=http://localhost:<port> MD_E2E_PREVIEW_TOKEN=<token> node storefront/e2e/smoke.mjs
# (headless Chrome; creates designs in that database; see storefront/README.md).
# The S5 cart step needs the storefront on (SHOPANDA_FRONTEND_ENABLED=true), the
# /customize/ rate_limit.per_route bucket from configs/config.example.product.yaml, and
# the tee on sale in this local database only (never on a shared one):
#   ./app metaldogs:catalog-seed -dir plugins/metaldogs/catalog
#   psql ... -c "UPDATE products SET status='active' WHERE slug='mdogs-tee';"
#   psql ... -c "UPDATE stock SET quantity=50 WHERE variant_id IN (SELECT v.id FROM variants v JOIN products p ON p.id=v.product_id WHERE p.slug='mdogs-tee');"
# GET /api/v1/admin/customizer/health → depths (jobs.read)
# F4 assets use platform media (local SignedURL or S3). Recommended local:
#   SHOPANDA_MEDIA_LOCAL_BASE_PATH=./var/media   # not under a static web root
#   Upstream .env.example says ./public/media. The product line is in
#   .env.example.product — copy it into .env. Nothing merges that file.
#   SHOPANDA_MEDIA_LOCAL_SIGN_SECRET="$(openssl rand -base64 32)"  # required outside DEV
# Never FileServer base_path / base_url — private/blobs keys live there too.
# First private Save may chmod the media root (and ancestors) to 0700.
# (not k8s probes — use /healthz and /readyz)
# G0/G1 offline eval (plugin enabled; without media = eval CLI only, no customizer HTTP):
#   ./app metaldogs:eval -template plugins/metaldogs/generation/eval/testdata/template.json \
#     -photos /path/to/photos -out /tmp/metaldogs-eval -provider fake
#   OpenAI spike: METALDOGS_OPENAI_API_KEY=sk-... -provider openai
#   (--out: no non-dot entries; outputs photo.ext.png + report.json)
```

For HA / multi-replica local media, follow Shopanda’s **Local signed URL rollout (HMAC v1)** section in [Shopanda DEPLOYMENT (upstream)](https://github.com/akarso/shopanda/blob/8072c0db6cf9ce78cf8977b3311dc608f355afeb/docs/guides/DEPLOYMENT.md): upgrade all `local-signed` handlers before mixed-fleet signers mint v1 tokens, or accept claim-then-403 grant burns until the fleet is uniform.

## White tee (G6 local checks)

`plugins.metaldogs.white_tee_enabled` (env `SHOPANDA_PLUGINS_METALDOGS_WHITE_TEE_ENABLED`, default off) offers the white tee so the black-ink artwork can be checked locally. It stays off in production until that artwork is approved for sale. It stops new white designs only: approve and the cart do not read it, so a white design made while it was on still sells on a white variant (E7). Turning it off again strands white drafts: generate refuses them as `invalid_tee_colour`/`disabled`, and they generate again only after a PATCH to `"tee_colour": "black"`. A white job queued before the switch still draws.

## Order thumbnail on the email and the order pages

`plugins.metaldogs.public_base_url` has to be https before Init registers `order.line.display` (E6b, [CR-42](../cr-rounds/CR-42-e6b-order-thumbnail-display.md)). `http://localhost` logs `metaldogs.order_line_display.public_base_url` once and leaves the hook unregistered. Even with https, the platform drops an image URL whose host is not public (`normalizeHTTPSImageURL` rejects `localhost`), so a local shop does not show the design picture on the confirmation email or the order pages. The thumbnail bytes route can still answer a direct `GET` when the snapshot flag and the signing key are set.

A line with no snapshot when the confirmation email is rendered has no picture in that email. `HandleOrderPaid` calls the hook once while building the message and then enqueues it (`internal/application/notification/service.go`); a later snapshot does not rewrite that message. The checkout confirmation page and the account order page call the hook when the page is rendered (`internal/interfaces/http/storefront/order_extensions.go`), so they can show the picture after a thumbnail exists. `TestOrderLineDisplay_HookOnPostgres` covers a missing snapshot: no field.

### Why stock `.env.example` alone fails

| Check | Behaviour |
| --- | --- |
| Empty `SHOPANDA_AUTH_JWT_SECRET` | Always rejected |
| Example DB password / `sslmode=disable` | Rejected unless `SHOPANDA_DEV_MODE=true` |
| `media.storage=local` without sign secret | Rejected unless `SHOPANDA_DEV_MODE=true` (set `SHOPANDA_MEDIA_LOCAL_SIGN_SECRET`, ≥32 bytes) |

## Running tests

```bash
go test ./plugins/ -run ImportBoundary -count=1
go test ./plugins/metaldogs/... -count=1   # unit; DSN tests skip without SHOPANDA_TEST_DSN
bash .github/scripts/check-product-docs-links.sh
# govuln (needs pinned govulncheck on PATH, as in CI):
# bash .github/scripts/run-govulncheck.sh
```

### DSN-gated feature tests (F2)

`docker-compose.override.yml` publishes Postgres on `127.0.0.1:${SHOPANDA_DATABASE_HOST_PORT:-5432}`. Upstream `docker-compose.yml` does not. Default password is `changeme` (same as compose service defaults).

```bash
docker compose up -d postgres
# If host 5432 is already taken:
#   SHOPANDA_DATABASE_HOST_PORT=5433 docker compose up -d postgres
export SHOPANDA_TEST_DSN='postgres://shopanda:changeme@127.0.0.1:5432/shopanda?sslmode=disable'
# Adjust host port in the DSN when using SHOPANDA_DATABASE_HOST_PORT.

go test ./plugins/metaldogs/... -count=1
# F2 harness canaries only (MetaStore + OpenIsolated pool); needs jq:
bash .github/scripts/run-metaldogs-integration-tests.sh
# Shopanda DSN packages (postgres/migrate/b2b) — separate from F2 proof:
bash .github/scripts/run-integration-tests.sh

# Coverage profiles (CI: no-DSN packages vs integration-metaldogs for adapter SQL):
go test ./plugins/metaldogs/ ./plugins/metaldogs/httpapi/ ./plugins/metaldogs/ports/ ./plugins/metaldogs/testutil/ \
  -count=1 -covermode=atomic -coverprofile=coverage-metaldogs-nodsn.out
go tool cover -func=coverage-metaldogs-nodsn.out
COVERPROFILE=coverage-metaldogs-integration.out bash .github/scripts/run-metaldogs-integration-tests.sh
```

`plugins/metaldogs/testutil.OpenIsolated` wraps `harness.OpenIsolated`: a **unique** schema per call and a DB whose pool connections pin `search_path` to it. Any `search_path` already in `SHOPANDA_TEST_DSN` is overwritten. It applies `plugin:metaldogs:*` migrations (`OpenIsolatedWithCore` also applies core) and drops the schema on cleanup. Deterministic helpers: `FakeClock`, `NewSeqGenerator`. Product clock/ID ports live in `plugins/metaldogs/ports`. When Actions billing returns, require `CI / integration-metaldogs` on `main` branch protection before closing CR-03.

- Storefront unit and E2E: `S1`.
- Opt-in smoke against real providers: `METALDOGS_SMOKE=1` plus credentials in env; costs money; never in CI.

## Resetting state

- Drop and recreate the dev database, rerun `./app setup`.
- Clear the local asset directory once `F4` defines it.

## Known pitfalls

- Do not develop Metal Dogs by editing a separate local Shopanda clone and copying files — merge via `upstream` only.
- Metal Dogs owns product docs under `docs/`; upstream guides are linked at the pin on GitHub (`docs/guides/README.md`).
- Before the next upstream upgrade: ensure this clone is **not shallow** (`test ! -f .git/shallow` or `git fetch --unshallow upstream`).

## Prevention / follow-up

- `AGENTS.md` must list the same commands; keep both in sync at CR-round closure.
