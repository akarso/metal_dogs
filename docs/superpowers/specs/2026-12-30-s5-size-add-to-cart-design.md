# S5 · Size selection and add to cart — design

**Status:** approved 2026-12-30 (cart line: option B, a text label).

## Intent

After approving, the shopper picks a size of the tee in the design's colour, adds it to the cart with the design attached, and lands on the Shopanda cart page. The cart line says which design it is, so two shirts with different dogs can be told apart.

## Goals

- The approved view shows a size picker built from `GET /api/v1/products/mdogs-tee/variants`, keeping only variants whose SKU reads as the design's colour (`MDOGS-TEE-<BLK|WHT>-<size>`, the rule the cart uses; ADR-0010). Sizes not in stock are shown but cannot be picked.
- "Dodaj do koszyka" posts `{variant_id}` to `POST /api/customizer/designs/{id}/add-to-cart` (E2) and then goes to the `cart_url` it returns.
- Add-to-cart also writes a new public cart-line field `metaldogs.design_label` = the design's dog name. The cart page shows it as "Projekt: Burek"; it is copied to the order line (snapshot) like the design id.
- E2E: the page smoke goes through to `/cart` and sees the label.

## Non-goals

- No thumbnail in the cart line (no core hook; would be an upstream slice).
- No price on the picker: the offer amount is net, the cart page shows prices.
- No re-order for an `ordered` design (the clone route exists; a page for it is later).

## Anti-goals

- The picker must never offer a variant the cart would refuse (other colour, no colour in the SKU).
- The design label must not leak the design id or the owner token.

## Approaches (cart line)

| | Approach | Trade-off |
| --- | --- | --- |
| A | Nothing extra | No server change; two designs in one cart look the same |
| **B (picked)** | Public text field with the dog name | Small server change; also shows on the order pages and email |
| C | Thumbnail | Needs an upstream cart-line hook; separate slice |

## Decided

- Field `metaldogs.design_label`: cart item, string, snapshot, **public**, plugin-only write, label `Projekt`, regex `^.{1,40}$`. Written in the same `AddItem` as the design id. Not written when the dog name is empty. A line already holding the same design (idempotent re-add) is not rewritten.
- Variants are read without auth from the page. `404` (tee still draft) → "Ta koszulka nie jest jeszcze w sprzedaży." Network or server error → retry button.
- Add-to-cart answers: `200` → go to `cart_url` (same-origin path only, else `/cart`); `404` → expired flow as in S3; `409 conflict` → "W koszyku jest już ten rozmiar z innym projektem…"; other `409` / `422` / `5xx` / network → "Nie udało się dodać do koszyka", button again.
- An `ordered` design shows the approved view without the picker.
- Smoke prerequisite: tee seeded, published and stocked (runbook commands).

## Left to the builder

- Picker markup: radio group in a fieldset, sizes in the order S, M, L, XL, XXL, unknown sizes after.
- The cart-label value is the dog name as stored (`NormalizeText`).
