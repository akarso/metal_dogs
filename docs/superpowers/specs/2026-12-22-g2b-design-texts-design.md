# G2b · Design texts and per-ink prompts — short design

- **Status:** Approved by the owner, 2026-12-22.
- **Slice:** `G2b` ([ROADMAP](../../ROADMAP.md), [ADR-0010](../../adr/0010-tee-colour-pairs-and-design-texts.md)).

## Why

The design form (S2) offers a colour pair, the dog's name, and a bottom title chosen from witty titles or typed by the customer. Generation must draw white artwork for the black tee and black artwork for the white tee from separate prompts (ADR-0010: never invert). G2b makes the template format carry both, so C8 (design API) and G6 (per-ink generation) can build on it.

## Decisions (owner)

- Predefined bottom titles live **per template**, not per genre.
- Every design has a bottom title: one of the template's titles, or the customer's own text. "No bottom title" is not an option.

## Format

```yaml
prompt_instructions:
  prompt_version: g2b-v1
  white: >-   # white artwork on transparent, for the black tee
  black: >-   # black artwork on transparent, for the white tee
text_fields:
  editable:
    - { key: dog_name, role: top_name, max_length: 12, allowed_charset: latin_polish }
    - key: bottom_title
      role: bottom_title
      max_length: 30          # default 30 when omitted
      allowed_charset: latin_polish
      allow_custom: true
      options: ["…", "…", "…"]
```

## Rules

- `prompt_instructions.white` and `.black` are both required (trimmed, non-empty); `prompt_version` required. The old single `text` key is refused on load ("use white and black").
- Every editable field has a `role`: `top_name` or `bottom_title`. Exactly one of each. The `top_name` field's key is `dog_name`; the `bottom_title` field's key is `bottom_title`.
- `top_name` takes no `options` and no `allow_custom`.
- `bottom_title`: `max_length` 1–40 (30 when omitted); at most 12 `options`, each trimmed, non-empty, unique, within `max_length` runes and the field's charset (they are printed as written); `allow_custom: false` needs at least one option.
- Options, roles, `allow_custom` and both prompts are part of the content hash, so any change is a new version.
- `publish` re-validates the stored row, so a pre-G2b draft (single prompt, no roles) cannot be published; reload the file. Already-published rows stay published.

## Behaviour until C8 and G6

- Generation uses the white prompt (black tee), as today's prompts already describe. A stored pre-G2b row is read with its single prompt as white.
- The design API is unchanged: it validates only the `top_name` field (`dog_name`), and the public template DTO does not list the `bottom_title` field yet. C8 adds the bottom title to the design (option or custom, blocked words) and the options to the DTO.
- `metaldogs:eval` gains `-ink white|black` (default `white`) so G1 can evaluate both inks.

## Content (builder drafts, owner may edit before publishing)

Five black-ink prompts, and three to five Polish witty titles per template, in the `latin_polish` charset (letters, digits, spaces, hyphens only, so no punctuation).

## Approaches

| Approach | Trade-off |
| --- | --- |
| **Role, options and `allow_custom` on the existing editable fields; per-ink entries in `prompt_instructions`** (chosen) | Fits the existing loader, validation, hash and storage; JSON columns need no migration |
| A separate top-level `design_texts` block | Duplicates `text_fields` and the design-text validation that already reads it |
| Titles shared per genre in their own file | The owner chose per template |

## Non-goals

- Design-side bottom title, tee colour, blocked words (C8). Per-ink generation and reference images (G6). Translating titles (track I).

## Safe delivery

No schema migration (prompt and text fields are JSON). Templates load as drafts; existing published rows are untouched until reloaded and republished.

## Left to the builder

Exact error wording; where the per-ink prompt lookup lives; test fixture shapes.
