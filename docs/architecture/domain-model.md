# Domain model

Concepts from the project description made explicit. Names here are the names used in code. Status enums are `snake_case` and enforced in domain code (see [ADR-0006](../adr/0006-design-and-job-status-model.md)).

## Entities and relationships

```mermaid
erDiagram
    TEMPLATE ||--o{ DESIGN : "pinned by version"
    TEMPLATE ||--|| ASSET : "reference pattern, thumbnail"
    DESIGN ||--|| ASSET : "source photo"
    DESIGN ||--o{ GENERATION_JOB : "attempts"
    GENERATION_JOB ||--o| ASSET : "artwork output"
    GENERATION_JOB ||--o| ASSET : "mockup preview"
    DESIGN ||--o| DESIGN_VERSION : "approved version"
    DESIGN_VERSION ||--|| ASSET : "approved artwork"
    DESIGN_VERSION ||--o| ASSET : "production artwork"
    DESIGN_VERSION ||--o{ ORDER_DESIGN_SNAPSHOT : "ordered as"
    ORDER_DESIGN_SNAPSHOT ||--o| FULFILLMENT_RECORD : "fulfilled by"
    ORDER_DESIGN_SNAPSHOT }o--|| SHOPANDA_ORDER_LINE : "references"

    TEMPLATE {
        uuid id PK
        string slug
        jsonb title "language → display title; pl required"
        enum status "draft | published | retired"
        string genre
        string style_category
        int version
        string content_hash
        jsonb prompt_instructions "server-only"
        jsonb model_parameters "server-only"
        jsonb photo_requirements
        jsonb text_fields "editable + fixed"
        jsonb output_config "canvas, print area, monochrome"
        uuid reference_asset_id FK
        uuid thumbnail_asset_id FK
        timestamptz created_at
        timestamptz published_at
    }

    DESIGN {
        uuid id PK
        uuid template_id FK
        int template_version
        enum status
        jsonb texts
        string tee_colour "nullable: black | white (020); required before generate"
        uuid source_asset_id FK
        bytea owner_token_hash "capability token, hashed"
        uuid customer_id "nullable, when logged in"
        int generation_attempts
        uuid latest_job_id FK
        uuid approved_version_id FK
        timestamptz created_at
        timestamptz updated_at
        timestamptz expires_at
    }

    GENERATION_JOB {
        uuid id PK
        uuid design_id FK
        int attempt
        enum status
        string idempotency_key
        string provider
        string model
        string prompt_version
        jsonb parameters
        uuid artwork_asset_id FK
        uuid mockup_asset_id FK
        jsonb validation_result
        string error_code
        string terminal_reason
        numeric cost
        string cost_currency
        int latency_ms
        string correlation_id
        string ink "nullable: white | black (020); null = before C8, reads white"
        timestamptz queued_at
        timestamptz started_at
        timestamptz finished_at
    }

    DESIGN_VERSION {
        uuid id PK
        uuid design_id FK
        uuid template_id FK
        int template_version
        jsonb texts
        string tee_colour "nullable (020); frozen; null reads black"
        uuid artwork_asset_id FK
        string artwork_checksum
        uuid production_asset_id FK
        string production_checksum
        enum production_status "pending | preparing | ready | failed"
        string production_failure_reason "nullable; set when failed (017)"
        string provider
        string model
        string prompt_version
        jsonb parameters
        timestamptz approved_at
    }

    ASSET {
        uuid id PK
        enum type "source | artwork | mockup | production | reference | thumbnail"
        string storage_key "private bucket, unique"
        string mime_type
        bigint size_bytes
        int width
        int height
        string checksum "sha256:<hex>"
        string owner_ref "nullable; design UUID when attached; UNIQUE (owner_ref, type) among active rows (C4)"
        timestamptz created_at
        timestamptz delete_after "retention"
        timestamptz deleted_at
    }

    ORDER_DESIGN_SNAPSHOT {
        uuid order_id PK "Shopanda"
        string variant_id PK "line key with order_id"
        uuid design_id
        uuid design_version_id
        string sku
        string template_slug
        int template_version
        jsonb texts
        string tee_colour "nullable (020); copied from the version; frozen"
        string provider
        string model
        string prompt_version
        uuid artwork_asset_id
        string artwork_checksum
        uuid mockup_asset_id "nullable; set with thumbnail_asset_id"
        uuid thumbnail_asset_id "nullable; E6a PNG, longest edge ≤ 320"
        uuid production_asset_id "nullable"
        string production_checksum "nullable"
        timestamptz created_at
    }

    FULFILLMENT_RECORD {
        uuid id PK
        uuid order_id "snapshot key, with variant_id"
        string variant_id
        enum status
        string provider
        string external_order_id
        string tracking_number
        string last_error_code
        int attempts
        timestamptz submitted_at
        timestamptz updated_at
    }
```

