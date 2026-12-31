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

Fresh reviewer, 2026-12-30. No critical findings. Fixed (the two code fixes with a test that failed first; the rate-limit example is a commented block with no test, checked by reading the limiter and config code):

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
- **A blocked `cart.validate` during the add answers `503` ("try again")** and logs as `unavailable`. The cart returns its own blocked-validation error, which the SDK's `IsValidation` does not recognise, so `Place` cannot tell it from an outage. Today every plugin check in the hook is also made in `Place` first, so only a race (the design expires mid-request) or another plugin's validator reaches it. Fix upstream: a helper next to `IsValidation`. Until then, any new `cart.validate` check is mirrored in `Place` (noted under X2 in the roadmap). Found in review round 4.

## Review round 2 (pasted review, 2026-12-31)

No blockers. Acted on (tests failed first unless noted):

- **The not-found mapping caught more than a missing cart.** AddItem also answers not-found for a variant deleted since the catalog read and for a cart line whose product row is gone; a retry fixes neither. On an AddItem not-found the plugin now re-reads the cart: gone is `503` `unavailable`, still there is `422` `unprocessable`. (The page still showed the retry message for that `422` and nothing logged it; fixed in round 3.) The re-read runs before an empty guest cart is discarded, so the discard cannot make the cart look gone; a failed discard is logged and no longer changes the answer. A not-found from Ensure stays `503`. Tests cover Ensure, AddItem with the cart gone and present, and both empty-guest paths.
- **The cause of a `503` was not logged.** `metaldogs.design.error` now logs every `unavailable` answer that carries a cause, not only those with a job id.
- **One limit, one place.** Templates now refuse a dog-name `max_length` above 40 (`domain.MaxDogNameLength`), so a mismatch fails at template load. The label pattern is built from the same constant. The cut stays, for a name saved under an older template.
- **Tighter label tests:** the exact 40-character cut, and a cut landing on a space (trimmed to 39). These passed at once: they tighten what the first test let through, they do not show a new bug.
- **Rate-limit example:** the comment is split into short lines, leads with "no second `rate_limit` key", says the copied rules are kept in step by hand, and the `/customize/` entry sets `on_error: local` like the others. No test (commented YAML). Checked: a config with a second `rate_limit` key fails at load ("mapping key \"rate_limit\" already defined").
- **Smoke rerun:** the page smoke passes on an app built with this round's changes (2026-12-31), through to the cart line "Projekt: Burek".

## Review round 3 (pasted review, 2026-12-31)

No blockers. Acted on (tests failed first):

- **The shopper was still told to retry.** Round 2 changed the status code, not the page: a `422` on add showed "Spróbuj ponownie" like a `503`, and "product is not available" never left the server. The page now says "Tego rozmiaru nie można teraz dodać do koszyka. Wybierz inny rozmiar." and reads the sizes again, so a size that is gone disappears; the message stays after the reload. Every `422` on this route is one a retry does not fix.
- **The `422` left no trace.** The plugin logs `metaldogs.cart.add_refused` with the cart id, the variant id and the cause when it answers `422` after the re-read.
- **A failed re-read was hidden.** A re-read that fails for another reason is still `503`, and the cause now carries both the not-found and the re-read error, so the `metaldogs.design.error` line shows the real fault. Test added.
- **The label cut was described as a live case.** The code comments and `api.md` now call it a safeguard: templates refuse a dog name over 40.

## Review round 4 (pasted review, 2026-12-31)

No blockers. The blocked-validation `503` is recorded under Deferred, with the rule in the X2 notes. Acted on:

- **The refusal copy no longer says "Wybierz inny rozmiar"**: a `422` also covers a tee taken off sale and a broken line elsewhere in the cart, where no size works. It now reads "Tego rozmiaru nie można teraz dodać do koszyka." Test failed first.
- **`409 design_mismatch` is a refusal, not a retry**: same message and a size reload. Test failed first.
- **The two reload branches after a refusal are tested**: the reload fails, then its retry brings back the refusal message with the sizes; the reload finds nothing in stock and says so. Both passed at once: the behaviour was there, only untested.

## Review round 5 (pasted review, 2026-12-31)

No blockers or major concerns. Acted on:

- **The mirroring rule is now at the code:** a comment on the `cart.validate` hook says any check added there (or in `validateDesignLine`) must also run in `Place` before the add, until the SDK can recognise a blocked validation. The roadmap note stays. Comment only, no test.

Accepted as is: the refusal message gives no next step for the rare broken-cart-line case.

