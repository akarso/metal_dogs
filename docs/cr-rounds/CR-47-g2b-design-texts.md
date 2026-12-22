# CR-47: G2b design texts and per-ink prompts

- Closed: 2026-12-22
- Slices: G2b
- Milestone progress: M2 → C1, C2, C3, C4, G3, S1 and G2b done; C5 and G4 partial; C8, S2, S3, S4, G6, O1 open

## What shipped

One PR, no migration (both fields live in jsonb columns), nothing visible to customers yet ([ADR-0010](../adr/0010-tee-colour-pairs-and-design-texts.md)):

- **Per-ink prompts.** `prompt_instructions` has `white` (white artwork for the black tee) and `black` (black artwork for the white tee), both required, plus `prompt_version`. The old single `text` is refused on load ("use white and black"). A stored row that still has it reads as the white prompt, so it keeps generating.
- **Typed design texts.** Each editable field has a `role`; there is exactly one `top_name` (key `dog_name`, no options) and exactly one `bottom_title` (key `bottom_title`). A bottom title has `max_length` 1–40 (default 30), the charset, up to 12 `options` and `allow_custom`; without `allow_custom` it needs an option. Options are trimmed on load and must be non-empty, unique, within `max_length` and the charset. Roles, options, `allow_custom` and both prompts are part of the content hash; option order is too.
- **Publish re-validates the stored row.** A pre-G2b draft or retired version is refused with `cannot be published: … (reload the template file)`. Already published rows are untouched until republished.
- **Until C8:** generation uses the white prompt; the design API accepts only `dog_name` (a `bottom_title` key is `invalid_texts`); the public DTO lists only `dog_name`.
- **Eval:** `-ink white|black` (default white); `report.json` records `ink`.
- **Content:** the five spike templates have their white prompt unchanged, a new black prompt (black ink on a transparent background, no panel), `prompt_version: g2b-v1`, and four Polish titles each with `allow_custom: true`. The black prompts and the titles are builder drafts: **owner may edit** them. `latin_polish` has no punctuation, so the titles have none.

**Decided by the owner (2026-12-22):** predefined titles live on each template; every template has a bottom title.

## Verification results

| Item | Result |
| --- | --- |
| Five templates validate | `metaldogs:templates validate` ok for all five |
| Local rollout | 2026-12-22, local DB with the five at v1 published: `load` created v2 drafts, `publish` published v2 for all five; `publish -slug short-name-punk -version 1` refused with `prompt_instructions.text is the old format; use white and black (reload the template file)` |
| Eval | `metaldogs:eval -provider fake -ink black` wrote 1 ok, report `"ink": "black"`; `-ink red` exits with `unknown ink "red"` |
| Black prompts on a real provider | Not checked (paid; G1/G6) |
| Check list | `scripts/ci/unit.sh`, ImportBoundary, DSN suite, deviation check (14 paths), product-docs links, docs-policy: exit 0 |

## Tests added

- Domain: per-ink prompt rules, legacy `text` refused, role table (missing, unknown, two of a kind, wrong key, options on `top_name`), bottom-title bounds and option rules, trimming and the default `max_length` in `ToTemplate`, hash changes with inks, roles, options and their order, `ForInk` (legacy row is white, black needs its own prompt).
- Generation: request uses the white prompt; a legacy row's prompt; black-only template errors.
- Catalog: publishing a stored pre-G2b draft is refused and the row stays draft.
- Design service: `dog_name` alone passes on a G2b template; `bottom_title` is `invalid_texts`.
- HTTP: the public DTO hides `bottom_title`, its options and both prompts.
- Postgres (DSN): inks, roles, options and `allow_custom` round-trip; a legacy JSON row reads back as white.
- Eval: `PromptForInk`, `Run` with default, white, black and an unknown ink; `-ink` flag default.

## Flags / migrations / rollback

- No flag, no migration.
- After deploy, `load` and `publish` each template again (runbook).
- Rollback: once G2b rows are published, reverting the code alone breaks the site. The old code finds no prompt in a G2b row (generation fails with `empty prompt`) and requires `bottom_title` on design create, which its DTO does not show. To go back: revert the PR, then `publish -slug <slug> -version <pre-G2b version>` for every slug (the old publish does not re-validate). Designs already pinned to a G2b version will not generate until the change is rolled forward again. While this change is deployed, a pre-G2b version cannot be published.

## Documentation updated (checklist pasted)

- [x] `docs/ROADMAP.md`: G2b done; open question resolved (per template); safe delivery rewritten to what shipped.
- [x] Architecture: `architecture/domain-model.md` (prompts, text roles); `architecture/api.md` (DTO unchanged until C8). No new flow.
- [x] ADRs: none new; ADR-0010 is implemented as written for this slice.
- [x] Runbooks: template publishing (G2b rollout, publish refusal, `-ink`).
- [x] READMEs: `plugins/metaldogs/templates/README.md` (format, titles are drafts); `plugins/metaldogs/README.md` (eval `-ink`).
- [x] Tests: listed above.
- [x] Safe delivery: above.
- [x] Privacy/cost review: prompts stay server-only and are not in any DTO; no personal data; no paid call.
- [x] Round record written and linked from the log.

## Follow-ups filed

- C8: take the ink from the design, accept `bottom_title` (options or custom text, blocked-words list), return the options in the template DTO.
- G6: check the black prompts on the real provider; they were never run on one.
- C8: designs created before C8 have no `bottom_title`; decide a default (for example the first option) or exempt them, so a later text change or render does not fail.
