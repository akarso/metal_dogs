# CR-54: E7 tee colour variants

- Closed: 2026-12-30
- Slices: E7
- Milestone progress: M3 → C6, C7, E1, E2, E3, E4a, E4b, E5, E6a and E7 done; C1b, S5, S6, G5, P0, P1, O2 and O4 open

## What shipped

- **Ten variants.** The tee is tee colour × size: `MDOGS-TEE-BLK-S` … `MDOGS-TEE-WHT-XXL`, names `Czarna S` … `Biała XXL`, attributes `size` and `tee_colour`. Still `draft`, stock 0, the same placeholder price. `products.csv` gains a required `tee_colour` column.
- **The colour is in the SKU** (the user's call, approach A in the [design](../superpowers/specs/2026-12-30-e7-tee-colour-variants-design.md)). `CatalogPort.FindVariants` returns no variant attributes, so the plugin reads the colour back from `^MDOGS-TEE-(BLK|WHT)-[A-Z0-9]+$`. No upstream change. The loader refuses a row whose SKU is not `<parent_sku>-<code>-<size>` for its colour and size, so the seed cannot write a SKU the plugin would misread.
- **Sale by colour.** Add-to-cart, `cart.validate` and the checkout step accept a custom-tee line only when the variant's colour is the design's (a design from before C8 is black). Otherwise `409 design_mismatch` before the cart is touched, or `metaldogs.design_mismatch` ("tee colour does not match the design"). A SKU with no colour (an E1 SKU, or one renamed in the admin) is refused, never read as black. The blanket "white is not on sale" refusal is gone: a white design now sells on a white tee.
- **`white_tee_enabled` stays** as the page switch for offering the white tee until the black-ink artwork is approved for sale. The cart does not read it.
- **Upgrade.** Seeding is create-only by SKU: a database seeded at E1 gets the ten new variants and keeps the five size-only ones, which are refused at sale. Shopanda cannot archive or delete one variant, so the README gives one SQL delete to run before launch ([plugin README](../../plugins/metaldogs/README.md#catalog-e1-e7)).

Docs: ADR-0010 Accepted (SKU scheme in decision 5), ADR-0009 E7 note, plugin README catalog and sale check, `api.md` add-to-cart and validate, local-development runbook, product config example.

## Final review

Fresh reviewer, 2026-12-30. No critical or important findings. Pre-E7 SKUs at add, validate and checkout, pre-C8 designs, lower-case and padded SKUs, seed refusals before any write and a second seed run all hold. No other path decides sale by tee colour. Fixed:

- **The seed could write a variant that never sells** (graded up from minor: an operator editing the CSV gets no error and an unsellable size). A lower-case size or another parent SKU matched the built SKU but not the pattern the sale check reads. The loader now also requires the sale check to read the row's colour back from the SKU. Test failed first.
- **The upgrade claim had no test.** A new DB test seeds over E1-style size-only SKUs: the ten colour SKUs are added and the old five are left as they were.
- **Stale "until E7" text** in `api.md` and one code comment.

Deferred (minor):

- The `disabled` refusal on create/PATCH/generate still says "tee colour not on sale yet"; "not offered yet" would fit better now that a white tee can be sold when the switch is on.

## Review round 2 (pasted review, 2026-12-30)

No blockers. Acted on:

- **The upgrade step could not be done.** Variants have no status and the admin cannot delete one, so "archive them" was impossible. The README now gives one SQL delete (extended in round 3). `TestCatalogSeed_OverE1SKUs` builds real E1 rows (size only, E1 names), seeds E7 over them, checks the five are left alone and carry no readable colour, then runs that statement verbatim: ten variants remain, priced and stocked.
- **`white_tee_enabled` no longer stops a sale.** Kept as decided in the design, and the comment, README, runbook and config example now say so plainly: it stops new white designs, and a white design made while it was on can still be approved and bought. `TestAddToCart_WhiteDesignSellsWithWhiteTeeSwitchOff` pins it.
- **Colour in two places.** ADR-0010 and the README now say the SKU is the only source; the attribute is display only, and S5 must filter with the SKU rule. A later seed run fails if the attribute was edited in the admin.
- **Seed errors name the right column:** `parent_sku` for another parent, `size` for a size outside capital letters and digits. Tests failed first.
- **`TeeSKU` refuses any colour it does not know** itself, instead of borrowing `InkFor`'s answer.
- **A SKU with no colour says so:** "variant has no tee colour" (code still `design_mismatch`) at add and in `cart.validate`. Tests failed first. (Checkout: see round 3.)
- **`Place` takes the design**, not three loose strings.
- **Polish variant names:** `Czarna S` … `Biała XXL`. Variants are create-only, so this had to change before anything is seeded with E7.
- **The core and B2B failures** seen with `SHOPANDA_TEST_DSN` set during `unit.sh` also fail on `main` (b2b groups and pricing, six `internal/interfaces/http` refund and late-payment tests). They pass when run alone, so they look like tests sharing one database when run together. This branch does not touch those packages.

Not changed: the loader is now tee-only (a second garment is X2 and will change the loader and the pattern together); `Place` still takes the colour from the caller, which loads the design itself, and `cart.validate` re-reads it.

## Review round 3 (pasted review, 2026-12-30)

No blockers. Acted on:

- **Checkout dropped the new message** (round 2 overstated it). The client refusal keeps only codes (contract unchanged); the `metaldogs.checkout.design_refused` log now has `reasons`, one sale-check message per line, so support can tell a SKU with no colour from a real colour mismatch. Test failed first.
- **The cleanup left cart lines behind.** The upgrade SQL is now one transaction that deletes cart lines on the five variants first, and the README says the variant delete should report 5 rows. The test puts an E1 line and a colour line in a cart; only the E1 line goes.
- **README and test SQL are now checked against each other:** the test fails when the README block differs from its constant (it did, before the README was updated).
- **README notes:** names are create-only and not compared, so a database seeded from an earlier E7 commit keeps the English names; an admin edit of `tee_colour` fails the next seed, prices included.
- **`TeeLineRefusal`** returns only the message ("" = fits). The size rule lives once, in `domain.ValidTeeSize`.

The white-tee switch stays as decided: it stops new white designs and does not stop a sale. Rollback (switch on, then off) leaves white designs already made buyable until they expire. No production database has had the switch on.

## Review round 4 (pasted review, 2026-12-30)

No blockers, ready to merge. One nit fixed: the upgrade block ended in `COMMIT`, so "roll back if the count is not 5" could not be followed when it was pasted whole. The block now leaves the transaction open; the operator checks the count and runs `COMMIT;` or `ROLLBACK;`. The test runs the block and the `COMMIT` on one connection.

Noted for later, not in this PR: if the white-tee switch is ever made a real sale stop, the check belongs in the shared line check (`validateDesignLine`), not only in approve and add-to-cart, or a white line already in a cart would still pass checkout.
