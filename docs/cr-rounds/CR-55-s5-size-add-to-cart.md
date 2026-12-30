# CR-55: S5 size and add to cart

- Closed: 2026-12-30
- Slices: S5
- Milestone progress: M3 → C6, C7, E1, E2, E3, E4a, E4b, E5, E6a, E7 and S5 done; C1b, S6, G5, P0, P1, O2 and O4 open

## What shipped

- **Cart line names the design** (the user's call, option B in the [design](../superpowers/specs/2026-12-30-s5-size-add-to-cart-design.md)): a text label, not a thumbnail. New cart-line field `metaldogs.design_label`, public, plugin-only write, snapshot storage, label `Projekt`, at most 40 characters. Add-to-cart writes the design's normalized dog name with the design id, so the Shopanda cart page shows "Projekt: Burek". Snapshot storage copies it onto the order line. No dog name, no label.
- **Sizes under the approved design.** The page reads the tee's variants, keeps those whose SKU carries the design's tee colour (the same rule as the sale check; a design with no colour is black), and lists them in size order. A size with no stock (and no backorder) is shown and cannot be picked. "Dodaj do koszyka" adds the picked size and opens `/cart`. No price on the page; the cart shows it.
- **Answers handled.** A draft tee (`404`) says it is not on sale yet. A load failure offers a retry. Add answers: `404` is the gone-design screen, `409 invalid_transition` reloads the design, `409 conflict` says the cart already has that size with another design, anything else a generic failure. One request at a time. An `ordered` design shows no sizes.
- **Page smoke to the cart.** The opt-in smoke picks a size, lands on `/cart`, checks the "Projekt: Burek" line, then goes back to the page.

## Found on the way

- **A cold page load is about 22 requests**, above the default rate-limit burst of 20 per address; going back to the page after the cart got `429` on the design and its pictures. The product config example now gives `/customize/` its own `rate_limit.per_route` bucket (rate 20, burst 60, auth entries kept). The O4 launch gate carries the real fix (exempt or cache the page files, see CR-46/CR-50).

Docs: plugin README (current surface, page), `api.md` add-to-cart, storefront README smoke, local-development runbook (seed, publish, stock for the smoke), product config example, roadmap S5 and O4.

## Final review

Pending.
