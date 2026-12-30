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

- **A cold page load is about 22 requests**, above the default rate-limit burst of 20 per address; going back to the page after the cart got `429` on the design and its pictures. The product config example now gives the page's module files under `/customize/` their own `rate_limit.per_route` bucket (rate 20, burst 60), next to the route rules from the upstream example; there are no built-in route rules, so it is merged into the operator's list. The O4 launch gate carries the real fix (exempt or cache the page files, see CR-46/CR-50).

Docs: plugin README (current surface, page), `api.md` add-to-cart, storefront README smoke, local-development runbook (seed, publish, stock for the smoke), product config example, roadmap S5 and O4.

## Final review

Fresh reviewer, 2026-12-30. No critical findings. Fixed (tests failed first):

- **A long dog name made the design unbuyable.** Templates cap the dog name themselves with no upper limit, and the label field takes at most 40 characters, so a template allowing more would turn every add into `422`. The label is now cut to 40 characters.
- **A vanished cart read as a gone design.** A "not found" from the session cart (Ensure or AddItem) was answered `404`, and the page then drops the design from the tab. It is now `503` `unavailable`: the page offers another try and keeps the design.
- **The rate-limit example was wrong.** It said `per_route` replaces a platform list (there is none), dropped the password-reset and back-in-stock rules and `on_error: local`, and claimed to cover the whole page. It now keeps every rule from the upstream example, says to merge it, and says only the module files move.
- **`api.md`** said "The field is private" right after the label sentences; it now names `metaldogs.design_id`, and the `503` row covers the cart case.

Deferred (minor):

- "Zacznij od nowa" and a template switch stay enabled while an add is in flight; the line lands but the shopper is not told.
- Focus falls to the page after a failed add (the button was disabled); approve already refocuses.
- The status line is re-inserted on each change, so a screen reader may miss the first message.
- A `409 invalid_transition` that re-reads as still `approved` (replica lag) rebuilds the picker and can repeat.
- A `429` on add shows the generic failure with no wait time.
- A tee that is active but hidden also answers `404`, so the page says "not on sale yet".
- The label is "Projekt" on non-Polish orders and emails.
- No DB test of the `/cart` HTML (only the JSON API and the opt-in smoke), and the smoke matches "Projekt:" and "Burek" anywhere on the page.
- The label field's Init error is not wrapped like the design-id one.
