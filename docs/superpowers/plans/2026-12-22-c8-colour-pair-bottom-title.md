# C8 · Colour pair and bottom title Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A design carries a checked bottom title and a tee colour; generation uses that ink's prompt and both texts; jobs, versions and snapshots record the ink / tee colour.

**Architecture:** Text rules (normalise, options, custom text, blocked words) live in `domain` and are reused by create, patch and generate. The tee colour is a typed design field with its own columns down the copy chain (design → job ink → version → snapshot). Two PRs: PR 1 bottom title (no migration), PR 2 tee colour (migration `020`) + docs and CR-48.

**Tech Stack:** Go plugin `plugins/metaldogs` (pluginsdk), PostgreSQL, `golang.org/x/text/unicode/norm` (already in `go.mod`; external modules pass the import boundary).

**Spec:** `docs/superpowers/specs/2026-12-22-c8-colour-pair-bottom-title-design.md`

## Global Constraints

- Plugin production code imports only `pkg/*`, its own subpackages, stdlib and external modules (`go test ./plugins/ -run ImportBoundary`).
- Tee colour values `black`, `white`; ink values `white`, `black`; `InkFor(black)=white`, `InkFor(white)=black`. Null / empty in stored rows reads as black tee / white ink.
- Normalisation of customer text: Unicode NFC, trim, collapse whitespace runs to one space.
- Blocked words: whole words after folding (NFC, lower case, `ą→a ć→c ę→e ł→l ń→n ó→o ś→s ź→z ż→z`), split on non-letter/non-digit; never substrings; apply to `dog_name` and custom `bottom_title`, not to options; the list never appears in errors or logs.
- Config: `plugins.metaldogs.blocked_words` — comma-separated, added to the embedded starter list.
- Error bodies: `422 {"error":"invalid_texts","field":"<key>","reason":"<reason>"}`; reasons `missing`, `too_long`, `charset`, `blocked_word`, `not_an_option`, `unknown_key`, `fixed_key`. `422 {"error":"invalid_tee_colour","reason":"missing"|"unknown"|"unavailable"}`.
- Generate order: ownership/source → idempotent replay (unchanged place; no new checks) → status → **new checks** (tee colour, texts) → C7 limit/cooldown.
- Image prompt sentence (adapter): `Render the dog's name exactly as %q at the top and the title exactly as %q at the bottom.` (title empty → `Render the dog's name exactly as %q at the top.`).
- No new flag. Commits end with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. PR text in Polish per the user's template.
- Check list per PR (repo root): `bash scripts/ci/unit.sh` (without `SHOPANDA_TEST_DSN`); `go test ./plugins/ -run ImportBoundary -count=1`; DSN suite `SHOPANDA_TEST_DSN=… go test ./plugins/metaldogs/... ./storefront/ -count=1`; `bash .github/scripts/check-upstream-deviations.sh` (14 paths); `bash .github/scripts/check-product-docs-links.sh`; `SHOPANDA_PLATFORM=1 bash scripts/ci/docs-policy.sh`.

## Review Focus

- An option typed in another case or spacing (`"kult ciemnej  budy"`) is stored exactly as the template writes it (`"Kult Ciemnej Budy"`). Test in Task 1.
- A blocked word disguised by case, Polish letters or punctuation (`"KURWĄ!"`) is caught; a longer word that only contains one (`"shitake"` with `shit` listed) passes. Test in Task 1.
- A retry with the same `Idempotency-Key` after the word list or template changed still returns its existing job (new checks run after replay). Test in Task 3.
- Generate re-check on a design whose stored texts include a template's fixed key (e.g. `tagline`) passes; fixed keys are not "unknown". Test in Task 3.
- A pre-C8 job (ink null) replayed for a design with tee colour `black` matches; with `white` it is a conflict. Test in Task 7.

---

## PR 1 — bottom title (branch `feature/c8-colour-pair-bottom-title`)

### Task 1: Domain text rules

**Files:**
- Create: `plugins/metaldogs/domain/text_policy.go`, `plugins/metaldogs/domain/blocked_words.txt`, `plugins/metaldogs/domain/text_policy_test.go`
- Modify: `plugins/metaldogs/domain/design.go` (`TextFieldSpec`, `ErrInvalidTexts`, `ValidateDesignTexts`), `plugins/metaldogs/domain/design_test.go`

