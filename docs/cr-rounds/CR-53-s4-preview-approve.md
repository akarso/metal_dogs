# CR-53: S4 preview and approve

- Closed: 2026-12-29
- Slices: S4
- Milestone progress: M2 → C1, C2, C3, C3b, C4, G3, S1, G2b, C8, G6, S2, S3 and S4 done; C5 and G4 partial; O1 open

## What shipped

- **Pictures past the CSP** (the user's call: a config list, not bytes through the shop). `plugins.metaldogs.customizer_image_hosts`, comma-separated host names, adds `https://<host>` to the page's `img-src` for each one. Only host names are allowed: lower-cased, letters, digits, dots and hyphens, at least one dot; no scheme, port, path or wildcard. With `media.storage` `s3`, read through `Host.PlatformConfig`, the list is required. A missing or invalid list keeps the page closed and logs `metaldogs.customizer_page.disabled`, as a bad preview token does. Local media signs same-origin links and needs no hosts. Which host: on AWS without a custom endpoint, list only the form the bucket signs on: `<bucket>.s3.<region>.amazonaws.com` (virtual-hosted, the usual case), or `s3.<region>.amazonaws.com` for a bucket name with dots (path-style; that host also serves every other bucket in the region, so prefer a dot-free name); `amazonaws.com.cn` in `cn-*` regions. With a custom endpoint (MinIO, R2) list the endpoint's host; it must be https on port 443, because a host entry takes no port or scheme and the page drops `http:` links, so an `http://minio:9000` endpoint cannot show previews (use local media for development).
- **Preview.** "Podgląd gotowy" shows two labelled figures:
  - *Na koszulce*, the mockup, first;
  - *Grafika*, the artwork alone on the tee's colour, because it is ink on transparency.

  They stack on a phone and sit side by side from 40rem. A link is used only if it is a same-origin path or an `https:` URL. Links last 60 s: a picture that fails to load fetches fresh links once, then shows "Nie udało się wczytać podglądu" with "Wczytaj ponownie".
- **Regenerate.** "Wygeneruj ponownie (zostało: n)" appears while attempts remain, with the design's cooldown counted down. It asks first: the current artwork is replaced and cannot be brought back, and the confirmation shows how many attempts will be left. Focus goes to "Wróć". It then starts with a new key through S3's start and poll. With no attempts left the hint says this is the last version.
- **Approve.** "Zatwierdź projekt" opens an inline confirmation that the artwork cannot be changed. Focus goes to "Wróć", not to "Tak". "Tak, zatwierdzam" sends one request however often it is pressed. The answers are handled like this:
  - `200`: the approved view.
  - `409`: the page re-reads the design and follows it.
  - `422` `checksum_mismatch` / `payload_too_large`: "cannot be approved", with regenerate offered.
  - `404`: expired, as in S3.
  - Anything else: the confirmation stays with "Nie udało się zatwierdzić". Approving again is safe, because the server answers the same for an approved design.
- **Approved view**: the pictures and "Zacznij od nowa" only. `approved` and `ordered` designs show it after a reload.

**Rulings (builder calls):** in the [design](../superpowers/specs/2026-12-29-s4-preview-approve-design.md#decisions). Two found while building:
- The artwork frame takes the tee's colour. Black ink for a white tee would be invisible on the dark page. `getDesign` now reads `tee_colour`.
- The preview remembers the links it was given, not `img.src`. A browser reads `img.src` back as an absolute URL, and re-showing the design that the confirmation started from would otherwise reload the expired links.

## Final review

Fresh reviewer, 2026-12-29. No critical findings. Double press, `503` after commit, `404`, both pictures failing at once, start over during a refresh, CSP injection through the setting and the page gating all hold. Fixed, each with a test that failed first:

- **A refresh with the same links left broken pictures silent** (Important). Links signed within the same second are the same string, so nothing reloads and no second `error` comes. This is what happens with a wrong `customizer_image_hosts`, where the CSP blocks the image at once. Unchanged links after a refresh now count as a failure, and the page shows "Wczytaj ponownie".
- **A `409` on approve for a design still `preview_ready`** (Important) snapped back to the ready view with no word. The server gives this answer when the artwork is gone or its metadata is incomplete. The page now shows "Tej grafiki nie da się zatwierdzić" with regenerate. A design that moved on is still followed.
- **A slow refresh could put earlier pictures into a newer generation's view** (graded up from minor: the anti-goal is approving without having seen the artwork). Each set of pictures has its own round, a refresh answers only for its own, and a pending one no longer swallows the new pictures' failures.
- **A failed approve hid "this is final"** (graded up: the confirmation's point). The status keeps the statement, "Zatwierdzamy…" and "Nie udało się zatwierdzić" go in the hint, and focus returns to "Tak, zatwierdzam".
- **Host guidance** (graded up: an operator following it with a dotted bucket name or MinIO gets no pictures). The docs now say which single AWS form to list and the custom-endpoint limits.

Deferred (minor):

- Leaving the confirmation restarts the regenerate countdown from the design's `retry_after` as read, so the button can stay disabled up to that long again.
- The approve-refused view with no attempts left keeps the failure heading and the "wygeneruj ponownie" text beside "nie ma już kolejnych prób".
- "Wczytaj ponownie" removes itself when pressed, which drops focus. `#preview-status` is inserted already filled, which some screen readers do not announce. The confirmation has no `aria-describedby`. S6 covers screen readers.
- `previewUrl` checks `//` on the trimmed string, but the URL parser drops tabs and newlines (`"/\t/evil"`). The CSP still blocks any unlisted host.

## PR review (2026-12-29)

One blocker, fixed with tests that failed first:

- **Approve with no artwork on screen** (blocker). The buttons did not know whether the pictures loaded, so a wrong `customizer_image_hosts` left "Zatwierdź" live beside "Nie udało się wczytać podglądu". Each picture now has its own state (loading, loaded, failed), and "Zatwierdź projekt" and "Tak, zatwierdzam" are enabled only while the artwork picture has loaded. The mockup does not gate approve: the artwork is what gets printed.

Also fixed:

- **A refresh follows the design.** If fresh links come back for a design that is no longer in the status the pictures were shown for (for example generating, started from another tab), the page resumes from the design. A `404` goes to the expired flow.
- **Per-picture "unchanged".** A failed picture whose own link came back the same is failed, whatever the other link did.
- **A missing mockup link** after a refresh hides the mockup instead of showing the failure for good; the server omits it when the job has none.
- **`429` on approve** holds "Tak, zatwierdzam" for `retry_after` (at least 1 s). A fault in the page during approve is logged with `console.error`.
- **Host advice:** list only the form the bucket signs on; the path-style host lets in every bucket in the region.

Not changed:

- **Logging signing failures** would not catch a wrong host. S3 presigning is computed locally and succeeds for any host setting; it is the browser's CSP that blocks the picture.

Moved to ROADMAP O4 as hard gates before `customizer_public`:

- **Approve pinned to the artwork shown.** Two tabs on one design (a duplicated tab copies `sessionStorage`): regenerate in one, approve in the other, and the server approves the newer artwork. Fixing it changes the approve contract: the design answer names its artwork and approve sends it back, `409` on a mismatch.
- **Check the image host.** A health check that signs a probe key and compares its host with `customizer_image_hosts`. Until then, one smoke against an https S3 endpoint before turning the page on.

Second PR review (2026-12-29): no blockers. Fixed, each with a test that failed first:

- **A stale refresh acted before its round was checked.** The previous fix followed the design inside the fetch, before the preview knew whether the answer still belonged to the pictures on screen. A refresh in flight when the customer pressed regenerate could start a second poll loop, or bring the ready view back before the start landed. Now the preview checks its round first and only then lets the view take the answer over (`accept`). A stale `404` leaves the design alone.
- **The previous artwork as the new result.** Each set of pictures gets new `<img>` elements, so a regenerated result never shows the old picture while it loads, and an empty link shows nothing.
- **Regenerate asks first** (the owner's call via the review). Inline, like approve: the current artwork is replaced for good, with the attempts left after this one, and focus on "Wróć".
- **An empty mockup link is absent on first sight**, with no refresh and no flicker of the approve gate. Only an empty artwork link needs the retry.
- "Wczytujemy podgląd…" while the artwork loads. The `429` hold counts down on the button ("Tak, zatwierdzam (za 5 s)"). The approve gate uses `WeakSet`s, not ad-hoc properties on the buttons.

Deferred (minor): signing failures are still dropped without a server log line (the application layer has no logger); no reserved size for the pictures (the buttons move as they load); "Zacznij od nowa" on the approved view drops the owner token, which is fine until S5 needs the design for the cart.

Third PR review (2026-12-29): no blockers, no major concerns. Minors fixed, each with a test that failed first:

- **Regenerate from "Tej grafiki nie da się zatwierdzić"** starts at once. The server refused that artwork, so there is nothing to protect.
- **A refused regenerate goes back to the artwork.** On `cooldown` or `limit_reached` after the confirmation, the page reads the design again: fresh links, the real attempts left and the server's cooldown (counted down on the regenerate button). This is the fourth review's simplification: the first version rebuilt the view from the design read before the attempt, whose links had usually expired. "Zmień zdjęcie" is not offered, because it would throw away approvable artwork.
- **A failed approve checks that its view is still shown**, so it writes nothing into a view a refresh handed over to.
- **`artworkLoaded()` is false once the pictures are cleared.**
- **Tests:** a regenerated result loads in a different `<img>` element (pins the earlier fix with a real new link). The page smoke now regenerates once from the ready view: it waits out the cooldown, confirms, and checks the new picture is a new element.

## Verification

| Item | Result |
| --- | --- |
| Go | `settings_test.go`: host list parsed and lower-cased, ten malformed values refused. `customizer_page_test.go`: CSP with and without hosts, on the page response. `customizer_routes_test.go`: S3 without hosts closes the page and logs; S3 with hosts and local media open it; a bad host closes it |
| Page | `node --test`:<br>- preview links (https or same-origin only), tee colour, approve request;<br>- `preview.test.js` covers the two labelled pictures, one refresh then "Wczytaj ponownie", missing links, regenerate countdown and new key, no attempts left, confirm and back, one approve on a double press, approved view, `503` and network keep the confirmation, `409` follows the design, `422` offers regenerate, `404` expired, reload of approved and ordered, and the artwork frame colour |
| Page smoke | 2026-12-29 against `./app dev` (local media, fake provider), and again after the final-review and PR-review fixes: both pictures load (`naturalWidth > 0`), one regenerate through its confirmation into new picture elements, approve through the confirmation, approved view without approve or regenerate after a reload. The earlier steps still pass |

## Notes

- Local media links are same-origin, so the smoke does not exercise the host list; a wrong host in production shows no pictures and nothing fails at start. Check a preview after setting or changing it.
- The approved view says the artwork is final; size and cart are S5.
