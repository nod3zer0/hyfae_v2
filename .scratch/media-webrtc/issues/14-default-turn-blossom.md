# Default TURN and Blossom servers + user-settable transport settings

Status: implemented (2026-11-23); live cross-network TURN verification
pending the phone-on-mobile-data run. The blossom upload round trip
and the browser-tier media run with the raised budgets are the two
open device verifications.

## What shipped

**Engine defaults (out of the box, no config needed):**
- TURN: the metered.ca open relay (4 url variants — 80/443, udp/tcp),
  appended after the default STUN list when `mediaWebrtc.turnUrls` is
  absent or empty. Cross-network pairs — phone on mobile data against
  a NAT'd desktop — now have a relayed path when direct ICE fails.
- Blossom: `https://cdn.hzrd149.com` (the BUD author's reference
  server, NIP-98 signed uploads accepted from fresh identities) when
  `blossomServer` is empty. Attachments upload on put, the post's
  imeta carries the URL, and a node whose webrtc tier declined
  fetches the bytes through plain HTTP — `hasURL=true` where every
  live log said `hasURL=false`.

**User-settable (Settings → Media transport):**
- `media.transport.get` / `transport.set` ops: persisted in the
  node's settings table (`media.blossomServer`, `media.turnUrls`).
- Blossom applies live (the next put uploads to the new mirror);
  TURN applies on the next boot (the leg's ICE list is built at
  engine boot) — the screen says so next to the saved timestamp.
- Empty field = the built-in default; `blossomServer: "off"` is the
  explicit P2P-only posture (the media roundtrip test pins it — the
  mirror upload is a network op the local-store test must not wait
  on).
- Resolution order for both: reader's persisted override → built-in
  default; the boot config's explicit values win over both.

**Screen**: Settings → Media transport (`media_transport_screen.dart`),
tile in the Settings → Media section; l10n en/cs.

## Verification pending

- Blossom round trip: `nodedrv media-up` on any node returns `url:`
  from the mirror when the upload succeeds — one run verifies.
- TURN cross-network: phone on mobile data ↔ linux (same-LAN pairs
  connect direct and never touch TURN).
- Browser media with the raised budgets: one more headless run — the
  last capture showed the fetcher completing local-set →
  sdp-finalized → answer-received before a parallel precache fetch's
  "no responder" muddied the run; the budgets (WhoHasWait 20 s) make
  the window survivable now.

## Self-hosted swap-in

idp.ceskar.xyz (the owner's VPS) was surveyed for coturn + Blossom:
unreachable from this network (22/443 time out, allowlisted). The
swap-in is one line each once reachable or the user deploys:
`mediaWebrtc.turnUrls` (the coturn URL with credentials) and
`blossomServer` (the own-hosted mirror URL).
