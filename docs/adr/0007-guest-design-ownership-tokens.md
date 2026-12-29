# ADR-0007: Guest designs are protected by per-design capability tokens

- **Status:** Accepted (C3 / CR-13)
- **Date:** 2026-10-15
- **Accepted:** 2026-11-10
- **Amended:** 2026-12-28 (C3b / [CR-51](../cr-rounds/CR-51-c3b-create-retry.md): the client may mint the token; a retried create returns its design)
- **Related slices:** `C3`, `C4`, `C5`, `C6`, `E2`, `S2`, `S3`
- **Related ADRs:** [ADR-0002](0002-storefront-customizer-and-shopanda-checkout.md), [ADR-0004](0004-private-object-storage-signed-urls.md)

## Context

MVP has no customer accounts (out of scope unless required for sales). Shopanda supports guest checkout. `AGENTS.md` requires authorization on every design, job, and asset, including guest-owned resources, and the project description asks for "secure, hard-to-guess tokens for guest designs".

## Decision

1. `POST /api/customizer/designs` returns, **once**, an `owner_token`: 256 bits from a CSPRNG, base64url. The server stores only `SHA-256(owner_token)`.
2. Every design-scoped request (`GET/PATCH /designs/{id}`, `/generate`, `/generation-jobs/{id}`, `/approve`, `/add-to-cart`) must present the token in `Authorization: Bearer <owner_token>`. Mismatch or unknown design → `404` (not `403`, to avoid confirming existence).
3. Generation job lookups are authorized through the owning design's token.
4. The customizer stores `design_id` + token in `sessionStorage` (cleared when the tab closes) and offers "continue later" only if a slice adds email-based recovery; no token in URLs.
5. When the design is added to the cart, the cart hook verifies the token; from then on, the **cart session** owns the line and Shopanda's checkout authorization applies. The order snapshot does not depend on the token.
6. If customer accounts are introduced (`X4`), `customer_id` is set on the design at creation when the customer is logged in, and either the token or the session authorizes; tokens are not removed.
7. Tokens are never logged; the hash is never returned.

### Amendment C3b (2026-12-28): client-minted token and create retry

The answer to a create can be lost after the server committed (a phone drops the connection). The server cannot send the token again: it keeps only the hash. So the client may mint it instead:

- `POST /designs` takes an optional `owner_token`: 32 bytes from the client's CSPRNG (`crypto.getRandomValues` in the customizer), base64url without padding. Anything else is `400 bad_request`. Without it the server mints one, as in point 1. Either way only `SHA-256` of the bytes is stored.
- When the upload is already attached (at the first lookup, or as a bind conflict from a racing request), the create is a **replay** only if the presented token authorizes the design that owns the upload (constant-time hash compare, not expired) and the template, upload, validated texts and tee colour are the same. Then the design is returned with `200`. Otherwise `422 upload_already_attached`, exactly as before, so a retry never reveals whether, or to whom, an upload belongs.
- The replayed design must still be `draft`: a replay answers a lost create, and a design that moved on was reached with its id.
- The customizer mints a new token for every upload and sends it with every create for that upload. The token lives in page memory until the save succeeds, so this covers a retry **on the same page**; a reload or a discarded tab loses it (S3 adds the pending create to `sessionStorage`).
- Clients MUST mint the token with a CSPRNG. The token is a bearer secret in the request body: nothing may log request bodies on this route (the platform access log records method, route pattern and status only; no Go code in the platform or plugin logs bodies, checked 2026-12-29). This repo ships no reverse proxy or load balancer config; **before launch**, whatever fronts production (proxy, load balancer, WAF) must be checked not to log request bodies, and the result noted here.

A weak client token only weakens that client's own design. The server cannot measure entropy; it checks the length.

Rejected for C3b: a separate retry key that rotates the token (a migration and a second credential per design); keeping an encrypted copy of the token (key management, a stored secret).

## Alternatives considered

| Alternative | Why not |
| --- | --- |
| Tie designs to the Shopanda guest session cookie | Couples the plugin to session internals; breaks when the cookie resets mid-flow; harder to test |
| Unguessable design ids only | An id in a log line or URL becomes a credential |
| Require accounts | Out of scope; hurts conversion |
| Signed JWT per design | More machinery for the same guarantee; stateless revocation not needed |

## Consequences

- Positive: simple, stateless on the client, auditable, independent of Shopanda session internals.
- Negative: losing the tab loses the design unless resumed from storage. Acceptable for MVP; mitigation via `sessionStorage` and retention window.

## Compliance

- Feature tests: missing/wrong token → `404`; token in query string rejected; token never appears in logs (log capture assertion — follow-up if access-log harness lands).
- Unit test: token entropy ≥ 256 bits (32 CSPRNG bytes); only hash persisted.
- C3b: `application/create_replay_test.go` (client token stored as its hash; malformed `400`; replay only with the owning design's token and the same inputs; expired refused; bind-conflict path); `adapters/postgres/design_create_replay_test.go` (eight concurrent creates with one token make one design); `storefront/test/token.test.js`.
- At pin `a411c970`, `storefront.AuthMiddleware` parses every Bearer. An owner token has no dots, so `parser.Parse` returns `ErrNotCustomerToken` and the request continues as the storefront session or a guest. A Bearer with two dots that fails signature or expiry is `401` (the session cookie is not consulted). Covered by `httpapi/designs_test.go` (`parser.last` is the owner token) and `storefront/auth_middleware_test.go`.
