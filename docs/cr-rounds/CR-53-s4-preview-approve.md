# CR-53: S4 preview and approve

- Closed: 2026-12-29
- Slices: S4
- Milestone progress: M2 → C1, C2, C3, C3b, C4, G3, S1, G2b, C8, G6, S2, S3 and S4 done; C5 and G4 partial; O1 open

## What shipped

- **Pictures past the CSP** (the user's call: a config list, not bytes through the shop). `plugins.metaldogs.customizer_image_hosts`, comma-separated host names, adds `https://<host>` to the page's `img-src` for each one. Only host names are allowed: lower-cased, letters, digits, dots and hyphens, at least one dot; no scheme, port, path or wildcard. With `media.storage` `s3`, read through `Host.PlatformConfig`, the list is required. A missing or invalid list keeps the page closed and logs `metaldogs.customizer_page.disabled`, as a bad preview token does. Local media signs same-origin links and needs no hosts.
- **Preview.** "Podgląd gotowy" shows two labelled figures:
  - *Na koszulce*, the mockup, first;
  - *Grafika*, the artwork alone on the tee's colour, because it is ink on transparency.

  They stack on a phone and sit side by side from 40rem. A link is used only if it is a same-origin path or an `https:` URL. Links last 60 s: a picture that fails to load fetches fresh links once, then shows "Nie udało się wczytać podglądu" with "Wczytaj ponownie".
- **Regenerate.** "Wygeneruj ponownie (zostało: n)" appears while attempts remain, with the design's cooldown counted down, and starts with a new key through S3's start and poll. With no attempts left the hint says this is the last version.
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

_Filled in after the review._

## Verification

| Item | Result |
| --- | --- |
| Go | `settings_test.go`: host list parsed and lower-cased, ten malformed values refused. `customizer_page_test.go`: CSP with and without hosts, on the page response. `customizer_routes_test.go`: S3 without hosts closes the page and logs; S3 with hosts and local media open it; a bad host closes it |
| Page | `node --test`:<br>- preview links (https or same-origin only), tee colour, approve request;<br>- `preview.test.js` covers the two labelled pictures, one refresh then "Wczytaj ponownie", missing links, regenerate countdown and new key, no attempts left, confirm and back, one approve on a double press, approved view, `503` and network keep the confirmation, `409` follows the design, `422` offers regenerate, `404` expired, reload of approved and ordered, and the artwork frame colour |
| Page smoke | 2026-12-29 against `./app dev` (local media, fake provider): both pictures load (`naturalWidth > 0`), approve through the confirmation, approved view without approve or regenerate after a reload. The earlier steps still pass |

## Notes

- Local media links are same-origin, so the smoke does not exercise the host list; a wrong host in production shows no pictures and nothing fails at start. Check a preview after setting or changing it.
- The approved view says the artwork is final; size and cart are S5.
