# G6 · Per-ink generation, validation, and mockups Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Generated artwork is checked against the design's ink (white or black on full transparency), the fake provider draws in that ink, and the mockup puts the artwork on the matching tee.

**Architecture:** The ink already travels design → job (`job.Ink`, C8). G6 passes it on to the provider request (`GenerationRequest.Ink`), into validation (`validate.Validate(png, cfg, ink)`), and into the mockup base choice (`mockup.BasePNGFor(ink)`). One PR, branch `feature/g6-per-ink-generation`, round record CR-49.

**Tech Stack:** Go plugin `plugins/metaldogs`, stdlib `image`/`image/png`; no new dependency, no migration, no new flag.

**Spec:** `docs/ROADMAP.md` §G6 and [ADR-0010](../../adr/0010-tee-colour-pairs-and-design-texts.md) decisions 2–3. No separate design doc: the decisions below are this slice's spec, written for review with the plan.

## Decisions (review these first)

1. **`ink_mismatch` rule.** Pixels with 8-bit alpha ≥ `AlphaChromaFloor` (16) are "ink pixels". On un-premultiplied 8-bit RGB, a white-ink pixel is on-ink when `min(r,g,b) ≥ 255 − InkTolerance`; a black-ink pixel when `max(r,g,b) ≤ InkTolerance`. `InkTolerance = 64`. The check fails when more than `InkMismatchMaxFraction = 0.01` of ink pixels are off-ink. The tolerance and fraction allow for model noise; they are constants, not config, and G1 calibrates them on real output.
2. **`no_transparency` is a hard failure.** Same rule as G3 (no pixel with alpha < 0xffff), moved from `Warnings` to `Codes` (ADR-0010 decision 2).
3. **Blank check on the composite.** Single-ink art has one colour, so the G3 RGB rule (≤4 colours and low variance) would fail every good image. G6 composites the artwork over the tee colour (black tee for white ink, white tee for black ink) and runs the same thresholds (`BlankMaxUniqueColors = 4`, `BlankVarianceFloor = 80`) over every canvas pixel. Fully transparent and solid-fill images are uniform and fail; a silhouette passes.
4. **Unknown ink fails closed** in `Validate` with `ink_mismatch`. Callers pass `domain.EffectiveInk(job.Ink)` (null ink before C8 = white).
5. **Fake provider:** transparent background; deterministic pattern of ink-colour pixels (`#ffffff` or `#000000`), some at alpha 200 for antialiasing. Ink is part of the request digest.
6. **Mockup:** a second embedded placeholder `testdata/white-tee.png` (80×100, same print area; the black placeholder's RGB inverted, alpha kept). White ink → black tee, black ink → white tee. G4 stays **partial** (both bases are placeholders).
7. **Order of `Codes`** (the first is the job's `terminal_reason` detail): `dimensions_mismatch`, `not_monochrome`, `no_transparency`, `ink_mismatch`, `blank_or_low_detail`.

## Global Constraints

- Plugin production code imports only `pkg/*`, its own subpackages, stdlib and external modules (`go test ./plugins/ -run ImportBoundary -count=1`).
- Ink values `white`, `black` (`domain.InkWhite`, `domain.InkBlack`); never recolour generated artwork to make the other pair (ADR-0010 decision 3).
- Logs: no image bytes, prompt text, or URLs (unchanged).
- Commits end with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`; subject `typ(zakres): [G6] …`. PR text in Polish per the user's template.
- Check list before the PR (repo root): `bash scripts/ci/unit.sh` (without `SHOPANDA_TEST_DSN`); `go test ./plugins/ -run ImportBoundary -count=1`; DSN suite `SHOPANDA_TEST_DSN=… go test ./plugins/metaldogs/... -count=1 -p 1`; `bash .github/scripts/check-upstream-deviations.sh`; `bash .github/scripts/check-product-docs-links.sh`; `SHOPANDA_PLATFORM=1 bash scripts/ci/docs-policy.sh`.

## Review Focus

- A white-ink artwork with an opaque black background (the model ignored "transparent"): fails `no_transparency` and `ink_mismatch`, never passes. Test in Task 1.
- A black-ink job whose image came back white (wrong prompt or model swap): fails `ink_mismatch`. Test in Task 1.
- A job written before C8 (ink null) still validates and mocks up as white ink on the black tee. Test in Task 2.
- Antialiased edges (ink colour at low alpha, and a few grey pixels under 1%) pass. Test in Task 1.
- A crash after the artwork is stored resumes on the `finishAlreadyStored` path and still picks the base by the job's ink, not a default. Test in Task 2.

---

### Task 1: Per-ink fake and validation (one task: either half alone breaks the worker tests)

The new single-colour fake fails the G3 RGB blank rule, and the old grey fake fails the new ink check, so both land in one commit.

#### Part A: ink on the request and a per-ink fake

**Files:**
- Modify: `plugins/metaldogs/generation/provider.go` (`GenerationRequest`), `generation/digest.go`, `generation/fake.go`
- Modify: `plugins/metaldogs/application/generate_worker.go` (`buildGenerationRequest` sets `Ink`), `generation/eval/run.go` (sets `Ink` on the request)
- Test: `plugins/metaldogs/generation/fake_test.go`

**Interfaces:**
- Produces: `GenerationRequest.Ink string` (`domain.InkWhite` / `domain.InkBlack`; empty treated as white by the fake). `requestDigest` includes it.

- [ ] **Step 1: Write the failing tests** in `fake_test.go`:
  - `TestFake_DrawsInkOnTransparency`: for ink `white` and `black`, 32×32: every pixel with alpha ≥ 16 has RGB exactly the ink (`255,255,255` / `0,0,0`); at least one pixel has alpha 0; at least one has alpha 255.
  - `TestFake_InkChangesOutput`: same request with ink `white` vs `black` → different `ProviderReqID` and different `ImagePNG`.
  - Keep `TestFake_HasAlpha_MatchesFinalBytes` and the determinism and seed tests passing.
- [ ] **Step 2: Run** `go test ./plugins/metaldogs/generation/ -run TestFake -count=1` → FAIL (no `Ink` field).
- [ ] **Step 3: Implement the fake.** Add `Ink` to `GenerationRequest` (doc comment: which ink the prompt asks for, C8/G6). Add it to `requestDigest` after `BottomTitle`. `renderFakePNG`: transparent canvas; ink pixel where `(digest[0] + x*7 + y*11 + digest[(x+y)%len(digest)]) % 3 == 0`, alpha 200 where also `(x+y)%7 == 0`, else 255; drop the grey border. Worker and eval pass the ink they already resolve.
- [ ] **Step 4: Run** `go test ./plugins/metaldogs/generation/ -run TestFake -count=1` → PASS (worker tests may fail until Part B).

#### Part B: per-ink validation

**Files:**
- Modify: `plugins/metaldogs/generation/validate/validate.go`
- Modify callers: `application/generate_worker.go:156` (`validate.Validate(result.ImagePNG, tpl.OutputConfig, domain.EffectiveInk(job.Ink))`), `generation/eval/run.go:218` (the eval ink)
- Test: `plugins/metaldogs/generation/validate/validate_test.go`; fix stub images in `application/*_test.go` and `generation/eval/run_test.go` that are not single-ink

**Interfaces:**
- Consumes: `GenerationRequest.Ink` (Part A) only via callers.
- Produces: `func Validate(pngBytes []byte, cfg domain.OutputConfig, ink string) Result`; `const CodeInkMismatch = "ink_mismatch"`; `const InkTolerance = 64`; `const InkMismatchMaxFraction = 0.01`. `Result.Warnings` stays in the type (no producer now; the eval report keeps the field).

- [ ] **Step 5: Write the failing tests** (replace the grey `detailedMono` fixtures with an `inkArt(w, h, ink, alphaEdges bool)` helper: transparent background, an ink-coloured shape covering about a third of the canvas):
  - `TestValidate_WhiteAndBlackInkPass`: both inks, 32×32, `Monochrome: true` → `StatusPass`, no codes.
  - `TestValidate_NoTransparency_HardFail`: an opaque image of ink-coloured shape on ink-free opaque background → `Failed()`, `Codes` contains `no_transparency`.
  - `TestValidate_OpaqueBlackBackgroundWhiteInk`: white shape on opaque `#000` → codes contain `no_transparency` and `ink_mismatch`.
  - `TestValidate_WrongInk`: white art validated as `black` → `ink_mismatch`; black art as `white` → `ink_mismatch`.
  - `TestValidate_InkFractionBoundary`: 32×32 white art with off-ink grey pixels at 1% of ink pixels → pass; at 1% + 1 pixel → `ink_mismatch`.
  - `TestValidate_LowAlphaEdgesIgnored`: grey pixels at alpha 15 → pass (below `AlphaChromaFloor`).
  - `TestValidate_UnknownInkFailsClosed`: ink `"red"` → `ink_mismatch`.
  - Blank: `TestValidate_FullyTransparent_Blank` and a solid-ink 16×16 fill → `blank_or_low_detail`; `TestValidate_TransparentSilhouette_PassesBlank` with one solid ink square → pass.
  - Keep the decode, oversize, dimensions, unset-canvas and `not_monochrome` tests, passing `domain.InkWhite`.
- [ ] **Step 6: Run** `go test ./plugins/metaldogs/generation/validate/ -count=1` → FAIL (signature).
- [ ] **Step 7: Implement** per Decisions 1–4 and 7: the ink check and the composite blank check in the existing pixel loop (composite channel = `a·ink + (1−a)·tee` on 8-bit, tee = `0` for white ink, `255` for black ink).
- [ ] **Step 8: Run** `go test ./plugins/metaldogs/... -count=1` (no DSN) → PASS; fix any test stub that returns a grey or opaque image by using `generation.Fake()` output or a single-ink image.
- [ ] **Step 9: Commit** `feat(customizer): [G6] The fake draws the job's ink; validation checks the job's ink; no transparency is a hard failure.`

### Task 2: Mockup on the matching tee

**Files:**
- Create: `plugins/metaldogs/generation/mockup/testdata/white-tee.png` (from `black-tee.png`: RGB → `255 − v`, alpha kept; 80×100)
- Modify: `plugins/metaldogs/generation/mockup/compose.go`, `application/generate_worker.go:272-273` (`buildMockupAsset` takes the ink; both callers, lines 212 and 402, pass `domain.EffectiveInk(job.Ink)`)
- Test: `generation/mockup/compose_test.go`, `application/generate_worker_test.go` (or the existing worker mockup test file)

**Interfaces:**
- Produces: `func BasePNGFor(ink string) ([]byte, error)` (white → black-tee bytes, black → white-tee bytes, other → error); `DefaultPrintArea()` unchanged and valid for both bases.

- [ ] **Step 1: Write the failing tests:**
  - `TestBasePNGFor`: white ink → pixel (40,15) RGB 18; black ink → pixel (40,15) RGB 237; both 80×100; `"red"` → error.
  - Worker `TestGenerateWorker_MockupFollowsInk`: a black-ink job's stored mockup has pixel (40,15) with luminance > 200; a white-ink job's < 50; a job with null ink → < 50.
  - Worker `TestGenerateWorker_ResumeMockupFollowsInk`: the `finishAlreadyStored` path (artwork stored, no mockup) for a black-ink job → light base.
- [ ] **Step 2: Run** `go test ./plugins/metaldogs/generation/mockup/ ./plugins/metaldogs/application/ -run 'BasePNGFor|MockupFollowsInk' -count=1` → FAIL.
- [ ] **Step 3: Implement** `BasePNGFor` with a second `//go:embed`; an unknown ink from `buildMockupAsset` is a permanent compose failure (same path as a compose error today).
- [ ] **Step 4: Run** `go test ./plugins/metaldogs/... -count=1` and the DSN suite → PASS.
- [ ] **Step 5: Commit** `feat(customizer): [G6] The mockup uses the tee that matches the ink.`

### Task 3: Docs and round record

**Files:**
- Modify: `docs/architecture/flows/generation-pipeline.md` (validation-code table: `no_transparency` error, new `ink_mismatch`, blank on composite; Compose row: base per ink), `docs/architecture/api.md` (GET generation-jobs: `terminal_reason` may carry `no_transparency` / `ink_mismatch`), `docs/ROADMAP.md` (G6 **DONE** (CR-49); G4 note "white-tee placeholder added"), `docs/adr/0010-tee-colour-pairs-and-design-texts.md` (Compliance: G6 tests done), `docs/runbooks/generation-job-stuck-or-failed.md` (`ink_mismatch` / `no_transparency` clustered on one template → prompt regression), `plugins/metaldogs/README.md` (generation section)
- Create: `docs/cr-rounds/CR-49-g6-per-ink-generation.md` (round record structure from `docs/cr-rounds/README.md`), row in the CR table

- [ ] **Step 1:** Write the docs; the CR record lists Decisions 1–7, the tests added, "no flag, no migration; rollback = revert", and the follow-up "G1 calibrates `InkTolerance` / `InkMismatchMaxFraction` on real output".
- [ ] **Step 2: Run** the full check list from Global Constraints → all pass.
- [ ] **Step 3: Commit** `docs(customizer): [G6] Per-ink validation and mockups documented; CR-49.`
- [ ] **Step 4:** Push and open the PR against `main` (Polish description, `Zadanie: G6`).
