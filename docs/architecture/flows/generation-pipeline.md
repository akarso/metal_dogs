# Flow: asynchronous generation pipeline

The pipeline runs inside the Shopanda worker as the `integration.sync.metaldogs.generate` job type ([ADR-0003](../../adr/0003-async-generation-pg-job-queue-polling.md)). Stages are separate functions so each can be tested with fixtures and swapped independently: input preparation, provider call, output validation, mockup composition.

## Swimlane

```mermaid
flowchart LR
    subgraph http[HTTP request]
        r1[Authorize by owner token]
        r2{Design in draft, generation_failed or preview_ready?}
        r3{attempts < limit, cost cap ok, no active job?}
        r4[Create GenerationJob queued, attempt n]
        r5[Design → generating]
        r6[Enqueue job in same transaction]
        r7[202 job_id]
    end

    subgraph worker[Worker · integration.sync.metaldogs.generate]
        w0[Lease job, set running, log correlation_id]
        w1[Load design, template at pinned version, source asset]
        w2[Prepare input: resize/normalize photo, reference pattern, prompt vN with texts]
        w3[Call ImageProvider with timeout]
        w4{Result}
        w5[Classify error]
        w6{Transient and attempt < max?}
        w7[Release to queue with backoff]
        w8[Job failed, terminal_reason]
        w9[Validate output]
        w10{Valid?}
        w11[Store artwork asset, checksum]
        w12[Compose mockup, store asset]
        w13[Job succeeded, record cost/latency]
        w14[Job failed, validation_failed]
    end

    subgraph design[Design state]
        d1[generating]
        d2[preview_ready]
        d3[generation_failed]
    end

    r1 --> r2 -- yes --> r3 -- yes --> r4 --> r5 --> r6 --> r7
    r2 -- no --> x1[409 invalid_transition]
    r3 -- no --> x2[429 limit_reached / cooldown or 503 unavailable]
    r6 -.-> w0 --> w1 --> w2 --> w3 --> w4
    w4 -- error --> w5 --> w6
    w6 -- yes --> w7 -.-> w0
    w6 -- no --> w8 --> d3
    w4 -- image --> w9 --> w10
    w10 -- yes --> w11 --> w12 --> w13 --> d2
    w10 -- no --> w14 --> d3
    r5 --> d1
```

## Stage contracts

| Stage | Input | Output | Pure? | Tested by |
| --- | --- | --- | --- | --- |
| Prepare input | source bytes, template, texts | `GenerationRequest` (normalized photo, reference, prompt text with version, parameters) | Yes (given bytes) | Unit with fixtures |
| Provider call | `GenerationRequest`, context with timeout | image bytes + provider metadata (cost, latency, model) or classified error | No | Contract tests with recorded fixtures; fake adapter |
| Validate output | image bytes, template output config, the job's ink | `ValidationResult` (codes) | Yes | Unit with fixture images per ink |
| Compose mockup | artwork bytes, mockup base for the job's ink, print area | preview PNG | Yes | Unit + worker (`generation/mockup.Compose`; `BasePNGFor(ink)`: white ink on the black tee, black ink on the white tee (G6), both embedded **80×100 placeholders** + `DefaultPrintArea()`; contain-scale, center, IHDR cap; `MaxPreviewEdge` 1024 when base is larger). Not production art (G5). Template print_area wiring still open. |
| Persist | assets, job, design | DB rows + storage objects | No | Feature tests on PostgreSQL + local storage |

## Error classification

| Provider outcome | Class | Job effect |
| --- | --- | --- |
| Timeout, 5xx, connection reset | transient | retry with backoff while `attempt < max_retries` |
| 429 / rate limited | transient | retry with provider-indicated delay if present |
| 4xx input rejected (unsafe content, unsupported image) | permanent | `failed` / `provider_rejected_input` |
| Auth/config error | permanent, **alert** | `failed` / `provider_error`; operator alerted |
| Output fails validation | permanent for this attempt | `failed` / `validation_failed`; customer may regenerate |
| Cost cap reached | pre-check | request rejected before a job exists |

Retries of the provider call are **internal to one `GenerationJob` attempt count** and bounded by configuration (`plugins.metaldogs.generation.max_retries`). Customer-initiated regenerations are separate jobs, bounded by `max_attempts_per_design`.

## Validation codes