Notes:

- `DESIGN_VERSION` and `ORDER_DESIGN_SNAPSHOT` are **append-only**. Nothing updates them after creation except `production_*` on `DESIGN_VERSION` and `production_asset_id` / `production_checksum` on `ORDER_DESIGN_SNAPSHOT` (once, from NULL, when that version is `ready`). Version production columns move `pending → preparing → ready | failed`. `ready` sets the asset id and checksum once, from `pending` or `preparing`, and clears `production_failure_reason`. `failed` sets that reason (migration `017`). Other version columns stay frozen (migration `014` trigger). `mockup_asset_id` and `thumbnail_asset_id` (migration `018`, E6a, [CR-37](../cr-rounds/CR-37-e6a-order-thumbnail.md)) are set only on insert, both or neither. The thumbnail asset row has a null `owner_ref`. The trigger refuses a later change.
- Snapshot duplicates the version's data (texts, template version, checksums, SKU) deliberately so an order remains fully described even if a design is deleted under retention rules. There is no surrogate id. ADR-0005 decision 4 called the line key `order_line_id`; the stored key is `(order_id, variant_id)` (`metaldogs_order_design_snapshots`, migration `015`). E4a writes this table only when `plugins.metaldogs.order_snapshot.enabled` is true and an `OrderSource` is bound. The setting defaults to false and E4a binds no real source, so a live order has no row.
- `metaldogs_artwork_access_log` (migration `016`, E5, [CR-35](../cr-rounds/CR-35-e5-artwork-access.md)) is append-only. One row per signed URL issued for a snapshot line: `order_id`, `variant_id`, `kind` (`approved` or `production`), `actor`, `channel` (`admin` or `cli`), `requested_at`. No URL and no storage key. The route and CLI that write it register only when the same flag is true.
- `AssetsReferencedBySnapshots` is the deletion check: an asset id stored as `artwork_asset_id`, `production_asset_id`, `mockup_asset_id`, or `thumbnail_asset_id` is left active. The after-`shipped` grace is O2 and is not applied yet. Nothing schedules the deletion functions.
- `owner_token_hash` stores only the hash of the capability token ([ADR-0007](../adr/0007-guest-design-ownership-tokens.md)).

## Template (G2)

Templates are declarative catalog rows in `metaldogs_templates`, authored as YAML/JSON under `plugins/metaldogs/templates/<slug>.yaml` and loaded via `metaldogs:templates`.

