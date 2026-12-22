# C8 · Design colour pair and bottom title — design

- Date: 2026-12-22
- Slice: C8 (docs/ROADMAP.md, track C). Follows G2b (CR-47). Decisions: [ADR-0010](../../adr/0010-tee-colour-pairs-and-design-texts.md).
- Status: approved approach (owner: blocked words option B, "go ahead"); this document is the written design.

## Intent

A customer's design must say which tee it is for and what the bottom title says, before anything is generated. The owner wants two products, not one artwork recoloured: a black tee with white artwork, or a white tee with black artwork, each drawn from its own prompt (ADR-0010). The bottom title is printed on the shirt, so the shop must accept only titles that it would be happy to print.

C8 is the server half. S2 (the form) builds on it; G6 checks the output per ink and adds the white-tee mockup; E7 maps the tee colour to catalog variants.

## Goals

1. A design has `tee_colour`: `black` (white ink) or `white` (black ink).
   - Optional at create; **required before the first generate** (generate without it is `422`).
   - Can change only while texts can (`draft`, `generation_failed`, `preview_ready`). A change in `preview_ready` or `generation_failed` returns the design to `draft`, exactly like a text change; generating again counts against the C7 budget as usual.
   - Frozen in `DesignVersion` at approval; copied into `OrderDesignSnapshot` at order creation.
2. A design has a `bottom_title` text (key `bottom_title` in `texts`, next to `dog_name`).
   - It is either one of the template's options or, when the template has `allow_custom`, the customer's own text.
   - Checked on the server: `max_length`, the template's charset, and the blocked-words list.
   - Required like every editable text: create and patch send the full text set, as today, so a create with only `dog_name` on a G2b template becomes `422 missing`. PR 1 updates every caller and fixture that creates a design (tests, eval does not create designs).
