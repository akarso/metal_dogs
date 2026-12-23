# ADR-0005: Approval freezes a `DesignVersion`; orders carry an `OrderDesignSnapshot`

- **Status:** Accepted for `DesignVersion` / approve (`C6`, CR-16). `OrderDesignSnapshot` is implemented in E4a (CR-32, 2026-11-23). E4b (CR-34, 2026-11-23) binds `adapters/hostorders` to `Host.Orders()` when `plugins.metaldogs.order_snapshot.enabled` is true. That flag still defaults to false. E6a (CR-37, 2026-11-24) stores the approved mockup and a thumbnail on the snapshot: see amendments below. C8 (CR-48, 2026-12-22) adds `tee_colour` to the version and the snapshot
- **Date:** 2026-10-15 (Accepted C6 portion 2026-11-10; snapshot portion 2026-11-23; order source 2026-11-23; thumbnail columns 2026-11-24)
- **Related slices:** `C6`, `G5`, `E2`, `E4a`, `E4b`, `E5`, `E6a`, `O2`
- **Related ADRs:** [ADR-0006](0006-design-and-job-status-model.md), [ADR-0009](0009-pod-provider-and-catalog-modelling.md)

## Context

Project principle 4: every order is bound to an immutable version of the approved design; later template changes must not alter an existing order. `AGENTS.md`: persist the exact approved artwork, configuration, and checksum with the order snapshot; keep preview separate from production artwork. Shopanda (verified) copies extension-field values from cart to order at checkout and creates immutable orders.

## Decision

1. **Approval creates a `DesignVersion`** (append-only): approved artwork asset id + SHA-256, template id + version, texts, provider, model, prompt version, generation parameters, approved-at. A design has at most one approved version; approving again is idempotent and returns it.
2. After approval the design is **immutable**: no text edits, no photo replacement, no regeneration. "Change it" clones the design into a new draft with a new owner token.
3. Production artwork is prepared **asynchronously from the approved version** (`integration.sync.metaldogs.prepare_production_artwork`) and attached to the `DesignVersion` with its own checksum. Preview assets are never used for production.
4. The cart line carries only `metaldogs.design_id`. Shopanda order items have no id of their own. The line key is `(order_id, variant_id)`, the same pair core uses for `order_item` extension values. **At order creation**, the plugin creates one `OrderDesignSnapshot` per custom-tee line that **copies** the version's identifying data (not just a foreign key): artwork asset id and checksum, production asset id and checksum (nullable until ready), template slug and version, texts, provider, model, prompt version, variant SKU. The snapshot's unique key is that pair. This decision called the key `order_line_id`; the stored key is the pair, not a single column. A line with no `metaldogs.design_id` is skipped. A value that is not a string fails the read. The write is E4a. E4b reads the field from `Host.Orders()` after the pin copies it and publishes `order.created`. The flag stays off until M3 turns it on.
5. Assets referenced by a snapshot are excluded from retention until the fulfilment record is `shipped` plus the grace period; approved and production artwork retention after that is a policy decision in `O2`.
6. Templates are versioned; publishing a changed template increments the version. In-flight designs keep their pinned version; nothing is migrated.

## Amendment (E6a): mockup and thumbnail on the snapshot

On insert the snapshot also stores `mockup_asset_id` and `thumbnail_asset_id` (migration `018`). Both are set or both are null. The append-only trigger refuses a later change. `AssetsReferencedBySnapshots` treats both ids as referenced assets. A missing mockup does not block the snapshot. [CR-37](../cr-rounds/CR-37-e6a-order-thumbnail.md).

## Amendment (C8): tee colour on the version and the snapshot

`DesignVersion` and `OrderDesignSnapshot` gain `tee_colour` (`black` | `white`, nullable; migration `020`). Approve copies it from the design, and the snapshot copies it from the version. Both append-only trigger functions are replaced in `020` so the column is frozen with the others. Rows written before C8 have null, which reads as a black tee (white ink). [CR-48](../cr-rounds/CR-48-c8-colour-pair-bottom-title.md).

## Alternatives considered

| Alternative | Why not |
| --- | --- |
| Reference the design row from the order and read it live | Design can be deleted or expire; template could change; violates principle 4 |
| Store artwork bytes inside the order | Shopanda order is core schema; plugin must not mutate it; bytes belong in object storage |
| Snapshot at cart time | Cart is mutable and may be abandoned; order creation is the commitment point |
| Prepare production artwork at order time only | Delays fulfilment and surfaces spec failures after payment; preparing at approval gives time to fix |

## Consequences

- Positive: orders are fully self-describing; template catalogue evolves freely; operator can reproduce or diagnose any ordered artwork.
- Negative: data duplication between version and snapshot. Accepted deliberately for durability.
- Negative: an approved design cannot be tweaked. Mitigation: clone flow; clear UI copy before approval.

## Compliance

- Unit tests: `DesignVersion` and `OrderDesignSnapshot` have no setters; approve-from-non-`preview_ready` rejected; second approve returns the same version id.
- Feature test: publish a new template version after an order; snapshot and signed artwork unchanged (checksums equal).
- Feature test: duplicate `order.created` delivery produces one snapshot.
