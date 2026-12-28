# CR-49: G6 per-ink generation, validation, and mockups

- Closed: 2026-12-23
- Slices: G6
- Milestone progress: M2 → C1, C2, C3, C4, G3, S1, G2b, C8 and G6 done; C5 and G4 partial; S2, S3, S4, O1 open

## What shipped

One PR, no migration, no new flag. The ink already reached the job in C8 (`job.Ink`); G6 uses it in the three places that ignored it ([ADR-0010](../adr/0010-tee-colour-pairs-and-design-texts.md) decisions 2 and 3).

- **Validation checks the job's ink.** `validate.Validate(png, cfg, ink)`. Pixels with 8-bit alpha ≥ 128 (`InkAlphaFloor`) are ink pixels: fainter antialiased edges often carry a dark matte, and counting them would fail thin line art that looks right (final review). A white-ink pixel is on-ink when un-premultiplied `min(r,g,b) ≥ 191`, a black-ink pixel when `max(r,g,b) ≤ 64` (`InkTolerance` 64). More than 1% off-ink (`InkMismatchMaxFraction`) fails `ink_mismatch`; an ink other than `white` / `black` fails too. Jobs from before C8 have no ink and are checked as white.
- **`no_transparency` is a hard failure** (a warning since G3). Same rule: no pixel with alpha below full.
- **Blank is a coverage band.** Single-ink art has one colour, so the G3 rule (≤4 colours and low variance, on the opaque pixels) would reject every good image. Solid pixels (alpha ≥ 128, any colour; `ink_mismatch` checks the colour) must cover 0.3% to 90% of the canvas (`MinInkCoverage`, `MaxInkCoverage`). Below catches a fully transparent image, a 4-pixel speck and faint output with no solid ink; above, a solid or soft-edged flood. Two review rounds shaped it: a uniform-image gate over the composited tee passed the speck (antialiasing adds colour levels) and only caught perfectly flat floods, and a 1% minimum failed thin line art (a 3px ring plus a title stroke on 1024×1024 is about 0.66%), so the gate is gone and the minimum is 0.3%.
- **Colour check floor.** `not_monochrome` counts pixels at alpha ≥ 16 (`MonochromeAlphaFloor`; before G6 any alpha above 0), so a faint colour fringe does not fail art the ink check accepts. Colour at alpha 16 still fails.
- **Order of codes:** `dimensions_mismatch`, `not_monochrome`, `no_transparency`, `ink_mismatch`, `blank_or_low_detail`; the first is the job's `error_code`. `Result.Warnings` stays in the JSON and is always empty.
- **Fake provider per ink.** `GenerationRequest.Ink`; the fake draws white or black on full transparency, some pixels at alpha 200, always at least one solid ink pixel and one clear corner (so a 2×2 canvas passes), and the ink is part of its digest. Fake images and `ProviderReqID`s from before G6 are not comparable with later ones. The OpenAI adapter ignores the field: its prompt is already the ink's.
- **Mockup on the matching tee.** `mockup.BasePNGFor(ink)`: white ink on the black tee, black ink on a new white-tee placeholder (the black one with RGB inverted, alpha kept, same print area). The worker picks it by the job's ink on the fresh path and on the resume path (`finishAlreadyStored`). An unknown ink is a permanent `mockup_compose` failure.

<a id="g1-thresholds"></a>**Customer cost and the G1 gate (decided 2026-12-28):** a failed validation is a terminal `validation_failed` and still uses one of the design's attempts (C7). No refund and no soft switch: the real provider stays off for customers until G1 has calibrated the thresholds (`InkTolerance` 64, `InkMismatchMaxFraction` 1%, `InkAlphaFloor` 128, `MonochromeAlphaFloor` 16, `MinInkCoverage` 0.3%, `MaxInkCoverage` 90%). G1 needs line-art samples (thin rings, text-only designs) as well as dense ones, including at the largest canvas a template allows (the band is a share of the canvas, so the same 3px line covers about 0.66% at 1024² and 0.33% at 2048²): the minimum is strict for line art and loose for faint art.

