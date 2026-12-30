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

Fresh reviewer, 2026-12-30. No critical or important findings. Pre-E7 SKUs at add, validate and checkout, pre-C8 designs, lower-case and padded SKUs, seed refusals before any write and a second seed run all hold. No other path decides sale by tee colour. Fixed:

- **The seed could write a variant that never sells** (graded up from minor: an operator editing the CSV gets no error and an unsellable size). A lower-case size or another parent SKU matched the built SKU but not the pattern the sale check reads. The loader now also requires the sale check to read the row's colour back from the SKU. Test failed first.
- **The upgrade claim had no test.** A new DB test seeds over E1-style size-only SKUs: the ten colour SKUs are added and the old five are left as they were.
- **Stale "until E7" text** in `api.md` and one code comment.

Deferred (minor):

- The `disabled` refusal on create/PATCH/generate still says "tee colour not on sale yet"; "not offered yet" would fit better now that a white tee can be sold when the switch is on.