**Interfaces:**
- Produces:
  - `func NormalizeText(s string) string`; `func FoldWord(s string) string`
  - `type TextPolicy struct{ /* unexported */ }`; `func NewTextPolicy(extra []string) TextPolicy` (starter list + extra, folded); `func (p TextPolicy) BlockedWordIn(s string) bool`. **The zero `TextPolicy` blocks the starter list** (so no caller can skip it by forgetting to wire config).
  - `TextFieldSpec` gains `Role string`, `Options []string`, `AllowCustom bool`.
  - `ErrInvalidTexts{Field, Reason, Message string}`; constants `TextReasonMissing="missing"`, `TextReasonTooLong="too_long"`, `TextReasonCharset="charset"`, `TextReasonBlockedWord="blocked_word"`, `TextReasonNotAnOption="not_an_option"`, `TextReasonUnknownKey="unknown_key"`, `TextReasonFixedKey="fixed_key"`.
  - `func ValidateDesignTexts(editable []TextFieldSpec, fixed, input map[string]string, policy TextPolicy) (map[string]string, error)`.

- [ ] **Step 1: Write the failing tests** (`text_policy_test.go`, `design_test.go`)
  - `TestNormalizeText`: `"  Kult\t Ciemnej  Budy "` → `"Kult Ciemnej Budy"`; NFD `"ą"` (`a` + U+0328) → NFC `"ą"`.
  - `TestTextPolicy_BlockedWordIn`: zero policy: `"KURWĄ!"`, `"ty kurwa"` → true; `"Kult Ciemnej Budy"` → false. `NewTextPolicy([]string{"shit"})`: `"shitake"` → false, `"holy Shit"` → true; `NewTextPolicy([]string{"Bęc"})`: `"bec"` → true (extra words fold too).
  - `TestValidateDesignTexts_BottomTitle` (table; spec `{Key:"bottom_title", Role:"bottom_title", MaxLength:30, AllowedCharset:"latin_polish", AllowCustom:true, Options:["Kult Ciemnej Budy","Mosh pod stołem"]}` plus a `dog_name` top_name spec, max 12):
    - `"kult ciemnej  budy"` → stored `"Kult Ciemnej Budy"`.
    - custom `"Mój  pies"` → stored `"Mój pies"`.
    - 31 × `"a"` → `Field:"bottom_title", Reason:"too_long"`.
    - `"Hej!"` → `charset`; `"ty kurwa"` → `blocked_word`; `""` / missing key → `missing`.
    - with `AllowCustom:false`: `"Mój pies"` → `not_an_option`; `"mosh pod stołem"` → `"Mosh pod stołem"`.
    - an option containing a blocked word in a test-only spec passes (options exempt).
  - `TestValidateDesignTexts_DogNameBlocked`: `dog_name:"Kurwa"` → `Field:"dog_name", Reason:"blocked_word"`.
  - Update existing `ValidateDesignTexts` tests to the new signature and assert `Reason` (`unknown_key`, `fixed_key`, `missing`, `too_long`, `charset`) where they assert messages.