**Known gaps (G1):** `no_transparency` passes when a single pixel is below full alpha; a minimum transparent share is a G1 decision. A mostly semi-transparent design with at least 0.3% solid ink passes, and line art thinner than the 0.3% minimum fails; whether that prints acceptably is for G1 and the sample (P0). The coverage band does not measure detail: a solid shape covering 0.3% to 90% of the canvas (a plain silhouette) passes, as it did under the G3 rule. An opaque background gets three codes (`no_transparency`, `ink_mismatch`, `blank_or_low_detail`, since its coverage is near 100%); the job's `error_code` is the first, and the others are the same problem, not separate ones.

Not changed: production prepare (G5a) keeps its own `transparency_required` check; no code recolours artwork (ADR-0010 review item).

## Verification results

| Item | Result |
| --- | --- |
| Thresholds on real output | Not checked: no real provider output is stored locally and G1 is paid. Every threshold [listed under the G1 gate](#g1-thresholds) is a guess; real images may fail more often than the fake. G1 calibrates them |
| Fake end to end | Worker tests: both inks generate, validate and mock up on the right tee (pixel at (40,15) outside the print area: 18 on the black tee, 237 on the white) |
| Local flow (`./app dev`) | Not run; covered by the worker tests above |
| Check list | 2026-12-23: `scripts/ci/unit.sh`, ImportBoundary, DSN suite (`plugins/metaldogs/...`, `storefront/`), deviation check (14 paths), product-docs links, docs-policy: exit 0 |

## Tests added

- Validate: a 4-pixel antialiased speck, a faint grey checker with nothing at alpha ≥ 128 (both inks), 119 of 40000 solid pixels, 361 of 400 and a soft-edged flood are blank; 120 of 40000, 360 of 400 and a 3px ring with a title stroke on 1024×1024 pass; a red fringe at alpha 15 passes and colour at alpha 16 fails; the same chroma-60 image passes with `Monochrome` off and fails with it on; both inks pass; opaque black background with white ink fails `no_transparency` and `ink_mismatch` (no warning); wrong ink both ways; 4 of 400 off-ink pass, 5 fail; grey below alpha 128 ignored, and a grey antialias ring at alpha 64 passes; unknown ink fails closed; fully transparent and solid fills of each ink are blank; a solid ink square passes; `not_monochrome` tests moved onto white-ink art.
- Fake: draws exactly the ink on transparency for both inks; the ink changes the output and `ProviderReqID`; every seed on canvases 2×2 to 8×8 passes validation for both inks.
- Mockup: `BasePNGFor` for both inks and an unknown one.
- Worker: the mockup follows the ink for white, black and a pre-C8 job with no ink; the resume path after a failed mockup Put uses the white tee for black ink.

## Flags / migrations / rollback

No flag and no migration. Rollback is a revert: artwork already stored stays valid, and a revert only loosens validation again.

## Documentation updated (checklist pasted)

- [x] `docs/ROADMAP.md`: G6 done; G4 note.
- [x] Architecture: `flows/generation-pipeline.md` stage contracts and validation codes. No new boundary, so no overview or domain-model change.
- [x] API: `architecture/api.md` generation-job failure codes and the mockup tee.
- [x] ADRs: ADR-0010 compliance line for G6 (stays Proposed until E7 closes).
- [x] Runbooks: `generation-job-stuck-or-failed.md` reads `error_code` for `no_transparency` / `ink_mismatch`.
- [x] READMEs: `plugins/metaldogs/README.md` package tree and eval.
- [x] Tests: listed above.
- [x] Safe delivery: plugin flag off by default; fake provider by default.
- [x] Privacy/cost: no new logging; no new provider calls.
- [x] This record, linked from the table.

## Follow-ups filed

- G1: run both inks on real photos, with line-art samples at the largest template canvas, and calibrate every threshold [listed under the G1 gate](#g1-thresholds); record how often real output fails `no_transparency`.
- `TestRun_ValidationFail_MarksSample` needs the fake to fail on a 1×1 canvas; a provider stub returning a known-bad PNG would make it independent of how the fake draws (optional).
- G4: a real web-sized base for each tee.

## Log

- 2026-12-23: plan `docs/superpowers/plans/2026-12-23-g6-per-ink-generation.md`; implemented in one PR.
