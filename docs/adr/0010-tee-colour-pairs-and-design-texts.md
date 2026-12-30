# ADR-0010: Two tee colour pairs, artwork generated per ink colour, and two design texts

- **Status:** Accepted (`G2b`, `G6`, `C8` and `E7` closed; E7 [CR-54](../cr-rounds/CR-54-e7-tee-colour-variants.md), 2026-12-30)
- **Date:** 2026-12-22
- **Deciders:** product owner
- **Related slices:** `G1`, `G2b`, `G5`, `G6`, `C8`, `S2`, `S4`, `S5`, `E7`, `P0`, `O4`
- **Related ADRs:** [ADR-0005](0005-immutable-order-design-snapshot.md), [ADR-0008](0008-image-generation-provider.md), [ADR-0009](0009-pod-provider-and-catalog-modelling.md)

## Context

The first project description assumed black tees only, with monochrome artwork. The product owner changed that on 2026-12-22. Customers pick the colour by their dog's coat and by taste. A dark dog can read better as black ink on a white tee.

Every design is one ink colour on a transparent PNG. No background or panel is printed.

Recolouring one generated image does not give the other colour. If black ink with shading is turned white, shadows become highlights and dark eyes turn white, like a photo negative.

The design also gets a second text. Today a template has one editable field, `dog_name` (max 12, `latin_polish`), and fixed texts. The owner wants the dog's name at the top of the artwork and a title at the bottom. The customer picks the title from predefined witty titles or writes their own ("Inne", about 30 characters).

## Decision

1. **Two colour pairs only:** black tee with white artwork, and white tee with black artwork. No other tee colours. No other ink colours. No mixed inks.
2. **The artwork is one ink colour on full transparency.** Pixels are the ink colour or transparent; antialiased edges vary alpha only. No background, panel, or border is printed. Validation enforces this for the chosen ink: transparency becomes a hard requirement, no longer a warning.
3. **Generate per ink colour; never invert.** The prompt and the reference for a design are chosen by ink colour. One image is never recoloured to make the other pair. Changing the pair means generating again, within the attempt budget.
4. **The pair is chosen on the design before the first generation**, stored on the design, and frozen in `DesignVersion` at approval and in `OrderDesignSnapshot` at order. A design is for one pair.
5. **Catalog:** tee colour is a second variant attribute on the one tee product (colour × size). This keeps ADR-0009 decision 1, one product per garment type. The black-only, size-only variants of the E1 seed are replaced in `E7`. The SKU scheme (decided in `E7`) is `<parent_sku>-<BLK|WHT>-<size>`, for example `MDOGS-TEE-WHT-M`; the plugin reads the tee colour from the SKU, because the catalog port returns no variant attributes. The SKU is the only source of a variant's colour (`domain.VariantTeeColour`); the `tee_colour` attribute is display only. Anything that offers, filters or sells a variant by colour uses the SKU rule. Fulfilment takes the colour from the order snapshot, not from the variant. A cart line is valid only when the variant's tee colour matches the design's pair (`metaldogs.design_mismatch`).
6. **Two design texts.** The dog's name goes at the top of the artwork. A bottom title is either one of the template's predefined titles or the customer's own text: at most 30 characters by default (template `max_length`), the template's charset, and a blocked-words check on the server. The AI draws both texts, so both go into the prompt. Placement is part of the template's prompt, not a separate render layer.

## Alternatives considered

| Alternative | Why not (or: when it would win) |
| --- | --- |
| Black tee only (the earlier assumption) | The owner wants the choice for dark dogs and for taste |
| Generate once, recolour for the other pair | Shading inverts into a photo negative. It would win only for pure line art with no shading |
| Artwork on a printed white or black panel | The owner rules out any visible background. A panel also costs more ink and looks like a sticker |
| Tee colour as a separate product per colour | ADR-0009 keeps one product per garment type. Two products would split the price and the stock rules for no gain |
| Free text only for the bottom title | Most customers want a ready title, and predefined titles are safe to print. Free text stays as "Inne" |

## Consequences

- Positive: customers can match the shirt to the dog. The transparent single-ink file is what a POD provider needs anyway.
- Negative: generation quality has to pass for both inks (G1 evaluates both). Template authors write the prompt for each ink. Mitigation: both inks share one template, so pose, texts, and print area are written once.
- Negative: white ink on a black tee usually needs an underbase in DTG, which costs more than black on white. P0 records the price of both pairs.
- Negative: customer text is printed. The blocked-words check is the minimum. O4 adds abuse limits and review.
- Later: a new tee colour is a new ADR, not a config change.

## Compliance

- `G3`/`G6` validation tests (done, [CR-49](../cr-rounds/CR-49-g6-per-ink-generation.md)): a non-transparent background fails `no_transparency`, ink that does not match the job's ink fails `ink_mismatch`, and the mockup uses the tee of the pair.
- `E7` tests (done, [CR-54](../cr-rounds/CR-54-e7-tee-colour-variants.md)): adding to the cart a variant whose tee colour differs from the design's pair is refused (`metaldogs.design_mismatch`), and checkout re-checks it.
- `C8` tests (done, [CR-48](../cr-rounds/CR-48-c8-colour-pair-bottom-title.md)): a design without a pair cannot be generated (`invalid_tee_colour`/`missing`). A white tee on a template without a black prompt is refused at create, patch and generate (`unavailable`). The pair cannot change after approval, and the version and snapshot columns are frozen by trigger. The job records the ink and its idempotency check compares it. A custom title over `max_length`, outside the charset, or with a blocked word is refused. Placement words come from the adapter, not the template (decision 6 holds in substance: the model draws both texts).
- Review: no code recolours a generated image to produce the other pair.
