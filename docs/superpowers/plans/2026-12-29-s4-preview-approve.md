# S4 Preview and approve Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Show the artwork and the mockup, regenerate within the budget, approve as final, lock the approved view, and let the pictures past the CSP in production.

**Architecture:** One plugin setting feeds the page CSP. The page reads the preview links from the design GET, renders two labelled figures in the progress view, and adds approve with an inline confirmation.

**Tech Stack:** Go (plugin settings, page handler), vanilla ES modules, Node test runner, headless Chrome smoke.

**Spec:** `docs/superpowers/specs/2026-12-29-s4-preview-approve-design.md`

## Global Constraints

- CSP stays `default-src 'self'`; `img-src 'self' data:` plus `https://<host>` per configured host, never `https:`.
- Text with `textContent` only; no `https://` literal in `js/`, `css/`, `index.html`.
- Every string in `copy.pl.js` (Polish).
- Approve is never sent without the confirmation step.

## Review Focus

- A preview link that expired (60 s) before the image loaded → one refresh, then a visible retry, no loop.
- A link that is neither a same-origin path nor `https:` is not used as an `src`.
- Double press on "Tak, zatwierdzam" sends one approve.
- Approve `503` after commit → retry succeeds (idempotent) and ends approved.
- `media.storage: s3` without hosts → page closed and logged; local media without hosts → page open.

---

### Task 1: Image hosts setting and CSP

**Files:** `plugins/metaldogs/settings.go`, `plugins/metaldogs/plugin.go` (`mountCustomizerPage`), `plugins/metaldogs/httpapi/customizer_page.go`, tests in `settings_test.go`, `customizer_routes_test.go`, `httpapi/customizer_page_test.go`.

**Interfaces:** `CustomizerSettings.ImageHosts []string`; `CustomizerGate.ImageHosts []string`; `httpapi.CustomizerCSP(hosts []string) string`.

- [ ] Tests: parse `" Bucket.s3.eu-central-1.amazonaws.com , cdn.example.com"` → two lower-cased hosts; refuse `https://x.com`, `x.com:443`, `x.com/p`, `*.x.com`, `localhost`, `a b.com`. CSP with hosts = base with `img-src 'self' data: https://a.com https://b.com`; without hosts unchanged. `media.storage` s3 + no hosts → page closed + log; s3 + hosts → open; local + none → open.
- [ ] Implement; run `go test ./plugins/metaldogs/ ./plugins/metaldogs/httpapi/`.
- [ ] Docs: plugin README, `configs/config.example.product.yaml`, runbook if it names the CSP.
- [ ] Commit.

### Task 2: API: preview links and approve

**Files:** `storefront/js/api.js`, `storefront/test/api_generation.test.js`.

**Interfaces:** `getDesign` adds `artworkUrl`, `mockupUrl` (validated, else `""`), `approvedVersionId`; `approveDesign({designId, ownerToken})` → `{status}` (`200`).

- [ ] Tests: links mapped; `//evil`, `javascript:x`, `http:` URL dropped; approve sends Bearer, POST, no body; errors carry `code`.
- [ ] Implement; commit.

### Task 3: Preview, regenerate, approve, approved view

**Files:** `storefront/js/progress.js`, `copy.pl.js`, `css/customizer.css`, `test/progress.test.js`, `test/copy.test.js`, `test/fakedom.js` if `<img>` events need it.

- [ ] Tests: ready view shows two figures with labels and `src`s; image error refreshes once, second error shows the retry; regenerate with new key and countdown; no attempts → no button; approve needs the confirmation, one request on double press; `200` → approved view, focus heading; `409` re-reads; `503` keeps the confirmation with an error, retry works; `422` offers regenerate; reload of `approved` / `ordered` shows the approved view.
- [ ] Implement; commit.

### Task 4: Smoke and docs

- [ ] Smoke: after the ready view, both images `naturalWidth > 0`; approve via confirmation; approved view after reload.
- [ ] Docs: storefront README, ROADMAP S4 DONE, CR-53 + index.
- [ ] Full check list; commit.
