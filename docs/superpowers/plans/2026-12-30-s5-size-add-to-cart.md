# S5 Size selection and add to cart Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Size picker in the approved view, add to cart with a visible design label, land on `/cart`.

**Architecture:** Server: a public plugin-only cart field `metaldogs.design_label` written by `Place`. Page: `api.js` gains `listTeeSizes` and `addToCart`; a new `sizes.js` owns the picker; `progress.js` mounts it in the approved view.

**Tech Stack:** Go plugin; vanilla ES modules, `node --test` with the fake DOM; headless Chrome smoke.

**Spec:** `docs/superpowers/specs/2026-12-30-s5-size-add-to-cart-design.md`

## Global Constraints

- Strings only from `copy.pl.js`, set with `textContent`; no `https://` literal in page files.
- SKU rule: `^MDOGS-TEE-(BLK|WHT)-([A-Z0-9]+)$`; `BLK` black, `WHT` white; design tee `""` = black.
- Field: code `metaldogs.design_label`, label `Projekt`, public, plugin-only write, snapshot, regex `^.{1,40}$`.
- `cart_url` used only if it starts with `/` and not `//` or `/\`; else `/cart`.

## Review Focus

- Variants list with E1 SKUs or another colour: never offered.
- Double press on "Dodaj do koszyka": one request.
- `409 conflict` (size already in cart with another design): message, no navigation.
- Approved view after reload with the tee draft (`404`): message, no button, "Zacznij od nowa" still there.
- Design label in the cart page HTML and not the design id.

---

### Task 1: Design label field

**Files:** `plugins/metaldogs/ports/sessioncart.go` (code const), `design_field.go`, `cart_place.go`; tests `cart_place_test.go`, `cart_add_test.go` (DB: label stored and shown on `/cart`).

- [ ] Tests: Place writes both extensions with the label = dog name; empty dog name → only the design id; DB: `/cart` HTML contains `Projekt:` and the dog name, not the design id.
- [ ] Run → FAIL; implement; run → PASS; commit.

### Task 2: API calls

**Files:** `storefront/js/api.js`; test `storefront/test/api_cart.test.js`.

**Produces:** `listTeeSizes({teeColour}, fetchFn) → [{variantId, size, inStock}]` (ordered; `ApiError` status 404 when not on sale); `addToCart({designId, ownerToken, variantId}, fetchFn) → {cartUrl}`.

- [ ] Tests: colour filter, E1 SKU dropped, order, in_stock from offers, 404, add-to-cart body and auth, cart_url sanitising, error fields.
- [ ] FAIL → implement → PASS; commit.

### Task 3: Picker in the approved view

**Files:** create `storefront/js/sizes.js`; modify `progress.js`, `copy.pl.js`, `css/customizer.css`, `form.js` (defaultApi), `main.js` (navigate); tests `storefront/test/sizes.test.js`, `copy.test.js`, `harness.js` (fake API: sizes, addToCart).

**Interfaces:** `mountSizes(slot, {api, auth, teeColour, navigate, onGone}) → {destroy()}`.

- [ ] Tests: loading → radio per size, out-of-stock disabled; button disabled until a pick; one request on double press; 200 → navigate(cartUrl); 409 conflict text; 404 → onGone; error → retry; tee 404 → not-on-sale text; ordered → no picker.
- [ ] FAIL → implement → PASS (`node --test` in storefront); commit.

### Task 4: Smoke, docs

- [ ] `e2e/smoke.mjs`: after the approved reload pick M, add, wait for `/cart`, check `Projekt:` and the dog name.
- [ ] Runbook: seed, publish, stock for the smoke. README (storefront, plugin), `api.md` field, ROADMAP S5 DONE, CR-55 + index. Run unit.sh, DSN suite, smoke, docs checks. Commit.