| Code | Severity | Meaning |
| --- | --- | --- |
| `dimensions_mismatch` | error | Output does not match template canvas, or `OutputConfig` canvas edges are not both &gt; 0 (fail closed for partial cfg) |
| `not_monochrome` | error | Colour content above tolerance (max−min on **un-premultiplied 16-bit** RGB &gt; 16×0x101) when `OutputConfig.Monochrome`, on pixels with 8-bit alpha ≥ `MonochromeAlphaFloor` (16). Lower than the ink check's `InkAlphaFloor` on purpose: colour at alpha 16 still shows; fainter fringe is antialiasing bleed |
| `no_transparency` | error (G6; a warning in G3) | No pixel with alpha &lt; 0xffff (incl. tRNS). ADR-0010: the artwork is one ink on full transparency |
| `ink_mismatch` | error (G6) | More than 1% (`InkMismatchMaxFraction`) of ink pixels (8-bit alpha ≥ `InkAlphaFloor` 128; fainter antialiased edges often carry a dark matte and are not counted) are off the job's ink: white ink needs un-premultiplied `min(r,g,b) ≥ 191`, black ink `max(r,g,b) ≤ 64` (`InkTolerance` 64). An ink other than `white` / `black` also fails. Both constants are guesses until G1 calibrates them on real output |
| `blank_or_low_detail` | error | Solid pixels (alpha ≥ 128, any colour) cover less than `MinInkCoverage` (0.3%) or more than `MaxInkCoverage` (90%) of the canvas. Below catches a fully transparent image, a speck and faint or ghosted output; above, a solid or soft-edged flood that would print as a rectangle. 0.3% keeps thin line art (a 3px ring on 1024×1024 is about 0.5%). Both are guesses until G1 calibrates them |
| `decode_failed` | error | Not a valid / decodable PNG, or IHDR width/height ≤0 or &gt; `MaxCanvasDimension` (decode-bomb guard) |
| `name_ocr_mismatch` | warning (not emitted in G3) | Reserved for byte-reading OCR; G3 keeps `generation/ocr.NameHeuristic` on `name_check` only |

Codes are listed in this order: `dimensions_mismatch`, `not_monochrome`, `no_transparency`, `ink_mismatch`, `blank_or_low_detail`; the first one is the job's `error_code`. No check is a warning since G6.

Eval maps hard validation failure to sample `error_class=validation_failed` (aligned with job `terminal_reason`); do not reuse `rejected_input` (photo/prompt rejection). Generate request size is coupled to `output_config` canvas: domain rejects model WxH ≠ canvas when both are set; omitted model size / legacy parameters inherit canvas so Fake and OpenAI request the same dimensions Validate checks. File YAML omitted `monochrome` defaults to `true` (explicit `false` kept).

## Idempotency and concurrency guarantees

- `POST /generate` with the same `Idempotency-Key` for the same design returns the existing job.
- A partial unique index on `metaldogs_generation_jobs (design_id) WHERE status IN ('queued','running','validating')` guarantees at most one active job per design even under concurrent requests.
- Job handlers are idempotent: re-execution after a crash skips the provider when `artwork_asset_id` is already set; otherwise a single-winner claim from `queued`/`validating` (or an expired `running` lease) may re-call the provider. Platform enqueue uses the product `generation_job_id` as the queue row id so replay does not insert a second delivery.
- Status writes to the design happen in the same transaction as the job's terminal state.

## Production prepare (G5a; spec from config until P0)

After approve, the API enqueues `integration.sync.metaldogs.prepare_production_artwork` with payload `{design_version_id, design_id}` and platform job id = version id. Enqueue `MaxRetries` is 3 ([CR-36](../../cr-rounds/CR-36-g5a-production-artwork.md)). Approve does **not** call `Admin.Retry`. On PK conflict: leave done/failed/pending alone; reclaim cancelled → pending with `attempts=0` (`status='cancelled' AND type`); young processing left alone; stale processing → UPDATE to pending/`run_at` only (`status='processing'` + stale `updated_at` + type; **attempts preserved** so a zombie `Fail` cannot match the next dequeue); zero-row re-read success for pending/failed/done/young processing, error if still stale processing (type mismatch / clock skew). Reclaim of failed/cancelled may raise `max_retries` together with the attempts reset; stale processing never rewinds `attempts`. Skip enqueue when `production_status` is `ready`. Enqueue failure after the version commits → HTTP `503` with `version_id`.

`plugins.metaldogs.production_spec` absent: the handler returns `pending_spec`, sets `max_retries = attempts` so that delivery is the last, and leaves the version `pending`. A complete spec: read the approved artwork, fit it, Put the PNG under an `ObjectKey("production", …)` whose asset id is the UUID v5 of the version id, then one transaction inserts the asset and sets `ready` with checksum `sha256:<hex>`, only from `pending|preparing`. A version already `ready` returns done and writes nothing. Permanent fit failures (`too_small`, `aspect_mismatch`, `transparency_required`, `artwork_unreadable`) set `production_status=failed` and `production_failure_reason`, end that delivery, and leave a failed job. Storage or database errors retry and leave the version `pending` or `preparing`. After `ready`, `FillSnapshotProduction` runs; its error is logged and does not fail the job. Logs carry ids and the reason code, not object keys or image bytes.

## Observability

Every log line in the pipeline carries: `job_id`, `design_id`, `template_slug`, `template_version`, `attempt`, `provider`, `model`, `prompt_version`, `correlation_id`. Terminal lines add `duration_ms`, `cost`, `terminal_reason`. Never logged: image bytes, prompt text with customer data, signed URLs, provider raw payloads.