| Field group | Role |
| --- | --- |
| `slug` + `version` | Stable identity; unique pair. Version is a positive integer, immutable once the row exists. |
| `title` | Display title per language (`{ pl: "…" }`), shown in the customizer gallery (S1). `pl` is required; keys are 2–3 lowercase letters; each value is non-empty and at most 60 characters. Part of `content_hash`, so editing a title loads a new version. Migration `019`. |
| `status` | `draft` (invisible to customers) → `published` → `retired`. Publish retires any prior published version for the same slug (and leftover drafts). |
| `published_at` | Set when a row **becomes** `published` from `draft` or `retired`. Re-running publish cleanup on an already-`published` row keeps the existing stamp (`CASE WHEN status = 'published' THEN published_at ELSE now() END`). Retire does not clear the column. |
| `content_hash` | SHA-256 of the definition body (slug, title, genre, style, prompts, model params, photo requirements, text fields, output config, optional relative asset paths). Same hash on reload is a no-op; a changed hash inserts `version+1` as `draft`. |
| `prompt_instructions` / `model_parameters` | Server-only. Never exposed on storefront list/detail DTOs (C1). Since G2b `prompt_instructions` has one prompt per ink: `white` (artwork for the black tee) and `black` (for the white tee), both required, plus `prompt_version`. The pre-G2b single `text` is refused on load; a stored row that still has it reads as the white prompt, so it keeps generating, but it cannot be published again ([ADR-0010](../adr/0010-tee-colour-pairs-and-design-texts.md)). Since C8 generation uses the prompt for the job's ink (`InkFor(tee_colour)`); a job written before C8 has no ink and used `white`. The shipped templates are `c8-v1` since C8 added the bottom title and the adapter's placement wording to the prompt. |
| `photo_requirements` | Pose enum (`head_front`, `head_angle`, `full_body_profile`, …) plus background/lighting hints for the upload step. |
| `text_fields` | Editable and fixed copy. Since G2b each editable field has a `role`, and there is exactly one of each: `top_name` (key `dog_name`, the dog's name at the top; `max_length` 1–40, the cart-line label's limit since S5; no `options`, no `allow_custom`) and `bottom_title` (key `bottom_title`, the title at the bottom). A `bottom_title` has `max_length` 1–40 (default 30), the charset, up to 12 `options` (predefined titles, printed as written: each non-empty, unique, within `max_length` and the charset) and `allow_custom`; with `allow_custom: false` it needs at least one option. Keys, roles and options are trimmed on load, before validate/hash/persist; option order is part of the hash. Design texts (C8): values are normalised (NFC, trim, inner spaces collapsed); a `bottom_title` matching an option ignoring case and spacing is stored as the option; other text is custom, needs `allow_custom`, and is checked for `max_length`, charset and blocked words (`dog_name` too; options exempt). Generate re-checks stored texts against the pinned template. |
| `output_config` | Canvas size, monochrome flag, print area in canvas pixels. |
| `reference_asset_id` / `thumbnail_asset_id` | Nullable UUIDs until asset ingest; files may declare relative `reference_pattern_path` / `thumbnail_path` for offline validation. |

Designs pin `template_id` + `template_version` at creation ([ADR-0005](../adr/0005-immutable-order-design-snapshot.md)). Publishing workflow: [runbooks/template-publishing.md](../runbooks/template-publishing.md).

## Design status machine

```mermaid
stateDiagram-v2
    [*] --> draft : CreateDesign
    draft --> draft : UpdateTexts / ReplacePhoto / SetTeeColour
    draft --> generating : RequestGeneration (photo + texts + tee colour valid, attempts < limit)
    generating --> preview_ready : job succeeded
    generating --> generation_failed : job failed (terminal)
    generation_failed --> generating : RequestGeneration (attempts < limit)
    generation_failed --> draft : ReplacePhoto / UpdateTexts / SetTeeColour
    preview_ready --> generating : RequestGeneration (regenerate, attempts < limit)
    preview_ready --> draft : ReplacePhoto / UpdateTexts / SetTeeColour
    preview_ready --> approved : Approve (freezes DesignVersion)
    approved --> ordered : OrderDesignSnapshotted
    approved --> approved : Approve (idempotent, same version)
    draft --> expired : retention sweep
    generation_failed --> expired : retention sweep
    preview_ready --> expired : retention sweep
    approved --> expired : retention sweep (never ordered)
    ordered --> [*]
    expired --> [*]

    note right of approved
        Immutable. Edits are rejected;
        "change it" clones into a new draft.
    end note
    note right of generating
        At most one active job per design
        (database uniqueness on design_id
        where status in queued/running/validating).
    end note
```

Invalid transitions return a domain error (`invalid_transition`) which the HTTP layer maps to `409`.

**Tee colour (C8, [ADR-0010](../adr/0010-tee-colour-pairs-and-design-texts.md)).** `black` is printed with white ink, `white` with black ink (`InkFor`). A design may be created without one; generate refuses it until it is set and the pinned template offers it (`tee_colours`: white needs the black-ink prompt). It changes like texts (editable statuses; preview or failure back to `draft`). The job records the ink and its input check compares it, so a design and a job without one (written before C8) both read as white ink. Approve copies the tee colour into `DesignVersion`; the order snapshot copies it from the version. Both are frozen by the append-only triggers (replaced in `020`). Null on rows written before C8 reads as black.

## Cart line design (E2)

