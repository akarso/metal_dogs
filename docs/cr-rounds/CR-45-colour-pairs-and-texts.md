# CR-45: Colour pairs and design texts (planning)

- Status: document only; no slice closed
- Closed: 2026-12-22
- Slices: none closed. New slices `G2b`, `G6`, `C8`, `E7`
- Milestone progress: M2 gains `G2b`, `G6`, `C8`; M3 gains `E7`

## What shipped

Product decision from the owner on 2026-12-22, recorded as [ADR-0010](../adr/0010-tee-colour-pairs-and-design-texts.md) (Proposed):

- Two colour pairs: black tee with white artwork, white tee with black artwork. Artwork is one ink on a transparent PNG. No background or panel.
- Artwork is generated per ink colour. One image is never recoloured into the other pair.
- The dog's name goes at the top. The bottom title is a predefined title or the customer's own text (default up to 30 characters, blocked-words check).

`docs/PROJECT_DESCRIPTION.md` product assumptions and the standard user path follow that decision. `docs/ROADMAP.md` adds G2b (template format), G6 (per-ink generation, validation, mockups), C8 (design colour pair and bottom title), and E7 (tee colour variants), with their graph edges. It also updates G1 (both inks in the exit gate), G4, S2, S4, S5, E2 (`design_mismatch` emitted from E7), P0 (both pairs), O4, and the risks table.

## Verification results

| Item | Result |
| --- | --- |
| `bash .github/scripts/check-product-docs-links.sh` | Exit 0 on 2026-12-22 |
| `SHOPANDA_PLATFORM=1 bash scripts/ci/docs-policy.sh` | Exit 0 on 2026-12-22 |

## Tests added

None. Docs only.

## Flags / migrations / rollback

None. Reverting the documents restores the black-only plan.

## Documentation updated

- [x] `docs/ROADMAP.md`: new slices, graph, milestones, updated cards, risks.
- [x] ADR-0010 added; `docs/adr/README.md` row; ADR-0009 index row notes the replacement at E7. The ADR-0009 text is unchanged (Accepted).
- [x] `docs/PROJECT_DESCRIPTION.md` product assumptions and user path.
- [ ] Architecture diagrams, API contract, runbooks, READMEs, `AGENTS.md`: not touched. They change when the slices land.
- [x] Index row in this file's parent README.

## Follow-ups

- G2b decides whether predefined titles live per template or per genre.
- G1 operator runs evaluate both inks.
- P0 asks providers for the price of both pairs.
