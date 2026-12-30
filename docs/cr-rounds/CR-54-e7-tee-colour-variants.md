# CR-54: E7 tee colour variants

- Closed: 2026-12-30
- Slices: E7
- Milestone progress: M3 → C6, C7, E1, E2, E3, E4a, E4b, E5, E6a and E7 done; C1b, S5, S6, G5, P0, P1, O2 and O4 open

## What shipped

- **Ten variants.** The tee is tee colour × size: `MDOGS-TEE-BLK-S` … `MDOGS-TEE-WHT-XXL`, names `Black S` … `White XXL`, attributes `size` and `tee_colour`. Still `draft`, stock 0, the same placeholder price. `products.csv` gains a required `tee_colour` column.
- **The colour is in the SKU** (the user's call, approach A in the [design](../superpowers/specs/2026-12-30-e7-tee-colour-variants-design.md)). `CatalogPort.FindVariants` returns no variant attributes, so the plugin reads the colour back from `^MDOGS-TEE-(BLK|WHT)-[A-Z0-9]+$`. No upstream change. The loader refuses a row whose SKU is not `<parent_sku>-<code>-<size>` for its colour and size, so the seed cannot write a SKU the plugin would misread.
- **Sale by colour.** Add-to-cart, `cart.validate` and the checkout step accept a custom-tee line only when the variant's colour is the design's (a design from before C8 is black). Otherwise `409 design_mismatch` before the cart is touched, or `metaldogs.design_mismatch` ("tee colour does not match the design"). A SKU with no colour (an E1 SKU, or one renamed in the admin) is refused, never read as black. The blanket "white is not on sale" refusal is gone: a white design now sells on a white tee.
- **`white_tee_enabled` stays** as the page switch for offering the white tee until the black-ink artwork is approved for sale. The cart does not read it.
- **Upgrade.** Seeding is create-only by SKU: a database seeded at E1 gets the ten new variants and keeps the five size-only ones, which are refused at sale. Archive them before launch ([plugin README](../../plugins/metaldogs/README.md#catalog-e1-e7)).

Docs: ADR-0010 Accepted (SKU scheme in decision 5), ADR-0009 E7 note, plugin README catalog and sale check, `api.md` add-to-cart and validate, local-development runbook, product config example.

## Final review

Pending.