Shopanda stores the link on the cart line as extension `metaldogs.design_id` (private, plugin-only write, snapshot storage, UUID). Metal Dogs does not own a cart table. The add-to-cart route writes the field through a trusted context on `AddItem` only. Checkout copies snapshot-mode values onto the order line under `(order_id, variant_id)`. At this pin that copy runs before `order.created` (`finishCreatedOrder`). A snapshot error still publishes the event. E4b reads that copy through `Host.Orders()` when the flag is on ([CR-34](../cr-rounds/CR-34-e4b-order-source.md)). The flag defaults off. Adding to the cart does not change design status, versions, or expiry. `approved → ordered` happens in the snapshot transaction, which is registered only when the flag is on. The add route still returns `409` for `ordered`; re-order is a clone. One line is one variant, so one size holds one design.

## GenerationJob status machine

```mermaid
stateDiagram-v2
    [*] --> queued : enqueue
    queued --> running : worker lease acquired
    running --> validating : provider returned output
    running --> queued : transient error, attempt < max (backoff)
    running --> failed : permanent error or attempts exhausted
    validating --> succeeded : output valid, assets stored
    validating --> queued : transient storage error, attempt < max
    validating --> failed : output invalid (terminal_reason = validation_failed)
    queued --> cancelled : design deleted/expired before start
    succeeded --> [*]
    failed --> [*]
    cancelled --> [*]
```

Terminal reasons (stable codes exposed to the UI in mapped form): `provider_timeout`, `provider_rejected_input`, `provider_rate_limited`, `provider_error`, `validation_failed`, `storage_error`, `attempts_exhausted`, `cancelled`, `cost_cap_reached`.

## Fulfillment status machine

```mermaid
stateDiagram-v2
    [*] --> pending : snapshot created
    pending --> awaiting_artwork : production artwork not ready
    awaiting_artwork --> pending : production artwork ready
    pending --> awaiting_approval : manual gate enabled
    awaiting_approval --> submitting : operator approves
    pending --> submitting : payment confirmed and gate disabled
    pending --> submitted_manually : operator records external order (P1)
    submitting --> submitted : provider accepted (external_order_id)
    submitting --> submission_failed : provider rejected (terminal)
    submission_failed --> submitting : operator resubmits after fix
    submitted --> in_production : provider status
    submitted_manually --> in_production : operator update
    in_production --> shipped : provider status + tracking
    submitted --> cancelled : cancellation within window
    submitted_manually --> cancelled
    shipped --> [*]
    cancelled --> [*]
```

## Value objects

| Value object | Validation |
| --- | --- |
| `DogName` | Per-template max length, allowed character set (Latin incl. Polish diacritics by default), trimmed, no control characters |
| `TemplateVersion` | Positive integer, immutable once published |
| `Checksum` | SHA-256 hex, computed over stored bytes |
| `PrintArea` | Width/height in mm plus pixel canvas; validated against product print spec |
| `Attempts` | Bounded by template or global limit |
| `RetentionPolicy` | Durations per asset type and design status; pure decision function |
| `Money` | Provider cost with currency; never floats in persistence |

## Retention policy (initial, to be confirmed in O1/O2)

| Subject | Condition | Keep for |
| --- | --- | --- |
| Upload not attached to a design | — | 2 hours |
| Source photo | design never ordered | Normally 7 days from last mutating activity; **approve extends** (never shortens) `delete_after` to the design `expires_at` (~30d) so the freeze survives until E4/order. |
| Artwork and mockup previews | design never ordered | Same as source on approve: extend to design `expires_at` (GREATEST). Version-referenced artwork must outlive a 7d preview sweep. |
| Design row | never ordered | 30 days from create / last mutating activity (`POST`/`PATCH`, incl. **approve**), then `expired` and purged. `GET` does not slide `expires_at`. |
| Source photo | design ordered | until fulfilment `shipped` + 14 days |
| Approved and production artwork | design ordered | per legal/warranty policy (decision in O2). Until O2, any snapshot reference keeps the asset (`AssetsReferencedBySnapshots`) |
| Approved mockup and order thumbnail | snapshot row names `mockup_asset_id` or `thumbnail_asset_id` | same check (`AssetsReferencedBySnapshots`, E6a). A snapshot with both columns null protects neither |
| Snapshot row | always | with the order |
