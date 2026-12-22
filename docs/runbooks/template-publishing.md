# Runbook: adding, changing, publishing, and retiring templates

- **Introduced by slice:** `G2` (format and loader), `X1` (authoring at scale)
- **Last exercised:** never (catalog stays draft until C1)
- **Severity when triggered:** low (routine) / medium (regression after a change)
- **Owner:** template author + backend maintainer

## Purpose

Templates are declarative definitions (see `docs/architecture/domain-model.md`) loaded from files into `metaldogs_templates` with a content hash and version. Publishing makes a template visible to customers; changing a published template creates a **new version**; in-flight designs keep their pinned version (ADR-0005).

## Procedure: add a template

1. Author the definition file under `plugins/metaldogs/templates/<slug>.yaml` with: a display `title` (`title: { pl: "…" }`; `pl` required, at most 60 characters), genre, style, optional reference/thumbnail relative paths, prompt instructions + parameters, photo requirements, text fields, output config.
2. Upload the reference pattern and thumbnail assets when the asset ingest path exists (FKs stay null until then).
3. Validate:

```bash
./app metaldogs:templates validate -file plugins/metaldogs/templates/<slug>.yaml
```

`validate` does not query. The command is `RequiresDB`, so the process must open the configured DSN. See [CR-22](../cr-rounds/CR-22-mig2-pluginsdk-group-a.md).

4. Render test outputs with the fake provider to check composition and print area. `./app metaldogs:eval` is dispatched on the process CLI and does not open a DSN (`RequiresDB: false`). The rejection in [CR-22](../cr-rounds/CR-22-mig2-pluginsdk-group-a.md) is superseded by [CR-23](../cr-rounds/CR-23-upg5-pin-ad14bd3a.md).

```bash
./app metaldogs:eval \
  -template plugins/metaldogs/templates/<slug>.yaml \
  -photos /path/to/photos -out /tmp/md-eval -provider fake \
  -dog-name Burek
```

Add `-ink black` to render with the black-ink prompt (for the white tee); the default is `-ink white`. `report.json` records the ink.

5. Optional, paid: run the real provider on the standard photo set and score against ADR-0008 criteria (`-provider openai`).
6. Load as `draft` (invisible to the API):

```bash
./app metaldogs:templates load -file plugins/metaldogs/templates/<slug>.yaml
```

7. Publish when ready for C1:

```bash
./app metaldogs:templates publish -slug <slug>            # latest draft
./app metaldogs:templates publish -slug <slug> -version N # draft or retired row (rollback)
```

Default publish takes the **highest-version draft**. Publishing always runs the exclusive cleanup transaction (including when `-version` targets an already-`published` row): it retires any other `published` row for the slug **and** retires leftover drafts so a later bare `publish` cannot revive a same-hash draft. Prefer `-version N` when rolling back.

## Procedure: change a published template

Editing only the `title` is a change too: the hash covers it, so the fix loads as version N+1 and needs a publish.

1. Edit the file; content hash changes.
2. Validate and test as above.
3. `metaldogs:templates load` → creates version N+1 as `draft` when no draft already has that `content_hash` (matching published/retired hashes do **not** count as a no-op).
4. Publish N+1 → prior published and other drafts become `retired`; existing designs pinned to older versions continue to work.

## Rollout note: per-ink prompts and bottom titles (G2b)

Template files now give `prompt_instructions.white` and `prompt_instructions.black` (the old single `text` no longer loads) and two editable fields with roles: `dog_name` (`role: top_name`) and `bottom_title` (`role: bottom_title`, with `options` and `allow_custom`). No migration: both live in jsonb columns.

- Rows stored before G2b keep serving and generating; their single prompt is used as the white prompt.
- `publish` re-validates the stored row, so a pre-G2b draft or retired version is refused with `cannot be published: … (reload the template file)`. While G2b is deployed you can roll back only to a G2b version.
- Reverting the G2b code after G2b rows are published breaks generation and design create for those rows. Revert the code, then `publish -slug <slug> -version <pre-G2b version>` for every slug. Designs pinned to a G2b version do not generate until you roll forward again.
- After deploying, run `load` then `publish` for each slug, so every published row has both inks and the titles before C8 starts using them.
- The titles in the five spike files were drafted for review; the owner may edit them (any edit is a new version).

## Rollout note: title field (S1, migration `019`)

Rows loaded before migration `019` have no title, and the public API shows their slug instead. After deploying, run `load` then `publish` for each slug that has a published row, so the gallery shows the Polish title. A definition file without `title.pl` no longer validates or loads.

## Procedure: retire a template

```bash
./app metaldogs:templates retire -slug <slug>
```

Retire is exclusive (same class as publish): it retires **every** currently `published` row for the slug in one transaction and fails if none were published or if any published row remains afterward. Existing designs and orders are unaffected. After retire, `load` the same YAML again to create a fresh draft before a default `publish`.

## Regression after a change

Symptom: `validation_failed` or low quality clustered on one `template_slug` after publish.

1. Confirm with `jobs:list --type=integration.sync.metaldogs.generate --status=failed` filtered by template (`TBD`: filter support).
2. Re-publish a prior version:

```bash
./app metaldogs:templates publish -slug <slug> -version N
```

Versions are immutable; this retires the bad published row and restores N. Under G2b code, `-version N` works only for versions loaded from G2b on; an older version is refused (see the G2b rollout note).
3. Fix the definition offline; repeat the change procedure.

## Verification

- `GET /api/customizer/templates` (C1) shows the expected set; a draft never appears; prompts never appear in the response.
- Until C1: confirm rows with SQL / load CLI output (`status=draft` for the G2 authored set).

## Prevention / follow-up

- Standard photo set and scoring rubric kept with the eval harness (no customer photos).
- `X1` adds bulk validation and preview rendering in CI for all templates.
