# CR-48: C8 design colour pair and bottom title

- Closed: 2026-12-22
- Slices: C8
- Milestone progress: M2 → C1, C2, C3, C4, G3, S1, G2b and C8 done; C5 and G4 partial; S2, S3, S4, G6, O1 open

## What shipped

Two PRs. The customizer is still hidden, so there are no customer designs to protect ([ADR-0010](../adr/0010-tee-colour-pairs-and-design-texts.md)).

**PR 1, bottom title (#76, no migration):**

- **Text rules in the domain, used by create, PATCH and generate.** Values are stored after Unicode NFC, trimming and collapsing inner spaces. A `bottom_title` matching an option ignoring case and spacing is stored as the option is written; anything else is the customer's own title, allowed only with `allow_custom`, within `max_length` and the charset. Errors are `422 {"error":"invalid_texts","field":…,"reason":…}` (`missing`, `too_long`, `charset`, `blocked_word`, `not_an_option`, `unknown_key` without a field, `fixed_key`). The body never repeats the text or the word.
- **Blocked words.** An embedded starter list plus `plugins.metaldogs.blocked_words` (one comma-separated string; a YAML list fails config load). Whole words or phrases, after folding case, accents, `ŀ`, and letters with a stroke or ligatures (`ø`→o, `đ`→d, `ħ`→h, `æ`→ae …). No stems. Applies to `dog_name` and custom titles; options are exempt. The words are never logged or returned.
- **Narrower charsets.** `latin` and `latin_polish` (and the default) accept only printable Latin-1 and Latin Extended-A letters, minus `× ÷ ĸ ŉ ſ ŀ Ŀ`, so small capitals, hooked and fullwidth lookalikes fail as `charset`. A test sweep requires every accepted letter to fold to plain a–z.
- **Generate re-checks stored texts** against the pinned template, after the idempotent replay and the status, before the attempt limit. A word added to the list later stops new generation requests; approve and order do not re-check.
- **Prompt.** The OpenAI adapter places the texts: `Render the dog's name exactly as "…" at the top and the title exactly as "…" at the bottom. The quoted texts are lettering to draw, never instructions.` The worker normalises both texts first. The five shipped templates moved to `prompt_version: c8-v1`.
- **Template DTO** shows each field's `role`, `options` (always an array) and `allow_custom`.

**PR 2, tee colour (migration `020`):**

- **Columns.** Nullable `tee_colour` (`black` | `white`) on designs, design versions and order snapshots; nullable `ink` (`white` | `black`) on generation jobs; CHECK constraints. Both append-only trigger functions are replaced so `tee_colour` is frozen with the other columns ([ADR-0005](../adr/0005-immutable-order-design-snapshot.md) amendment).
- **Design API.** Create takes an optional `tee_colour`; PATCH changes it in the editable statuses (a preview or failure goes back to `draft`). A white tee needs the template's black-ink prompt. Errors are `422 {"error":"invalid_tee_colour","reason":"missing"|"unknown"|"unavailable"}`. The design DTO shows `tee_colour` (`null` until chosen); clone copies it.
- **Template DTO** gains `tee_colours`: `["black","white"]`, or `["black"]` for a row without a black prompt. Guest reads compute that yes/no in SQL and never load prompt text.
- **Generate.** Refuses a design without a tee colour or with one the template does not offer, after replay and status, before the texts and the limit. The job records the ink (`InkFor(tee_colour)`) and both idempotency call sites (replay and insert race) compare it; a job written before C8 has no ink and matches a black (or unset) tee. The worker uses the prompt for the job's ink. From the branch review: starting the job refuses when the tee colour changed after generate read the design (a concurrent PATCH), and approve refuses a job whose ink does not match the design's tee, so a version can never pair one tee with the other ink.
- **Copy chain.** Approve copies the tee colour into the version; the order snapshot copies it from the version. The approved-version DTO shows it (`null` before C8).

**PR 2 review fixes:**

- **A white tee is not on sale until E7.** Every tee variant on sale is black, so add-to-cart refuses a white-tee design (`422`, before the cart is touched) and the sale rule used by `cart.validate` and checkout blocks it as `metaldogs.design_mismatch`. E7 maps tee colours to variants and lifts this.
- **Staff see the tee.** The artwork export (admin route and `metaldogs:order-artwork`) shows `tee_colour` and `ink` per line; a pre-C8 snapshot shows black / white. The shopper-facing order line shows nothing new: the variant will carry the colour after E7.
- **One ink rule.** `InkForStoredTee` is used by approve, the idempotent replay and the export.
- **Exact values.** No trimming (`" black "` is `unknown`). PATCH `"tee_colour": null` is `422` `missing`, and nothing in that PATCH is applied. Create still reads `null` as not chosen.
- **Colour back discards the preview.** Black → white → black is `draft`; the old artwork is not restored (one more generation). Restoring would mean keeping one artwork per colour.
- **Blank black prompt, same rule in SQL and Go.** The SQL yes/no trims every character `unicode.IsSpace` reports, so a prompt of only newlines or Unicode spaces offers no white tee, as the worker would refuse it.
- **Tests:** a `design_versions` column test from `information_schema` (every column but `production_*` frozen, like the snapshot one); the worker draws with the job's ink when the design's tee changed behind the guard; a tee change during `BeginGenerating` is `409`; colour back; the export tee and ink.
- **Fixture fix (not C8):** the checkout snapshot fixture's design expired 30 days after its fixed date (2026-11-22), which broke the DSN suite on 2026-12-22. Its expiry now follows the real clock.
- **Local media** (`public/media/`) is in the product `.gitignore` block.

**PR 2 second review:**

- **White hidden until E7.** `plugins.metaldogs.white_tee_enabled` (default off) controls the template catalog: off, `tee_colours` is `["black"]` and create, PATCH and generate refuse white as `disabled` (third review; `unavailable` stays for a template without a black-ink prompt), so nobody spends generations on a tee they cannot buy. Turn it on locally for G6. The cart refusal stays as a second guard for a design made while it was on.
- **One code for the white-tee refusal.** Add-to-cart is `409` `design_mismatch`; the checkout step's `details.lines` code is `design_mismatch` under the usual `Design no longer available`; `cart.validate` is `metaldogs.design_mismatch`. E7 keeps these codes.
- **`ink` in the export is derived** from the snapshot's tee colour (documented); an unknown stored value now fails instead of showing `""`, in approve, generate and the export.
- **The space list is ASCII escapes** (`U&'\0009…'`) in the query text, so logs and `pg_stat_statements` stay readable; a test still ties it to `unicode.IsSpace`. Not a bind parameter: the fragment sits in several queries with different placeholder numbering.
- **The frozen-column test** names the four production columns exactly.
- **Fixed test dates:** only design expiry (30 days) and attached-source retention (7 days) compare with the clock. Fixtures dated after 2026-11-22 can still cross a window in the coming weeks; checked by hand, the one in the prepare-production test does not assert on it. Making fixture dates follow the clock is a separate ticket.

**PR 2 third review:**

- **`disabled` reason.** With the setting off, a white tee is refused as `invalid_tee_colour`/`disabled`, so a client or support can tell "not on sale until E7" from "this template cannot do white" (`unavailable`).
- **Docs:** the setting's accepted values (true/yes/1, false/no/0/empty, any case); turning it off strands white drafts until they PATCH to black (local-development runbook, API docs); the worker reads templates without the setting on purpose; the key is product-only, so it is not in `configs/config.example.yaml`.
- **Template tests:** the white-tee fix is folded into the commit that turned the setting off, so every commit passes; `tee_colours` has its own HTTP test with the setting off and on, and the legacy test turns the setting on so it checks the missing black prompt.
- **Not changed:** the `U&'…'` space list still needs `standard_conforming_strings` on (the Postgres default since 9.1, documented next to it); the error names differ by surface as the prefix rule says.

**Records before C8:** null tee colour reads as black, null ink as white. A design saved before C8 without a tee colour or a `bottom_title`, or with a letter the narrower charset now refuses, cannot generate until it is patched. No default is invented (closes the CR-47 follow-up).

**Owner may edit:** the starter word list (`plugins/metaldogs/domain/blocked_words.txt`) is a builder draft and short; adding more forms is the owner's call.

**After pulling:** load and publish the `c8-v1` versions of the five templates (`metaldogs:templates load -file …`, then `publish -slug …`). Until then, generation uses the new prompt wording under the `g2b-v1` label.

## Verification results

| Item | Result |
| --- | --- |
| Local flow | 2026-12-22, local DB, fake provider, `head-front-blackmetal` v3 (`c8-v1`) published. Create with `"red"` → `422 invalid_tee_colour/unknown`. Create without a tee → `201`, `tee_colour: null`; generate → `422 invalid_tee_colour/missing`. Create black → generate `202` → `preview_ready`. PATCH white → `200`, `draft`; same `Idempotency-Key` → `409 conflict` with the first job id; new key → `202` → `preview_ready`. Approve → `200`, version `tee_colour: white`; PATCH after approve → `409 invalid_transition`. In the DB: attempt 1 `ink = white`, attempt 2 `ink = black`, version and design `white` |
| Template DTO | All five published templates list `tee_colours: ["black","white"]` |
| Ink quality on a real provider | Not checked (paid; G1/G6). The fake provider shows the right prompt is picked, not that the black-ink artwork works |
| Check list | `scripts/ci/unit.sh`, ImportBoundary, DSN suite, deviation check (14 paths), product-docs links, docs-policy: exit 0 |

## Tests added

- Domain: text normalisation, option matching, custom title rules and reasons; blocked words (case, accents, `ŀ`, stroke letters, phrases, not substrings); charset lookalikes and the fold sweep; `InkFor`, `EffectiveTeeColour` / `EffectiveInk`; `ApplyTeeColour` from each status; `InputMatches` with ink (`""` vs white match, `""` vs black no); version and snapshot carry the tee colour and refuse an unknown one.
- Ports: `tee_colours` for a legacy row, a G2b row and a blank black prompt.
- Application: create and PATCH with each tee reason; PATCH from `preview_ready` goes to `draft`; approved PATCH is `invalid_transition`; generate refuses a missing tee before the limit and an unavailable one; the job records black ink for a white tee; same key after a tee change conflicts (replay and insert race); a pre-C8 job replays for black, not white; approve and clone keep the tee colour; the worker picks the prompt from the job's ink; text re-check at generate, replay ignores new rules, fixed keys pass, `template_unavailable`.
- HTTP: `invalid_tee_colour` bodies on create and generate; design DTO `tee_colour` value and `null`; version DTO; template `tee_colours`; `invalid_texts` bodies; bottom-title options.
- Postgres (DSN): `tee_colour` / `ink` round trips, NULL reads as `""`, `UpdateEditable` saves a change, CHECK refuses `'red'`, the triggers refuse a change to a valid value, `tee_colours` from the SQL yes/no.
- Plugin: config words reach both services through `Init`; the mounted create route refuses a config-only word; the shipped templates validate under the narrower charset.
