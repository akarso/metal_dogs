# Change-request rounds

A **CR round** is a closed change-request round: one or more roadmap slices that were reviewed, merged, and deployed (or confirmed deployable dark) together. Closing a round is the moment the documentation set is brought back in sync. Nothing is "done" in the roadmap until the round that contains it is closed and logged here.

## Lifecycle

```mermaid
flowchart LR
    plan[Pick slices from ROADMAP respecting dependencies]
    impl[Implement with tests at each boundary]
    review[Code review: contracts, tests, safe-delivery rules, docs touched]
    deploy[Merge and deploy dark / enable flag]
    verify[Verify in staging/prod: health, queue, E2E with fake provider]
    close[Close round: run closure checklist, write CR-NN record]
    plan --> impl --> review --> deploy --> verify --> close --> plan
```

## Closure checklist

Run at the close of every round; paste the completed checklist into the round record. A pin-only bump (Shopanda SHA, no product behaviour change) does not paste it. The record keeps conflict resolution and the upstream range, and the log links the file. CR-23, CR-25, CR-27, and CR-28 use that shape.

- [ ] `docs/ROADMAP.md`: slices marked closed; dependency changes; §1 verify-items updated with results.
- [ ] Architecture diagrams updated for every touched boundary: `architecture/overview.md` (context, containers, modules), `architecture/domain-model.md` (ER, state machines, retention), `architecture/flows/*` (swimlanes and sequences). New flows get a new file.
- [ ] API contract (`architecture/api.md`, created in `C1`) matches the deployed handlers: paths, DTOs, error codes, limits.
- [ ] ADRs: each decision taken in the round has an ADR (new, or an existing Proposed one moved to Accepted with its pending fields filled); superseded ADRs marked.
- [ ] Runbooks: every new job type, scheduler task, external dependency, flag, or failure mode has a runbook or an update; `TBD (slice)` placeholders for commands that landed in this round are replaced with the real commands.
- [ ] READMEs: `docs/README.md`, `plugins/metaldogs/README.md`, `storefront/README.md`, and `AGENTS.md` (real build/test/lint commands) are current.
- [ ] Tests: the record lists unit, feature, contract, and E2E coverage added, and the regression test for every bug fixed.
- [ ] Safe delivery: flags, migrations (expand/contract), rollback path recorded.
- [ ] Privacy/cost review: no new logging of personal data or URLs; cost controls unchanged or documented.
- [ ] Round record `CR-NN-<slug>.md` written using the structure below and linked from the table.

## Round record structure

```markdown
# CR-NN: <slug>

- Closed: YYYY-MM-DD
- Slices: F1, F2, ...
- Milestone progress: M0 → 4/6 slices

## What shipped
## Verification results (verify-items resolved)
## Tests added
## Flags / migrations / rollback
## Documentation updated (checklist pasted)
## Follow-ups filed
```

## Log