3. The tee colour is available only when the template has the prompt for that ink. `black` needs the white prompt (every template has it); `white` needs the black prompt (templates published before G2b lack it). Unavailable colour → `422` at create and patch, never a job that fails later.
4. Generation uses the design's ink: `ForInk(InkFor(tee_colour))`. Both texts go into the image request (`DogName`, new `BottomTitle`), and into the request fingerprint. **Placement words come from the adapter, not the template files** (builder call): today the OpenAI adapter appends `Dog name to render exactly: "…"`; C8 replaces that with one sentence that says where each text goes, e.g. `Render the dog's name exactly as "…" at the top and the title exactly as "…" at the bottom.` The template prompts keep the style and stay unchanged, so no reload, no `prompt_version` bump and no placeholder syntax. ADR-0010 decision 6 still holds in substance: the model draws both texts from the prompt, with no separate render layer. A template that needs its own placement wording is a later change to the format.
5. The ink is recorded on the generation job and is part of its input check (`InputMatches`, both call sites in `Generate`: replay and insert race). Same `Idempotency-Key` with another ink is a conflict. Jobs, versions and snapshots written before C8 have no ink / tee colour and **read as white ink / black tee**.
6. Public template DTO: the `bottom_title` field appears with `role`, `options` and `allow_custom`; `dog_name` gains `role`. A new `tee_colours` list says which colours the template offers (`["black","white"]`, or `["black"]` for a pre-G2b row). Prompts stay server-only.
7. Design DTO and the approved-version DTO return `tee_colour` (`null` when unset).
8. Text errors say which field and why: `422 {"error":"invalid_texts","field":"bottom_title","reason":"blocked_word"}`. Tee colour errors: `422 {"error":"invalid_tee_colour","reason":"missing"|"unknown"|"unavailable"}`.

## Non-goals

- Output checks per ink (`ink_mismatch`, transparency as a hard failure) and the white-tee mockup base: **G6**. Until G6 a white-tee design previews on the black-tee mockup (black ink on black). Acceptable: the customizer is hidden.
- Catalog variants per tee colour and checking the cart variant against the design: **E7**.
- The form and its live validation: **S2**.
- Abuse limits and human review of custom text: **O4**.
- Translating titles (track I).

## Anti-goals

- A printed word the shop would not print because the check was skipped on one path (create, patch, or a design created before C8 that is generated now).
- A customer waiting for a job that was always going to fail (unavailable ink, missing title).
- Recolouring one artwork into the other pair.

## Rules in detail

### Bottom title value

Normalisation (applied to customer text before any check, and to options when comparing): Unicode NFC, trim, collapse runs of whitespace to one space.

1. If the normalised input equals an option compared case-insensitively (options normalised the same way), the stored value is **the option as written in the template**. Options are exempt from the blocked-words check (the owner wrote them).
2. Otherwise, if `allow_custom` is false → `reason: not_an_option`.
3. Otherwise it is custom text: empty → `missing`; longer than `max_length` runes → `too_long`; outside the charset → `charset`; contains a blocked word → `blocked_word`. The stored value is the normalised text.

### Blocked words (owner chose B)

- A short starter list embedded in the plugin (Polish and English profanities and slurs), in a plain text file, one word per line, so it is easy to read and edit.
- Plus `plugins.metaldogs.blocked_words`: extra words from config, comma-separated. Added to the starter list, never replacing it.
- Matching: whole words. Fold the text and each listed word the same way: NFC, lower case, Polish letters to ASCII (`ą→a`, `ć→c`, `ę→e`, `ł→l`, `ń→n`, `ó→o`, `ś→s`, `ź→z`, `ż→z`); split the text on anything that is not a letter or digit; a word is blocked when it equals a listed word. So listing `kurwa` catches "Kurwa" and "kurwą" (both fold to `kurwa`), but not "kurwy": other inflections that matter are listed as separate lines. Substrings are never matched.
- Applies to custom bottom titles **and to `dog_name`** (also customer text that gets printed). Builder call: the ADR names only the custom title, but a reasonable owner would not print a blocked word as the dog's name either.
- The list itself is never returned in an error or logged; the error says only `blocked_word`.

### Tee colour

- Values `black`, `white`; anything else → `unknown`. `InkFor(black) = white`, `InkFor(white) = black`.
- Availability from the published template: `black` always (white prompt is required); `white` only when the black prompt is non-empty. The published-template port gains the inks it has (no prompt text leaves the domain).
- Pinned template: the check uses the template version the design is pinned to, as text validation does today.

### Designs created before C8

The customizer is not public, so there are no customer designs to protect. Such designs have no tee colour and no `bottom_title`: generate refuses them (`invalid_tee_colour` / `invalid_texts` `missing`) until the client patches them. No default is invented. (Closes the CR-47 follow-up.)

### Generate checks, in order

Order in `Generate` (builder call):

1. Existing ownership and source checks.
2. **Idempotent replay first, unchanged in place**: a retry with the same key returns its job when `InputMatches` (now also comparing ink). The new checks do not run on replay, so a retry of a job that already exists still gets that job even if the word list or the template changed since. For the comparison, a design without a tee colour and a job without an ink both read as white ink; both call sites use the same `InputMatches`.
3. Existing status check.
4. **New checks**: tee colour set and available; texts valid against the pinned template (the same validation as create/patch, so older designs and changed rules are caught). Errors as above.
5. Existing C7 limit and cooldown checks. Input errors come before `429`: a customer is told what to fix before being told to wait.

## Storage

One expand-only migration (`020`):

- `metaldogs_designs.tee_colour text NULL CHECK (tee_colour IN ('black','white'))`
- `metaldogs_generation_jobs.ink text NULL CHECK (ink IN ('white','black'))`
- `metaldogs_design_versions.tee_colour text NULL CHECK (...)`
- `metaldogs_order_design_snapshots.tee_colour text NULL CHECK (...)` (the append-only trigger already allows only `production_*` updates; insert sets it)

Nulls mean "written before C8" and read as black tee / white ink. Approve copies the design's tee colour into the version; the snapshot copies it from the version. New rows always set it (approve requires a preview, and a preview requires a tee colour).

## Approaches considered

- **A. Column per record + domain rules (chosen).** Tee colour is a first-class design field with its own column, copied explicitly into job (as ink), version and snapshot. Matches ADR-0010 and the roadmap; fulfilment and E7 read a typed field. Costs one migration and touching each copy path.
- **B. Store `tee_colour` as a text key in `texts`.** No migration, and it would ride along into versions, snapshots and the texts digest for free. Rejected: it is not printed text; it would pass through text validation and charset rules, show up in the "texts" anyone reads for production, and fulfilment and E7 would parse a text map for a product attribute.
- **C. One PR vs two.** Chosen: **two PRs** — (1) bottom title: validation, blocked words, field codes, template DTO, prompt text, generate re-check; (2) tee colour: migration, design field, availability, ink prompt, job ink and input check, version and snapshot, DTOs. Each is reviewable alone; (1) has no migration. Docs and CR-48 close with PR 2.

## Safe delivery

- No new flag (builder call). The roadmap mentions a plugin flag, but nothing public calls the design API yet: the page (S1) only lists templates, and S2 is the first caller. A flag would guard a path with no users. Rollback: revert; the migration's nullable columns can stay.
- Existing API callers must now send `bottom_title` at create and patch, and a tee colour before generate. There are no external callers yet; the plugin's own tests are updated.

## Tests (beyond the roadmap list)

- Title: an option in different case or spacing is stored as written; custom text over `max_length`, outside the charset, with a blocked word (also inflected and with Polish letters) → each its own `reason`; a word that only contains a blocked word passes; `allow_custom: false` with custom text → `not_an_option`; config words add to the starter list.
- `dog_name` with a blocked word → `blocked_word`.
- Tee colour: missing at generate, unknown value, `white` on a template without a black prompt (create and patch); change from `preview_ready` returns to `draft`; immutable after approval.
- Generation: request uses the ink's prompt and carries the bottom title; fingerprint changes with the title; job records ink; same key with another ink is a conflict (both call sites); a job row without ink reads as white.
- Version and snapshot carry the tee colour; rows without it read as black.
- DTOs: template shows `bottom_title` options and `tee_colours`, never prompts; design shows `tee_colour`.

## Docs

`architecture/api.md` (DTOs, error bodies), `architecture/domain-model.md` (design, job, version, snapshot fields), ADR-0005 snapshot fields amendment, ADR-0010 compliance, `runbooks/template-publishing.md` if anything changes for authors, `plugins/metaldogs/README.md` (`blocked_words` config), config example, ROADMAP C8 done, CR-48.

## Left to the builder

- The starter word list's exact content (keep it short; owner may edit).
- Names of Go types and functions, file layout inside the plugin.
- Where the blocked-word matcher lives (domain, with the list passed in from the plugin settings).
- The exact English wording of error messages.
