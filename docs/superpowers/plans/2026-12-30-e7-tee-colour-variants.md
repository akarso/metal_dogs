# E7 Tee colour variants Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Colour × size tee variants, and a cart line accepted only when the variant colour matches the design.

**Architecture:** The seed writes ten SKUs `MDOGS-TEE-<BLK|WHT>-<size>` with `size` and `tee_colour` attributes. The plugin reads the colour back from the SKU (the catalog port has no attributes), in one pure domain function used by add-to-cart, `cart.validate` and checkout.

**Tech Stack:** Go, Postgres test DB (`testutil.OpenIsolatedWithCore`).

**Spec:** `docs/superpowers/specs/2026-12-30-e7-tee-colour-variants-design.md`

## Global Constraints

- SKU pattern `^MDOGS-TEE-(BLK|WHT)-[A-Z0-9]+$`; `BLK` = `black`, `WHT` = `white`.
- A design with stored tee colour `""` is black (`domain.EffectiveTeeColour`).
- Mismatch: add-to-cart `409` code `design_mismatch`; validate/checkout code `metaldogs.design_mismatch`; message `tee colour does not match the design`.
- Unparseable SKU under `mdogs-tee` = mismatch (fail closed).
- Seed stays draft, stock 0, price `80,49` PLN for all ten.

## Review Focus

- A pre-E7 SKU (`MDOGS-TEE-M`) still in a cart: blocked at validate and checkout, refused at add.
- A pre-C8 design (tee colour `""`) on a black variant: accepted.
- Lower-case or padded SKU (`mdogs-tee-blk-m`): treated as no colour (refused), not guessed.
- Seed row whose SKU and `tee_colour`/`size` disagree: refused before any write.
- Second seed run: ten variants, nothing changed.

---

### Task 1: Variant colour from SKU

**Files:** Modify `plugins/metaldogs/domain/tee_colour.go`; Test `plugins/metaldogs/domain/tee_colour_test.go`

**Interfaces:** Produces `domain.VariantTeeColour(sku string) (string, bool)` and `domain.TeeSKU(parentSKU, tee, size string) (string, error)`.

- [ ] Test `TestVariantTeeColour`: `MDOGS-TEE-BLK-M`→(black,true); `MDOGS-TEE-WHT-XXL`→(white,true); `MDOGS-TEE-M`, `mdogs-tee-blk-m`, ` MDOGS-TEE-BLK-M`, `MDOGS-TEE-RED-M`, `MDOGS-TEE-BLK-`, `""`→("",false). `TestTeeSKU`: (MDOGS-TEE, black, S)→`MDOGS-TEE-BLK-S`; unknown colour → error.
- [ ] Run `go test ./plugins/metaldogs/domain/ -run 'TestVariantTeeColour|TestTeeSKU'` → FAIL (undefined).
- [ ] Implement; run → PASS. Commit.

### Task 2: Seed ten variants

**Files:** Modify `plugins/metaldogs/catalog/{products,prices,stock}.csv`, `plugins/metaldogs/catalog/seed.go`; tests `plugins/metaldogs/catalog_seed_test.go`, `plugins/metaldogs/catalog/seed_amount_test.go`, `plugins/metaldogs/cart_harness_test.go` (`teeSKUs`), every test naming `MDOGS-TEE-M`/`-L`/`-S` (→ `MDOGS-TEE-BLK-*`), `cmd/api/register_plugins_metaldogs_test.go`.

**Interfaces:** Consumes `domain.TeeSKU`.

- [ ] `assertTeeVariants` wants ten SKUs with `size` and `tee_colour`. New loader tests: `tee_colour` empty / `red` → error naming column `tee_colour`; SKU `MDOGS-TEE-M` with black M → error naming column `sku`.
- [ ] Run `go test ./plugins/metaldogs/ -run TestCatalogSeed` → FAIL.
- [ ] Add the `tee_colour` column (required), the SKU check, `Attributes{"size","tee_colour"}`, variant names `Black S`…; rewrite the CSVs (ten rows each). Rename SKUs in tests.
- [ ] Run `go test ./plugins/metaldogs/... ./cmd/api/` → PASS. Commit.

### Task 3: Line check by variant colour

**Files:** Modify `plugins/metaldogs/design_line.go`, `cart_validate.go`, `checkout_sale.go`; Test `design_line_test.go`, `checkout_sale_test.go`, `cart_validation_test.go`.

**Interfaces:** `designLineInput.VariantSKU string`.

- [ ] Table cases: black design on BLK ok; white on WHT ok; `""` on BLK ok; white on BLK, black on WHT, black on `MDOGS-TEE-M` → mismatch with the new message. DB test: white design line on a white variant passes checkout; on a black variant is refused.
- [ ] Run → FAIL. Implement (pass `found[id].SKU`). Run → PASS. Commit.

### Task 4: Add-to-cart colour match

**Files:** Modify `plugins/metaldogs/application/addtocart.go`, `plugins/metaldogs/cart_place.go`, remove `TeeColourOnSale` (+ its test); Test `cart_add_test.go`, `cart_place_test.go`, `application/addtocart_test.go` if present.

**Interfaces:** `DesignLineCart.Place(ctx, w, r, variantID, designID, teeColour string)`.

- [ ] Cases: white design + WHT-M → 200; white + BLK-M → 409 `design_mismatch`; black + WHT-M → 409; fake-catalog Place with SKU `MDOGS-TEE-M` → mismatch, cart untouched.
- [ ] Run → FAIL. Implement. Run `go test ./plugins/metaldogs/...` → PASS. Commit.

### Task 5: Docs

- [ ] ADR-0009 E1 note + ADR-0010 decision 5 (SKU scheme), plugin README catalog + runbook line (archive old SKUs), ROADMAP E7 DONE, CR-54 + index row, `TeeReasonDisabled` comment. Run `bash scripts/ci/unit.sh` and the docs checks. Commit.
