# S4 · Preview and approve — design

## Intent

S3 ends at "Podgląd gotowy" without the picture. S4 shows the finished design, lets the customer generate it again while attempts remain, and approve it as final. After approval the design is locked; S5 adds size and cart.

## Goals

- Two pictures, clearly labelled: **Na koszulce** (the mockup, on a tee in the design's colour, G6) and **Grafika** (the artwork alone).
- "Wygeneruj ponownie (zostało: n)" while attempts remain, honouring the cooldown (countdown), using S3's start and poll.
- "Zatwierdź projekt" opens an inline confirmation that says the artwork becomes final and cannot be changed; "Tak, zatwierdzam" approves, "Wróć" goes back.
- Approved view: the pictures, "Projekt zatwierdzony", no regenerate or photo change. A reload shows it again.
- The pictures load in production: the page CSP allows the storage host.

## Non-goals

Size, cart, clone/edit of an approved design (S5 and later); thumbnails in the gallery (C1b, which reuses the host setting).

## Anti-goals

- A customer approves without having seen the artwork, or without a clear statement that it is final.
- `img-src https:` (any host).
- A broken picture with no way to get it back.

## Approaches

- **A. Config list of image hosts (chosen by the user).** `plugins.metaldogs.customizer_image_hosts` is added to `img-src`. Simple, matches ADR-0004 and C1b. The list must match the bucket by hand.
- B. Bytes through the shop (fetch with the owner token, show as `blob:`). No config, but a new route and every preview through the app server.
- C. Expose the store's signing hosts in the plugin SDK. Upstream change and pin bump for one setting.

## Decisions

From the user: approach A.

Builder calls (mine):

- **Setting.** `customizer_image_hosts`: comma-separated host names (lower-cased, `[a-z0-9.-]`, at least one dot, no scheme, port, path or wildcard); each becomes `https://<host>` in `img-src`. Invalid → the page closes and `metaldogs.customizer_page.disabled` is logged, like a bad preview token. With `media.storage` = `s3` (read through `Host.PlatformConfig`) and no hosts, the page closes the same way: in production the flow cannot finish without the picture, so failing loudly at start beats a page that breaks at the last step. Local media signs same-origin links, so no hosts are needed there.
- **Layout.** Two labelled figures stacked on a phone (mockup first: it is what the customer buys), side by side from 40rem. Not tabs: both are visible at once, and there is no tab state to get wrong.
- **Expiring links (60 s).** An `<img>` that fails to load re-reads the design once for fresh links; if it fails again the figure says "Nie udało się wczytać podglądu" with "Wczytaj ponownie". Links from the design are accepted only if they are same-origin paths (`/…`, not `//`) or `https:` URLs.
- **Regenerate** from `preview_ready` starts with a new key (S3's `generate`); the design's `retry_after` disables the button with a countdown. With no attempts left the button is gone and the hint says so.
- **Approve.** `POST /designs/{id}/approve` with Bearer. `200` → approved view. `409 invalid_transition` → re-read the design and follow it. `503`/`500`/network → "Nie udało się zatwierdzić. Spróbuj ponownie." with the confirmation still open (approve is idempotent on an approved design, so a retry is safe). `422 checksum_mismatch` / `payload_too_large` → the artwork cannot be approved; offer regenerate when attempts remain. `404` → expired, as in S3.
- **Resume.** `approved` and `ordered` show the approved view.
- **Smoke.** The first design approves after the ready view, checks both pictures loaded (`naturalWidth > 0`), and the approved view survives a reload.

## Left to the builder

Exact Polish copy, element ids, CSS details, test names.