- [ ] **Step 2:** `go test ./plugins/metaldogs/domain/ -count=1` → FAIL (undefined symbols).
- [ ] **Step 3: Implement.** `blocked_words.txt`: one folded word per line, `#` comments and blank lines ignored, embedded with `//go:embed`; at least `kurwa kurwy kurwe kurwo chuj chuja huj pizda pizdy jebac jebany jebana pierdole pierdolic skurwysyn cwel fuck fucking shit cunt bitch` plus common slurs (builder's choice, short). Validation per spec "Bottom title value": normalise every editable value first; options compared with `strings.EqualFold` after `NormalizeText`; options exempt from the blocked check; `top_name` and role-less fields are custom text (blocked check applies).
- [ ] **Step 4:** same command → PASS.
- [ ] **Step 5:** Commit `Design texts: normalise, bottom title options or custom text, blocked words.`

### Task 2: Design API and template DTO

**Files:**
- Modify: `application/design.go` (`DesignService.TextPolicy`, `validateTextsFromPublished`, `DesignError.Field/Reason`), `httpapi/designs.go` (error body), `httpapi/templates.go` (`PublicEditableText`), `settings.go` (+test), `plugin.go` (wiring), `config.example.yaml` or the plugin's documented config block (find with `grep -rn "thumbnail_signing_key" --include=*.yaml --include=*.md .`)
- Test: `application/design_test.go`, `httpapi/designs_test.go`, `httpapi/templates_test.go`, `settings_test.go`; update fixtures that create designs on G2b-shaped templates (`grep -rn '"dog_name": "Burek"' plugins/metaldogs --include=*_test.go`).

**Interfaces:**
- Consumes: Task 1.
- Produces: `DesignService.TextPolicy domain.TextPolicy`; `func validateTextsFromPublished(tpl ports.PublishedTemplate, input map[string]string, policy domain.TextPolicy) (map[string]string, error)`; `DesignError` gains `Field, Reason string`; `Settings.BlockedWords []string`; `PublicEditableText` gains `Role string "role"`, `Options []string "options"` (always an array, `[]` when none), `AllowCustom bool "allow_custom"`.

- [ ] **Step 1: Failing tests**
  - Replace `TestDesignService_Texts_BottomTitleRefusedUntilC8` with `TestDesignService_Texts_BottomTitle`: create with `{"dog_name":"Burek","bottom_title":"kult ciemnej budy"}` → stored option as written; patch with `"ty kurwa"` → `DesignError{Code:"invalid_texts", Field:"bottom_title", Reason:"blocked_word"}`; create with only `dog_name` → `missing` on `bottom_title`.
  - `TestDesignService_Texts_ConfigBlockedWords`: `TextPolicy: domain.NewTextPolicy([]string{"azor"})`, `dog_name:"Azor"` → `blocked_word`.
  - HTTP: `422` body exactly `{"error":"invalid_texts","field":"bottom_title","reason":"blocked_word"}` (no message, no word).
  - Replace `TestListTemplates_HidesBottomTitleUntilC8` with `TestListTemplates_ShowsBottomTitleOptions`: `editable` = `[{key:dog_name, role:top_name, options:[], allow_custom:false,…},{key:bottom_title, role:bottom_title, options:["Kult Ciemnej Budy"], allow_custom:true,…}]`; no prompt text.
  - Settings: `blocked_words: " Azor, ,Bęc "` → `["Azor","Bęc"]` (trimmed, empties dropped); absent → nil.
- [ ] **Step 2:** `go test ./plugins/metaldogs/... -count=1` → new tests FAIL.
- [ ] **Step 3: Implement.** Remove `takesDesignTextBeforeC8` and the DTO skip; pass Role/Options/AllowCustom into `TextFieldSpec`; map `ErrInvalidTexts` Field/Reason into `DesignError`; `writeDesignError` adds `field`/`reason` to the body when set; plugin wires `domain.NewTextPolicy(settings.BlockedWords)` into `DesignService`. Update fixtures to send `bottom_title`.
- [ ] **Step 4:** same command → PASS.
- [ ] **Step 5:** Commit `Design API takes the bottom title; template DTO shows its options.`

### Task 3: Generate re-checks texts; the prompt carries the title

**Files:**
- Modify: `application/generate.go` (`GenerateService.Templates`, `.TextPolicy`, checks), `application/generate_worker.go` (`buildGenerationRequest`), `generation/provider.go` (`GenerationRequest.BottomTitle`), `generation/digest.go`, `generation/openai/client.go`, `httpapi/generate.go` (body `field`/`reason`, status 422), `plugin.go`
- Test: `application/generate_test.go`, `application/generate_prompt_internal_test.go`, `generation/digest_test.go` (or existing digest test), `generation/openai/client_test.go`, `httpapi/generate_test.go`

**Interfaces:**
- Consumes: Tasks 1–2 (`validateTextsFromPublished`).
- Produces: `GenerateService.Templates *TemplateCatalog` (required in `depsReady`), `GenerateService.TextPolicy domain.TextPolicy`; `GenerateErrInvalidTexts = "invalid_texts"`, `GenerateErrTemplateUnavailable = "template_unavailable"`; `GenerateError` gains `Field, Reason`; `GenerationRequest.BottomTitle string`; `func validateStoredTexts(tpl ports.PublishedTemplate, texts map[string]string, policy domain.TextPolicy) error` (drops the template's fixed keys, then validates).

- [ ] **Step 1: Failing tests**
  - `TestGenerate_RefusesMissingBottomTitle`: design on a G2b template with texts `{"dog_name":"Burek"}` → `GenerateError{Code:"invalid_texts", Field:"bottom_title", Reason:"missing"}`, no job created, attempts unchanged.
  - `TestGenerate_TextErrorBeforeLimit`: same design with attempts spent → `invalid_texts`, not `limit_reached`.
  - `TestGenerate_ReplayIgnoresNewRules`: job created with key K; then the policy gains `"burek"`; retry with K → the same job, no error.
  - `TestGenerate_StoredFixedKeyPasses`: template with fixed `tagline`, stored texts include `tagline:"METAL"` → job created.
  - `TestBuildGenerationRequest_CarriesBottomTitle`: `req.BottomTitle == "Kult Ciemnej Budy"`.
  - Digest: two requests differing only in `BottomTitle` → different digests.
  - OpenAI: request body prompt ends with `Render the dog's name exactly as "Burek" at the top and the title exactly as "Kult Ciemnej Budy" at the bottom.`; empty title → `… at the top.`
  - HTTP: `422 {"error":"invalid_texts","field":"bottom_title","reason":"missing"}`.
- [ ] **Step 2:** `go test ./plugins/metaldogs/... -count=1` → FAIL.
- [ ] **Step 3: Implement** in the order of Global Constraints; pinned template via `Templates.GetPinnedByID(ctx, d.TemplateID)`; missing pinned template → new `GenerateErrTemplateUnavailable = "template_unavailable"` → `422` (same code and status design create uses). Wire `Templates` and `TextPolicy` in `plugin.go`; update every `GenerateService{}` fixture.
- [ ] **Step 4:** same command → PASS.
- [ ] **Step 5:** Commit `Generate re-checks design texts; the image prompt places name and title.`

### Task 4: PR 1 docs, checks, review, PR

- [ ] **Step 1:** `architecture/api.md` (template DTO fields, design text errors with `field`/`reason`, generate `invalid_texts`); `plugins/metaldogs/README.md` (`blocked_words`, starter list location); config example; `architecture/domain-model.md` (text rules). No CR yet (CR-48 closes with PR 2); ROADMAP unchanged.
- [ ] **Step 2:** check list → all pass.
- [ ] **Step 3:** Commit `C8 part 1 docs: bottom title rules and errors.`; whole-branch review; fix pass; push; PR `feat(customizer): [C8] Podpis na dole: gotowe tytuły albo własny tekst`.
- [ ] **Step 4:** Stop until the owner merges PR 1 (outside side effect), then branch `feature/c8-tee-colour` from `main`.

## PR 2 — tee colour (branch `feature/c8-tee-colour`)

### Task 5: Domain tee colour and ink

**Files:**
- Modify: `domain/design.go`, `domain/generation_job.go`, `domain/design_version.go`, `domain/order_design_snapshot.go`, their tests; `ports/published.go` (`PublishedTemplate.TeeColours`).

**Interfaces:**
- Produces:
  - `TeeBlack="black"`, `TeeWhite="white"`; `func InkFor(tee string) (string, error)`; `func EffectiveTeeColour(stored string) string` (`""`→`black`); `func EffectiveInk(stored string) string` (`""`→`white`).
  - `ErrInvalidTeeColour{Reason string}` with `TeeReasonMissing="missing"`, `TeeReasonUnknown="unknown"`, `TeeReasonUnavailable="unavailable"`.
  - `Design.TeeColour string`; `func (d *Design) ApplyTeeColour(tee string, at time.Time) error` (editable statuses only; `preview_ready`/`generation_failed` → `draft`; same value is a no-op without status change; unknown → `ErrInvalidTeeColour{unknown}`).
  - `GenerationJob.Ink string`; `NewQueuedJob(…, textsDigest, ink string)`; `func (j GenerationJob) InputMatches(sourceAssetID string, templateVersion int, textsDigest, ink string) bool` comparing `EffectiveInk` on both sides.
  - `DesignVersion.TeeColour`; `NewDesignVersion(…, teeColour string, at)`; `OrderDesignSnapshot.TeeColour`; `NewOrderDesignSnapshot(…, teeColour string, …)`.
  - `PublishedTemplate.TeeColours []string` from `PublishedFromDomain`: `["black"]` plus `"white"` when the black prompt is non-empty.
- [ ] **Step 1: Failing tests:** `InkFor` both ways and unknown; `ApplyTeeColour` from each status (approved → `ErrInvalidTransition`); `InputMatches` table (`""` vs `white` match; `""` vs `black` no); `PublishedFromDomain` legacy row → `["black"]`, G2b row → `["black","white"]`; version/snapshot carry the value.
- [ ] **Step 2–4:** `go test ./plugins/metaldogs/domain/ ./plugins/metaldogs/ports/ -count=1` FAIL → implement → PASS (callers updated to compile).
- [ ] **Step 5:** Commit `Domain: tee colour on designs, ink on jobs, both on versions and snapshots.`

### Task 6: Migration 020 and repositories

**Files:**
- Create: `plugins/metaldogs/migrations/020_tee_colour_and_ink.sql`
- Modify: `adapters/postgres/design_repo.go`, `generation_job_repo.go`, `design_version_repo.go`, `order_design_snapshot_repo.go` (+ DSN tests)

- [ ] **Step 1: Failing DSN tests:** round trip of `tee_colour` / `ink` on each table; a row inserted with NULL reads back as `""` (domain helpers give black/white); `UpdateEditable` persists a tee colour change; CHECK rejects `'red'`.
- [ ] **Step 2–4:** DSN suite FAIL → columns per spec "Storage" (nullable, CHECK) + repo SQL → PASS.
- [ ] **Step 5:** Commit `Migration 020: tee colour and ink columns.`

### Task 7: API, generate and copy chain

**Files:**
- Modify: `application/design.go` (`CreateInput.TeeColour *string`, `PatchInput.TeeColour *string`, availability), `application/generate.go`, `application/generate_worker.go`, `application/approve.go` (+`VersionView.TeeColour`), `application/snapshot_order.go`, `httpapi/designs.go` (request + response `tee_colour`, `invalid_tee_colour` 422), `httpapi/templates.go` (`tee_colours`), `httpapi/generate.go`
- Test: matching `_test.go` files.

- [ ] **Step 1: Failing tests:** create with `"white"` on a legacy template → `invalid_tee_colour/unavailable`; `"red"` → `unknown`; patch from `preview_ready` → `draft`; generate without tee colour → `invalid_tee_colour/missing` (before limit, after replay); worker uses `ForInk(InkFor(tee))` (black tee → white prompt; white tee → black prompt); job stores ink; replay with K after a tee change → `conflict` on both call sites (replay and insert race); a pre-C8 job (ink `""`) replays for a black-tee design; approve copies tee colour; snapshot copies from the version; design and version DTO show `tee_colour` (`null` when unset); template DTO `tee_colours`.
- [ ] **Step 2–4:** `go test ./plugins/metaldogs/... -count=1` (+DSN) FAIL → implement → PASS.
- [ ] **Step 5:** Commit `Designs take a tee colour; generation uses its ink; approval and orders keep it.`

### Task 8: Docs, CR-48, PR 2

- [ ] **Step 1:** `architecture/api.md`, `architecture/domain-model.md`, ADR-0005 amendment (snapshot `tee_colour`), ADR-0010 compliance filled, ROADMAP C8 **DONE** (CR-48) rewritten to what shipped, `cr-rounds/CR-48-c8-colour-pair-bottom-title.md` + log row (both PRs; local check: create → patch → generate with fake provider for both colours).
- [ ] **Step 2:** check list → all pass.
- [ ] **Step 3:** Commit `Close C8: document tee colour and record the round.`; whole-branch review; fix pass; push; PR `feat(customizer): [C8] Wybór koszulki: czarna z białym nadrukiem albo biała z czarnym`.
