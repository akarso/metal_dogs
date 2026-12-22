# G2b Design Texts and Per-Ink Prompts Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Templates carry a white-ink and a black-ink prompt and two typed text fields (`top_name`, `bottom_title` with per-template witty titles), validated, hashed and stored, without changing the design API before C8.

**Architecture:** Extend `domain.PromptInstructions` and `domain.EditableText`; `Template.Validate` enforces the new rules; JSON columns store them unchanged (no migration). Consumers read the white prompt via one helper, publish re-validates, the design API and public DTO keep only the `top_name` field until C8, eval takes `-ink`.

**Tech Stack:** Go 1.26, YAML (`gopkg.in/yaml.v3`, `KnownFields(true)`), PostgreSQL jsonb.

**Spec:** [`docs/superpowers/specs/2026-12-22-g2b-design-texts-design.md`](../specs/2026-12-22-g2b-design-texts-design.md)

## Global Constraints

- Production `plugins/metaldogs` imports only `pkg/*` and its own subpackages.
- No schema migration: `prompt_instructions` and `text_fields` are jsonb.
- Ink codes are exactly `white` and `black`.
- Roles are exactly `top_name` and `bottom_title`; keys `dog_name` and `bottom_title`.
- `bottom_title.max_length` 1–40, default 30; at most 12 options; options printed as written (within `max_length` runes and the field charset).
- Witty titles are Polish, `latin_polish` charset (letters, digits, spaces, hyphens).
- Each PR: `bash scripts/ci/unit.sh`, `go test ./plugins/ -run ImportBoundary -count=1`, `SHOPANDA_TEST_DSN=… go test ./plugins/metaldogs/... -count=1`, `bash .github/scripts/check-upstream-deviations.sh`, `bash .github/scripts/check-product-docs-links.sh`, `SHOPANDA_PLATFORM=1 bash scripts/ci/docs-policy.sh` pass.
- PR title and description follow the owner's Polish template (`typ(zakres): [G2b] …`).

## Review Focus

- A stored pre-G2b template (single `text` prompt, no roles) still generates (white prompt) and still serves in the public API. Test in Task 3.
- Publishing a pre-G2b draft is refused with a message that says to reload the file. Test in Task 3.
- A design created against a G2b template with only `dog_name` still succeeds; a `bottom_title` in the request is still rejected as unknown until C8. Test in Task 3.
- An option with a trailing space or a duplicate after trimming is caught (trim before uniqueness). Test in Task 1.
- Reordering options changes the hash (order is what the customer sees); reordering YAML keys does not. Test in Task 1.

---

### Task 1: Domain format and validation

**Files:**
- Modify: `plugins/metaldogs/domain/template.go`, `plugins/metaldogs/domain/template_test.go`

**Interfaces:**
- Produces:
  - `const InkWhite = "white"; const InkBlack = "black"`; `const RoleTopName = "top_name"; const RoleBottomTitle = "bottom_title"`; `const DefaultBottomTitleMaxLength = 30; MaxBottomTitleLength = 40; MaxBottomTitleOptions = 12`.
  - `PromptInstructions{ Text string "json:text,omitempty yaml:text,omitempty" /* legacy, read-only */; White string "json:white yaml:white"; Black string "json:black yaml:black"; PromptVersion string }`.
  - `func (p PromptInstructions) ForInk(ink string) (string, error)`: trimmed prompt for `white`/`black`; for `white`, falls back to legacy `Text` when `White` is empty; error on unknown ink or empty result.
  - `EditableText` gains `Role string "role"`, `Options []string "options,omitempty"`, `AllowCustom bool "allow_custom,omitempty"`.
  - `func (t Template) EditableByRole(role string) (EditableText, bool)`.
  - `func ValidateTextCharset(s, charset string) error` exported from `design.go` (wraps existing `validateCharset`) for option checks.

- [ ] **Step 1: Write the failing tests** (`template_test.go`)
  - Base fixture gains `White`, `Black` (drop `Text`) and two editable fields (`dog_name/top_name`, `bottom_title/bottom_title` with `Options: {"Kult Ciemnej Budy","Szczekam w ciemności"}`, `AllowCustom: true`, `MaxLength: 30`).
  - `TestTemplate_Validate_PerInkPrompts` table: missing white → `prompt_instructions.white required`; missing black → `prompt_instructions.black required`; legacy `Text` set → `prompt_instructions.text is the old format`.
  - `TestTemplate_Validate_TextRoles` table: missing role; unknown role `"subtitle"`; two `top_name`; no `bottom_title`; `top_name` key not `dog_name`; `bottom_title` key not `bottom_title`; `top_name` with options; `top_name` with `allow_custom`; `bottom_title` max_length 41; `allow_custom:false` and no options; 13 options; empty option; option over max_length (31 runes); option with `!` (charset); duplicate options. Each asserts a distinct error substring.
  - `TestFileDefinition_ToTemplate_BottomTitleDefaults`: omitted `max_length` on `bottom_title` → 30; options trimmed (`" Kult "` → `"Kult"`), so `"Kult"` and `" Kult "` together fail as duplicates.
  - `TestTemplate_ContentHash_TextsAndInks`: hash changes when black prompt, an option, option order, or `allow_custom` changes; nil vs empty `Options` hash the same.
  - `TestPromptInstructions_ForInk`: white/black; legacy `Text` → white only; `"red"` → error; black empty → error.