| Round | Slices | Milestone | Record |
| --- | --- | --- | --- |
| CR-00 | roadmap bootstrap (documentation only) | — | [`CR-00-roadmap-bootstrap.md`](CR-00-roadmap-bootstrap.md) |
| CR-01 | F0 Shopanda baseline (+ F0-fix docs/CI contract) | M0 → 1/6 | [`CR-01-f0-shopanda-baseline.md`](CR-01-f0-shopanda-baseline.md) |
| CR-02 | F1 plugin skeleton behind flag | M0 → 2/6 | [`CR-02-f1-plugin-skeleton.md`](CR-02-f1-plugin-skeleton.md) |
| CR-03 | F2 CI & PostgreSQL test harness (merged; billing-only CI gate) | M0 → 3/6 merged | [`CR-03-f2-ci-postgres-harness.md`](CR-03-f2-ci-postgres-harness.md) |
| CR-04 | F3 observability (Shopanda platform + MD facade) | M0 → 4/6 | [`CR-04-f3-observability.md`](CR-04-f3-observability.md) |
| CR-05 | F4 private object storage (AssetStore + local shim) | M0 → 5/6 | [`CR-05-f4-private-object-storage.md`](CR-05-f4-private-object-storage.md) |
| CR-06 | Shopanda pin absorb `a8cbcb18` (#568/#570/#571) | M0 pin current | [`CR-06-shopanda-pin-a8cbcb18.md`](CR-06-shopanda-pin-a8cbcb18.md) |
| CR-07 | G0 offline eval harness (`metaldogs:eval` + fake provider) | M1 → 1/3 | [`CR-07-g0-eval-harness.md`](CR-07-g0-eval-harness.md) |
| CR-08 | G1 OpenAI spike scaffold (exit gate open) | M1 scaffold | [`CR-08-g1-provider-spike-scaffold.md`](CR-08-g1-provider-spike-scaffold.md) |
| CR-09 | G2 template format v1 (draft loader; nothing published) | M1 → G2 done | [`CR-09-g2-template-format.md`](CR-09-g2-template-format.md) |
| CR-10 | G3 output validation (`generation/validate` + eval wire) | M2 → G3 done | [`CR-10-g3-output-validation.md`](CR-10-g3-output-validation.md) |
| CR-11 | C1 templates read API (list + get published DTOs) | M2 → C1 done | [`CR-11-c1-templates-read-api.md`](CR-11-c1-templates-read-api.md) |
| CR-12 | C2 uploads (`POST /uploads` + `metaldogs_assets`) | M2 → C2 done | [`CR-12-c2-uploads.md`](CR-12-c2-uploads.md) |
| CR-13 | C3 designs + ownership tokens | M2 → C3 done | [`CR-13-c3-designs.md`](CR-13-c3-designs.md) |
| CR-14 | C4 generate job + status polling | M2 → C4 | [`CR-14-c4-generate.md`](CR-14-c4-generate.md) |
| CR-15 | G4 mockup compose + C5 preview assets | M2 → C5 | [`CR-15-c5-preview-assets.md`](CR-15-c5-preview-assets.md) |
| CR-16 | C6 approve + DesignVersion freeze | M2 → C6 | [`CR-16-c6-approve.md`](CR-16-c6-approve.md) |
| CR-17 | C7 regeneration limits + cooldown | M3 → C7 done | [`CR-17-c7-regen-limits.md`](CR-17-c7-regen-limits.md) |
| CR-18 | E1 catalog product and variants | M3 → E1 | [`CR-18-e1-catalog.md`](CR-18-e1-catalog.md) |
| CR-19 | E2 cart line design attach | M3 → E2 | [`CR-19-e2-cart-design-attach.md`](CR-19-e2-cart-design-attach.md) |
| CR-20 | MIG1 cart path on pluginsdk | M3 cart SDK | [`CR-20-mig1-cart-pluginsdk.md`](CR-20-mig1-cart-pluginsdk.md) |
| CR-21 | UPG4 pin `fd4dd577` (00 through 05, including 00b–00g, 01b/01c, 03b) | M3 pin | [`CR-21-upg4-pin-7c982b00.md`](CR-21-upg4-pin-7c982b00.md) |
| CR-22 | MIG2 group A ticket 01 (logger, conflict, catalog literals, jobs.read, ids, enabled map) | M3 imports | [`CR-22-mig2-pluginsdk-group-a.md`](CR-22-mig2-pluginsdk-group-a.md) |
| CR-23 | UPG5 pin `ad14bd3a` (ticket 00) | M3 pin | [`CR-23-upg5-pin-ad14bd3a.md`](CR-23-upg5-pin-ad14bd3a.md) |
| CR-24 | MIG3a tickets 01–02 (price, currency, request id, isolated test DB). Baseline file still has the three vanished lines | M3 imports | [`CR-24-mig3a-sdk-group-b1.md`](CR-24-mig3a-sdk-group-b1.md) |
| CR-25 | UPG6 pin `647c6a2a` (ticket 00) | M3 pin | [`CR-25-upg6-pin-647c6a2a.md`](CR-25-upg6-pin-647c6a2a.md) |
| CR-26 | MIG3b tickets 01–04 (`pluginsdk.Plugin` + `Adapt`). Closed | M3 imports | [`CR-26-mig3b-pluginsdk-group-b2.md`](CR-26-mig3b-pluginsdk-group-b2.md) |
| CR-27 | UPG7 pin `4bff865b` (ticket 00) | M3 pin | [`CR-27-upg7-pin-4bff865b.md`](CR-27-upg7-pin-4bff865b.md) |
| CR-28 | UPG8 pin `d9ccc21c` (ticket 00) | M3 pin | [`CR-28-upg8-pin-d9ccc21c.md`](CR-28-upg8-pin-d9ccc21c.md) |
| CR-29 | UPG9 pin `72785f27` (ticket 00 bump; ticket 01 puts product files on the manifest and leaves seven deviations) | M3 pin | [`CR-29-upg9-pin-72785f27.md`](CR-29-upg9-pin-72785f27.md) |
| CR-30 | E3 checkout validation | M3 → E3 | [`CR-30-e3-checkout-validation.md`](CR-30-e3-checkout-validation.md) |
| CR-31 | UPG10 pin `c25f3e7e` (ticket 00; two-step merge through `40e0d571`) | M3 pin | [`CR-31-upg10-pin-c25f3e7e.md`](CR-31-upg10-pin-c25f3e7e.md) |
| CR-32 | E4a order design snapshot (closed). Platform gaps for E4b closed on pin `e062d4d3` ([CR-33](CR-33-upg11-pin-e062d4d3.md)); E4b closed in [CR-34](CR-34-e4b-order-source.md) | M3 → E4a | [`CR-32-e4a-order-design-snapshot.md`](CR-32-e4a-order-design-snapshot.md) |
| CR-33 | UPG11 pin `e062d4d3` (ticket 00; PR-1600, PR-1601, PR-1602). E4b closed in [CR-34](CR-34-e4b-order-source.md) | M3 pin | [`CR-33-upg11-pin-e062d4d3.md`](CR-33-upg11-pin-e062d4d3.md) |
| CR-34 | E4b order source adapter (closed) | M3 → E4b | [`CR-34-e4b-order-source.md`](CR-34-e4b-order-source.md) |
| CR-35 | E5 admin snapshot and artwork access (closed) | M3 → E5 | [`CR-35-e5-artwork-access.md`](CR-35-e5-artwork-access.md) |
| CR-36 | G5a production artwork pipeline (G5 open until P0) | M3 → G5 partial | [`CR-36-g5a-production-artwork.md`](CR-36-g5a-production-artwork.md) |
| CR-37 | E6a order thumbnail link | M3 → E6a | [`CR-37-e6a-order-thumbnail.md`](CR-37-e6a-order-thumbnail.md) |
| CR-38 | UPG12 pin `084d1206` (ticket 00; PR-1603). Shopper-visible `Design ID` accepted. E6b not done | M3 pin | [`CR-38-upg12-pin-084d1206.md`](CR-38-upg12-pin-084d1206.md) |
| CR-39 | UPG13 pin `7ab17606` (ticket 00; PR-1604, PR-1605, PR-1606). E6b and DID1 not done | M3 pin | [`CR-39-upg13-pin-7ab17606.md`](CR-39-upg13-pin-7ab17606.md) |
| CR-40 | DID1 hide `metaldogs.design_id` from shopper order surfaces | M3 | [`CR-40-did1-hide-design-id.md`](CR-40-did1-hide-design-id.md) |
| CR-41 | UPG14 pin `98d67491` (ticket 00; PR-1607). E6b not done in that pin | M3 pin | [`CR-41-upg14-pin-98d67491.md`](CR-41-upg14-pin-98d67491.md) |
| CR-42 | E6b order thumbnail on the confirmation email and the order pages. M4 stays open | M4 → E6b | [`CR-42-e6b-order-thumbnail-display.md`](CR-42-e6b-order-thumbnail-display.md) |
| CR-43 | P0 production-spec document and sample plan. Sample not ordered. Provider not chosen | P0 in progress | [`CR-43-p0a-production-spec.md`](CR-43-p0a-production-spec.md) |
| CR-44 | UPG15 pin `8072c0db` (shopanda#672–#1022). Checkout test harness gains `check_payment_method` and `quote_shipping` | M3 pin | [`CR-44-upg15-pin-8072c0db.md`](CR-44-upg15-pin-8072c0db.md) |
| CR-45 | Colour pairs and design texts: ADR-0010, slices G2b, G6, C8, E7 (document only) | M2 / M3 planning | [`CR-45-colour-pairs-and-texts.md`](CR-45-colour-pairs-and-texts.md) |
| CR-46 | S1 shell and gallery: template title, `/customize` gate, page; ADR-0002 Accepted; C1b proposed | M2 → S1 done | [`CR-46-s1-shell-gallery.md`](CR-46-s1-shell-gallery.md) |
| CR-47 | G2b per-ink prompts and typed design texts (top name, bottom title with options) in the template format; publish re-validates | M2 → G2b done | [`CR-47-g2b-design-texts.md`](CR-47-g2b-design-texts.md) |
| CR-48 | C8 design tee colour (migration `020`, ink on jobs, frozen on versions and snapshots) and checked bottom title with blocked words | M2 → C8 done | [`CR-48-c8-colour-pair-bottom-title.md`](CR-48-c8-colour-pair-bottom-title.md) |
| CR-49 | G6 validation per ink (`ink_mismatch`, `no_transparency` hard, blank as a solid-coverage band), per-ink fake, mockup on the matching tee | M2 → G6 done | [`CR-49-g6-per-ink-generation.md`](CR-49-g6-per-ink-generation.md) |
| CR-51 | C3b create retry: client-minted owner token; a retried create returns its design (`200`) instead of a second one | M2 → C3b done | [`CR-51-c3b-create-retry.md`](CR-51-c3b-create-retry.md) |
| CR-55 | S5 size and add to cart: sizes in the design's tee colour, add to cart, cart line "Projekt: <dog name>"; page smoke to `/cart` | M3 → S5 done | [`CR-55-s5-size-add-to-cart.md`](CR-55-s5-size-add-to-cart.md) |
| CR-54 | E7 tee colour variants: ten colour × size SKUs, colour read from the SKU, cart and checkout match the variant colour to the design | M3 → E7 done | [`CR-54-e7-tee-colour-variants.md`](CR-54-e7-tee-colour-variants.md) |
| CR-53 | S4 preview and approve: image hosts in the page CSP, the tee and the artwork labelled, regenerate, approve with confirmation, locked approved view | M2 → S4 done | [`CR-53-s4-preview-approve.md`](CR-53-s4-preview-approve.md) |
| CR-52 | S3 generation progress: start with a stored idempotency key, poll with backoff, resume after reload, pending create replayed, failure actions, change photo | M2 → S3 done | [`CR-52-s3-generation-progress.md`](CR-52-s3-generation-progress.md) |
| CR-50 | S2 design form: tee colour, dog name, bottom title, photo shrunk in the browser, upload with progress, create design; opt-in page smoke in headless Chrome | M2 → S2 done | [`CR-50-s2-design-form.md`](CR-50-s2-design-form.md) |
