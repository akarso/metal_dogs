# E7 · Tee colour variants — design

**Status:** approved 2026-12-30 (approach A).

## Intent

The tee product gets colour × size variants, so a white-tee design can be sold on a white tee and a black-tee design on a black tee ([ADR-0010](../../adr/0010-tee-colour-pairs-and-design-texts.md) decision 5). S5 (size picker) comes next and filters sizes by the design's colour.

## Goals

- Seed ten variants: black and white × S, M, L, XL, XXL. All draft, stock 0, same placeholder price.
- Each variant has the attributes `size` and `tee_colour` (`black` | `white`).
- Add-to-cart, `cart.validate` and the E3 checkout step accept a line only when the variant's tee colour equals the design's (a design from before C8 counts as black). Otherwise `409 design_mismatch` (add) or `metaldogs.design_mismatch` (validate, checkout).

## Non-goals

- No size picker (S5). No change to the white-tee page flag. No upstream Shopanda change.

## Anti-goals

- A line whose variant colour cannot be read must never pass (fail closed).

## Constraints

- `CatalogPort.FindVariants` returns ID, ProductSlug, SKU, Name; no attributes.
- The seed port is create-only by SKU and errors when a seed attribute differs from the stored one, so existing SKUs cannot gain `tee_colour`.

## Approaches

| | Approach | Trade-off |
| --- | --- | --- |
| **A (picked)** | Colour read from the SKU: `MDOGS-TEE-BLK-<size>` / `MDOGS-TEE-WHT-<size>`; the seed also sets `tee_colour` | No upstream change. A SKU renamed in admin stops selling (fail closed) |
| B | Add attributes to the core catalog lookup | Cleaner, but an upstream PR and a pin bump first |
| C | Plugin table variant → colour, written by the seed | More moving parts, can drift, no gain over A |

## Decided

- SKU scheme `<parent_sku>-<BLK|WHT>-<size>`. The plugin parses `^MDOGS-TEE-(BLK|WHT)-[A-Z0-9]+$`; anything else under `mdogs-tee` has no colour and is a mismatch.
- `products.csv` gains a `tee_colour` column; the loader refuses a colour other than `black`/`white` and a SKU that is not `<parent_sku>-<code>-<size>`.
- The old five SKUs (`MDOGS-TEE-S` … `XXL`) stay in already-seeded databases as drafts; they read as no colour and are refused. Shopanda cannot archive or delete one variant, so the README gives one SQL delete (review round 2).
- `white_tee_enabled` stays as the page switch for offering the white tee (white-ink quality gate). It no longer decides what the cart accepts.
- The blanket `TeeColourOnSale` refusal is removed. Message for the mismatch: `tee colour does not match the design`.

## Left to the builder

- Variant names (my call: `Czarna S`, `Biała S`; changed from English in review, the shop is Polish).
- Where the SKU parse lives (my call: `domain`, pure function).
