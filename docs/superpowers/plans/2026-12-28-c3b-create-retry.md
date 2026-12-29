# C3b create retry Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A design create retried with the same upload, client-minted owner token and inputs returns the existing design instead of `upload_already_attached`.

**Architecture:** Optional `owner_token` on `POST /designs`; `DesignService.Create` hashes it instead of minting. When the upload is already attached (lookup or `ErrAssetBindConflict`), a replay helper authorizes the owning design with the token (`loadAuthorized`) and compares inputs. The page mints the token per upload.

**Tech Stack:** Go (plugin `plugins/metaldogs`), vanilla ES modules (`storefront/`).

**Spec:** `docs/superpowers/specs/2026-12-28-c3b-create-retry-design.md`

## Global Constraints

- Token: base64url no padding, 32 bytes; store only `SHA-256(bytes)`; constant-time compare (`OwnerTokenMatches`). Never log tokens.
- Missing `owner_token` → server mints (unchanged behaviour). Malformed → `400 bad_request`.
- Replay → `200`; fresh create → `201`. Any replay failure → `upload_already_attached` (no existence leak).
- Storefront: no npm; textContent only; strings in `copy.pl.js`.
- Checks: `env -u SHOPANDA_TEST_DSN bash scripts/ci/unit.sh`; DSN suite on port 5433; ImportBoundary; upstream deviations; docs links; docs-policy.

## Review Focus

- A token for design A presented with design B's upload → must not return B (token is checked against the owning design, not any design).
- A replay with changed texts or tee colour → `upload_already_attached`, never the old design.
- An expired owning design → `upload_already_attached`.
- Two concurrent creates with the same token and upload → one `201`, one `200`, same id (DSN test).
- A client token that is the wrong length or not base64url → `400` before any lookup.

---

### Task 1: Application replay

**Files:** Modify `plugins/metaldogs/application/design.go` (`CreateInput.OwnerToken string`, `DesignView.Replayed bool`, replay helper); test `plugins/metaldogs/application/create_replay_test.go`.

- [ ] Tests (RED): client token stored as its hash and echoed; malformed token → `DesignErrBadRequest`; retry same inputs → same id, `Replayed`; changed text / tee → `upload_already_attached`; wrong token, other design's upload, expired → `upload_already_attached`; no token + attached → `upload_already_attached` (unchanged); `ErrAssetBindConflict` path replays.
- [ ] Implement; GREEN; `go test ./plugins/metaldogs/application/`.
- [ ] Commit.

### Task 2: HTTP

**Files:** `plugins/metaldogs/httpapi/designs.go` (`owner_token` body field; `200` when `Replayed`); test in `httpapi/designs_test.go`; DSN race test next to `adapters/postgres/design_repo_test.go` or the customizer routes test.

- [ ] Tests (RED): body token round-trips; replay `200` same id; malformed `400`. DSN: two concurrent creates → `201` + `200`.
- [ ] Implement; GREEN; commit.

### Task 3: Page

**Files:** `storefront/js/token.js` (`newOwnerToken(crypto = globalThis.crypto)`), `api.js` (`createDesign` sends `owner_token`), `form.js` (token per upload), `errors.js` / `copy.pl.js` (`upload_already_attached` → `photoExpired`; drop `designMaybeSaved`); tests `test/token.test.js`, `form.test.js`, `errors.test.js`, `api_design.test.js`.

- [ ] Tests (RED): token is 43-char base64url from 32 random bytes; create body carries it; a retry after a network error sends the same token and upload; a dropped upload gets a new token.
- [ ] Implement; GREEN; smoke rerun; commit.

### Task 4: Docs

ADR-0007 amendment, `docs/architecture/api.md`, ROADMAP C3b entry, CR-51 + index, storefront README rows. Run docs checks; commit.
