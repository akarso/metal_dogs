# CR-46: S1 shell and gallery

- Closed: 2026-12-22
- Slices: S1
- Milestone progress: M2 → C1, C2, C3, C4, G3 and S1 done; C5 and G4 partial; C8, S2, S3, S4, G2b, G6, O1 open

## What shipped

Three PRs, all dark by default:

1. **Template title** (PR #72). Templates carry `title` as a language map (`pl` required, at most 60 characters). Migration `019` adds `metaldogs_templates.title jsonb NOT NULL DEFAULT '{}'`. The title is part of the content hash, so a title edit is a new version. The public templates API returns the Polish title, or the slug for rows loaded before `019`.
2. **Serving and gate** (PR #73). Package `storefront` embeds the page; `cmd/api` passes it with `metaldogs.WithCustomizerFiles`. The plugin serves `GET /customize` (NoCache, which covers the subtree) and `GET /customize/{path...}`. Gate:
   - `customizer_public` true: everyone.
   - Otherwise `?preview=<customizer_preview_token>` (at least 32 URL-safe characters): sets `md_customizer_preview` (SHA-256 hex, `Path=/customize`, `HttpOnly`, `SameSite=Lax`, `Secure` from the platform's proxy-aware check) and answers `303` without the token. In public mode the parameter is stripped the same way, without a cookie.
   - A valid cookie also passes; a stale link with a valid cookie still loads.
   - Everything else, including directories, traversal and missing files, is `404` `{"error":"not_found"}`.
   - Every response carries the page CSP (`default-src 'self'; img-src 'self' data:` … `form-action 'self'`) and `nosniff`. The spec's `img-src https:` was dropped in PR #74: the page loads no images yet, and C1b adds only the storage host.
   - A bad preview setting closes the page only and logs `metaldogs.customizer_page.disabled`; the plugin keeps its API, cart hooks and jobs.
   - The deviation checker ignores `storefront/` and fails if the pin ever gains one.
3. **The page** (PR #74). Mobile-first dark page: genres sorted by Polish label, gallery of placeholder cards with title and photo badges, one selection with "Zmień", loading / error with retry / empty states, `sessionStorage` state reconciled with the list. The template request times out after 10 s into the error state, body download included (with an `AbortController` fallback where `AbortSignal.timeout` is missing). Browser floor: Safari 15.4, Chrome 93, Firefox 92 (`storefront/README.md`). Rows without an `id` or `genre` are dropped, with a console warning that gives only the count. All strings in `js/copy.pl.js`. ADR-0002 Accepted.

**Ruling (builder call, spec silent):** browsing another genre keeps the chosen design; the "Wybrano: …" box stays and "Zmień" is the only way to clear it. On reload the open genre is restored as it was; if that genre is gone, the chosen design's genre opens. Pure functions `selectGenre`, `selectTemplate`, `clearTemplate` and `reconcile` in `js/state.js` hold these rules and are unit-tested.

## Verification results (verify-items resolved)

| Item | Result |
| --- | --- |
| How `/customize` is served (ADR-0002 decision 1) | Plugin public route, files embedded from `storefront/` |
| Frontend test tooling (ROADMAP §testing) | Node built-in runner, no npm; `go test ./storefront/` runs it (reads the node test files so the Go result cache cannot skip an edit under `test/`); needs Node 22.7+; CI `unit` job has latest Node 22 |
| Manual page check | 2026-12-22, headless Chrome over CDP at 390×844, five templates loaded and published locally, `?preview=<token>`: token stripped by `303`; genres Black metal, Death metal, Punk, Thrash metal; gallery empty until a genre; badges as specified; choosing marks the card and shows "Wybrano: …"; reload restores; "Zmień" clears; only same-origin requests; no console errors. Second run (same setup, first templates request failed through CDP `Fetch.failRequest`): "Brak połączenia…" with retry shown and genres hidden; retry loads the four genres; a Punk design stays chosen with Thrash metal open, and both survive reload; served CSP has `img-src 'self' data:` |
| Manual gate check | 2026-12-22, `./app serve`: no token `404`; token `303` + cookie; cookie `200`; wrong token `404`; `no-store`, CSP, `nosniff` present; bad token: page `404`, API `200`, warning logged, token not in the log |
| Behind a real https proxy | Not checked |
| Check list (each PR) | `scripts/ci/unit.sh`, ImportBoundary, DSN suite, deviation check (14 paths), product-docs links, docs-policy: exit 0 |

## Tests added

- Domain: title validation table, hash changes with title, trimming.
- Postgres (DSN): title round trip, published title.
- HTTP: list title, slug fallback; customizer gate table (public, preview `303`, cookie, stale link, wrong token and cookie, empty token, HEAD, Range, `index.html` redirect, directory, traversal, missing; CSP and nosniff on every row); Secure from the request.
- Plugin: routes with and without files and when disabled; NoCache prefix covers `/customize`; a bad setting closes the page only.
- Settings: `customizer_public`, token length and URL-safe characters, no value in errors.
- Storefront Go: embedded files include page assets and exclude tests.
- Storefront node: `api` (timeout signal, stalled request, dropped rows), `catalog`, `state` (throwing storage, genre switch keeps the design, reconcile), no external URLs including `//host` (recursive over `js/` and `css/`), render safety (no HTML or code sinks in any `js/` module; `index.html` has no inline script, style, handlers or `javascript:`).
- Storefront Go: Node 22.7+ guard (`nodeAtLeast` table); the node test re-runs when a file under `test/`, `js/` or `css/` changes or is added (checked by hand: a broken and a new failing file both FAIL instead of `(cached)`).
- Not covered by automated tests: `main.js` DOM wiring (rendering, focus, section visibility). It was checked by the two browser runs above; a DOM test needs a browser or jsdom, which the no-npm rule excludes. The S2 page smoke E2E covers it.
- No E2E: moved to S2.

## Flags / migrations / rollback

- `plugins.metaldogs.customizer_public` (default false), `plugins.metaldogs.customizer_preview_token` (no default). Production serves `404` at `/customize`.
- Migration `019` is expand-only (new column with a default). After deploy, load and publish each template again so its title appears; until then the API shows the slug.
- Rollback: turn `customizer_public` off or unset the token (restart); revert the PRs. The column can stay.

## Documentation updated (checklist pasted)

- [x] `docs/ROADMAP.md`: S1 done and rewritten to what shipped; new proposed slice C1b (thumbnails) in M3 and the graph (`C1 --> C1b`, `C1b --> S6`); S2 gains the page smoke E2E; test tooling line.
- [x] Architecture: `architecture/overview.md` (serving decision, ignored trees, deviation table, register line); `architecture/domain-model.md` (title). No new flow.
- [x] API contract: `architecture/api.md` (`title` and fallback). `/customize` is a page, not API; documented in `plugins/metaldogs/README.md`.
- [x] ADRs: ADR-0002 Accepted with decision 1 and compliance filled in; index row.
- [x] Runbooks: template publishing (title, `019` rollout); local development (preview link, bad-setting warning).
- [x] READMEs: `storefront/README.md`, `plugins/metaldogs/README.md` (customizer page section), `AGENTS.md` (storefront test commands). `docs/README.md` unchanged.
- [x] Tests: listed above; review findings fixed with tests that failed first.
- [x] Safe delivery: above.
- [x] Privacy/cost review: the preview token is never logged, echoed in errors, stored in the cookie, or left in the address bar after the first request; a reverse proxy that logs raw URLs records that first request. No personal data. `/api/customizer/*` stays ungated as before; cost caps and rate limits (O3, O4) must land before a paid generation provider is turned on.
- [x] Round record written and linked from the log.

## Follow-ups filed

- C1b template thumbnails, required before `customizer_public` is on in production.
- S2 page smoke E2E (headless browser, fake provider).
- C1b adds the storage host to `img-src` (not all of `https:`).
- Before `customizer_public` goes on: `/customize` assets are `no-store` (the NoCache prefix covers the subtree), so every visit downloads the page files again. Decide on cache headers for `js/` and `css/` (with versioned names) at launch.
- S6 (from the second PR 3 review): every click rebuilds all genre and card buttons, so focus is restored by hand and screen readers may re-read the group; update `aria-pressed` and classes in place.
- S6: when the chosen design belongs to another genre than the open one, it is not visible in the gallery, and "Zmień" moves focus to the first card of the open genre.
- The browser floor (Safari 15.4, Chrome 93, Firefox 92) is derived from the JS features used, not tested on those browsers; it stays unconfirmed until the S6 device check. On Chrome 93–97 `AbortController.abort(reason)` ignores the reason, so a fallback timeout surfaces as `AbortError` instead of `TimeoutError` in `ApiError.cause` (the page still shows the network message and retry).
- The dropped-rows console warning appears on every load while bad rows exist, also for public visitors once `customizer_public` is on (count only, no row data); consider limiting it to preview mode at launch.
- The safety scans are tripwires by name and pattern (`window["eval"]`, dotless `//localhost` get past them); the CSP is the real control.
- Minor duplication: `<title>` lives in `index.html` (no-JS fallback) and `copy.pageTitle`; the slug fallback for a missing title is in both the API and `api.js`.
- Deferred review minors: duplicate title keys after trimming hash at random (malformed file only); no test pins an HTML title through store and API; one redundant trim in the API; `Validate` does not require trimmed titles on directly built templates; the plugin-disabled route test depends on the registry counting a disabled plugin as failed; a bad preview setting is only a startup warning, not shown in admin health.
- For S6 (from the PR 3 review): retry moves focus to `<body>`; the status live region is `display:none` while empty, so the first "loading" message may not be announced; `#selection` has an unused `tabindex="-1"`; the card button changes both its label and `aria-pressed`.
- Upstream Shopanda: `TestCacheAdminUI_Node` and the other admin node tests have the same `go test` result-cache gap that this round fixed in `storefront/node_test.go`.