- [ ] **Step 2:** `go test ./plugins/metaldogs/domain/ -count=1` → FAIL (fields undefined).
- [ ] **Step 3: Implement** in `template.go`: fields, constants, `ForInk`, `EditableByRole`, `ToTemplate` defaults and option trimming, `NormalizeForHash` (nil `Options` → `[]string{}` for each editable), `Validate` rules from the spec (replace the `text required` check; keep the existing `dog_name` presence check satisfied by the `top_name` rule). Export `ValidateTextCharset` in `design.go`.
- [ ] **Step 4:** same command → PASS.
- [ ] **Step 5:** Commit (`Template format: per-ink prompts and typed design texts.`).

### Task 2: Template files, fixtures and content

**Files:**
- Modify: the five `plugins/metaldogs/templates/*.yaml`; inline YAML fixtures in `application/template_catalog_test.go`, `adapters/postgres/template_store_test.go`, `snapshot_order_test.go`, and any other test that loads through `Validate` (find with `grep -rln "prompt_instructions" plugins/metaldogs --include=*_test.go`).

**Interfaces:** Consumes Task 1's format.

- [ ] **Step 1:** `go test ./plugins/metaldogs/... -count=1` → FAIL (old fixtures and YAMLs).
- [ ] **Step 2:** Each YAML: `prompt_version: g2b-v1`; `white:` = the current prompt text; `black:` = a new prompt for black ink on transparent for the white tee (same style, same pose and placement words, "black ink only", "transparent background, no panel"); `dog_name` gets `role: top_name`; add `bottom_title` (`role: bottom_title`, `max_length: 30`, `allowed_charset: latin_polish`, `allow_custom: true`, 3–5 options fitting the genre). Inline fixtures get the same minimal shape (`white: w`, `black: b`, both roles, one option).
- [ ] **Step 3:** `./app metaldogs:templates validate -file …` passes for all five (DB env as in the runbook); `go test ./plugins/metaldogs/... -count=1` → PASS except the tests Task 3 adds.
- [ ] **Step 4:** Commit (`Template files: white and black prompts and witty bottom titles.`).

### Task 3: Consumers

**Files:**
- Modify: `application/generate_worker.go` (`buildGenerationRequest`), `application/template_catalog.go` (`Publish`), `ports/published.go`, `application/design.go` (`validateTextsFromPublished`), `httpapi/templates.go` (`toPublicTemplate`), `generation/eval/{template.go,run.go,args.go}`.
- Test: `application/generate_test.go`, `application/template_catalog_test.go`, `application/design_test.go` (or the existing design text test file), `httpapi/templates_test.go`, `generation/eval/run_test.go`, `adapters/postgres/template_store_test.go` (DSN).

**Interfaces:**
- Consumes: `ForInk`, `EditableByRole`, roles and constants (Task 1).
- Produces: `PublishedEditableText` gains `Role`, `Options []string`, `AllowCustom`; eval `Options.Ink string` and flag `-ink` (`white` default; other values error).

- [ ] **Step 1: Write the failing tests**
  - `TestBuildGenerationRequest_UsesWhitePrompt`: template with `White:"W"`, `Black:"B"` → request prompt `"W"`; legacy `Text:"L"` only → `"L"`.
  - `TestTemplateCatalog_Publish_RevalidatesStoredRow`: a stored draft with only `Text` and no roles → error containing `reload the template file`; status unchanged.
  - Design texts: against a published G2b template, `{"dog_name":"Burek"}` → OK; `{"dog_name":"Burek","bottom_title":"X"}` → `invalid_texts` (unknown key, until C8).
  - `TestListTemplates_HidesBottomTitleUntilC8`: public DTO `text_fields.editable` lists only `dog_name`; no prompt text of either ink in the body.
  - `TestTemplateStore_RoundTrip_TextsAndInks` (DSN): white, black, roles, options, allow_custom survive insert and read; a row inserted with legacy JSON `{"text":"L","prompt_version":"v"}` reads back with `ForInk("white") == "L"`.
  - eval: `-ink black` uses the black prompt; `-ink red` → error; default white.
- [ ] **Step 2:** `go test ./plugins/metaldogs/... -count=1` (with DSN) → the new tests FAIL.
- [ ] **Step 3: Implement**: worker `tpl.PromptInstructions.ForInk(domain.InkWhite)` (C8 replaces the constant with the design's ink); `Publish` calls `t.Validate()` before `PublishExclusive` and wraps the error as `template catalog: %s v%d cannot be published: %w (reload the template file)`; `PublishedFromDomain` copies the new fields (copy slices); `validateTextsFromPublished` passes only fields whose role is `top_name` or empty (legacy); `toPublicTemplate` skips `bottom_title`; eval picks `ForInk(opts.Ink)`.
- [ ] **Step 4:** same command → PASS.
- [ ] **Step 5:** Commit (`Generation, publish, design texts and eval read the new template format.`).

### Task 4: Docs and close G2b

**Files:**
- Modify: `docs/architecture/domain-model.md` (Template fields), `docs/runbooks/template-publishing.md` (format, publish refusal for old drafts, rollout: reload and publish), `plugins/metaldogs/templates/README.md`, `docs/architecture/generation-quality.md` or the eval section of `plugins/metaldogs/README.md` (`-ink`), `docs/architecture/api.md` (DTO unchanged; bottom title arrives in C8), `docs/ROADMAP.md` (G2b DONE with CR-47; open question resolved: per template), `docs/cr-rounds/CR-47-g2b-design-texts.md` + log row.

- [ ] **Step 1:** Make the edits; CR-47 pastes the closure checklist and lists the drafted content as "owner may edit".
- [ ] **Step 2:** Global Constraints check list → all pass.
- [ ] **Step 3:** Commit (`Close G2b: document the template format and record the round.`), review the branch, push, open the PR.
