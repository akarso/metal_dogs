# C3b: a retried design save returns the same design

Small change. Follows S2 (CR-50); lands before S3.

## Intent

When the answer to `POST /api/customizer/designs` is lost (a phone drops the connection after the server committed), the page retries. Today the retry gets `upload_already_attached`, the page uploads the photo again and creates a second design; the first stays on the server with nobody able to reach it. After C3b the retry gets the design it already created, and the customer never notices.

## Goals

- A create retried with the same upload, the same owner token and the same inputs returns the existing design (`200`, same id).
- The owner token is still 256 bits from a CSPRNG, and only `SHA-256` of its bytes is stored (ADR-0007). The CSPRNG is now the browser's (`crypto.getRandomValues`).
- The page's "may already be saved" message goes away: that path now succeeds.

## Non-goals

- Idempotency for clone or patch (same pattern, not needed by the page yet).
- An `Idempotency-Key` header, or any new column or migration.

## Anti-goals

- A retry that hands a design to someone who does not hold its token.
- A retry that silently keeps old texts when the customer changed them.

## Approaches

1. **The client mints the owner token** (picked by the user). It sends `owner_token` with the create; the server stores its hash. A retry whose upload is already attached loads the design that owns the upload, checks the token against its hash in constant time (`loadAuthorized`), compares the inputs and returns it. No schema change, no second secret.
2. A separate retry key, stored hashed, that rotates the token on replay: a migration and a second credential per design.
3. The server keeps an encrypted copy of the token for a short window: key management, and a stored secret the design avoids today.

## Decisions (builder calls, marked)

- **Wire:** optional `owner_token` in the create body: base64url without padding, exactly 32 bytes (what `HashOwnerToken` already checks). Missing → the server mints one, as today (other callers and tests keep working). Present but malformed → `400 bad_request`.
- **Replay:** taken only when a token was sent and the upload is already attached, either at the first lookup or as `ErrAssetBindConflict` from `CreateBound` (two requests racing). The owning design is `asset.OwnerRef`. It must authorize with the presented token (unknown, wrong token, expired → `upload_already_attached`, as today, so nothing leaks), and match the request: same template id, same validated texts, same tee colour. A mismatch → `upload_already_attached`. Replay returns `200` with the design view and the presented token as `owner_token`; a fresh create stays `201`. *(My call: `200` tells logs and tests a replay from a create.)*
- **Validation first:** template, texts and tee colour are validated before the replay lookup, as for a fresh create, so a replay cannot skip a check.
- **Page:** a new token is minted when an upload completes and lives with it (`uploaded = {photo, uploadId, ownerToken}`): every create for that upload sends the same token; a dropped upload means a new token. `upload_already_attached` now only happens when the customer changed texts after a lost answer: the page drops the upload and says "Zapisz ponownie, a wyślemy zdjęcie jeszcze raz" (the `photoExpired` wording); `designMaybeSaved` is removed. *(My call.)*
- **Docs:** ADR-0007 point 1 amended (who mints; the replay rule); `docs/architecture/api.md` create row and notes; CR-51; ROADMAP C3b entry.

## Left to the builder

Test names; where the replay helper lives in `application/design.go`; the token helper module on the page.
