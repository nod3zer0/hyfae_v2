# 07: WebRTC-first media ladder and parallel Blossom upload for Nostr compatibility

Status: design decided — TURN fallback and parallel Blossom upload; implementation open.

## Problem

The current native media ladder is:

```text
local → Bitswap/Yggdrasil → WebRTC → HTTP
```

That means a native peer tries the Yggdrasil/Bitswap rung before WebRTC even
though WebRTC:

- does not require a bridge peer;
- can connect directly once ICE succeeds;
- already carries chunked, verified media;
- is the same path the browser tier uses.

Keeping Yggdrasil first therefore adds delay and keeps the native tier on a
transport that the browser tier cannot share.

Separately, composer-created attachments still have no external HTTP URL.
Plain Nostr clients can read the post but cannot fetch the media bytes,
because the current `imeta` tag carries `cid` and `sha256` but no `url`.

## Decision

### Read ladder

Reorder the media read ladder to:

```text
local → WebRTC → Yggdrasil/Bitswap → HTTP
```

Consequences:

- WebRTC becomes the first network rung on native.
- Yggdrasil becomes a fallback transport, not the primary media path.
- The browser ladder stays:

  ```text
  local → WebRTC → HTTP
  ```

- Nostr relays remain the signaling plane.
- WebRTC remains media-only; events still travel over relays.

### Upload fan-out

At `media.put` time, after the local store has the blob, fan out in parallel:

1. seed the native swarm/Yggdrasil blockstore when available;
2. upload to a configured Blossom server when available;
3. write the resulting HTTP URL into the post’s `imeta` tag.

This is write-side fan-out, not part of the read ladder.

The HTTP upload exists for two reasons:

- **Nostr compatibility** — plain Nostr clients ignore Hyfae’s `cid` and
  `fallback` extensions but do understand the standard `url` field;
- **availability insurance** — if no peer holds the blob, the HTTP mirror
  still serves it.

## Design notes

- `media.put` currently returns only `cid`, `sha256`, and `size`. It needs to
  also return the external URL when a Blossom upload succeeds.
- The composer should fold the returned URL into `post.create`’s `imeta` tag.
- The native swarm seed and the Blossom upload should not serialize behind
  each other; they are independent availability strategies.
- A failed Blossom upload should not block a successful local put.
- A failed swarm seed should not block a successful Blossom upload.
- The post should still be publishable if the P2P path succeeds and the
  HTTP upload fails, but that behavior must be explicit.

## Acceptance

1. On native, a media fetch tries WebRTC before Bitswap/Yggdrasil.
2. On native, a media fetch still falls back to Yggdrasil/Bitswap when
   WebRTC fails.
3. On browser, a media fetch still falls back to HTTP when WebRTC fails.
4. A composer-created attachment carries an `imeta` `url` when a Blossom
   server is configured and the upload succeeds.
5. A plain Nostr client that ignores Hyfae’s `cid` and `fallback` extensions
   can still fetch the media bytes through the `url`.
6. The local store, native swarm seed, and Blossom upload all describe the
   same bytes under the same `cid`/`sha256`.
7. The read ladder and write fan-out remain separate: the HTTP upload is not
   treated as a read-time fallback.

## Resolved decision: TURN, not Yggdrasil

Nostr relays already provide signaling, so the remaining need is only a
media-byte relay when direct ICE fails.

Decision:

- use TURN as the WebRTC fallback;
- do not use Yggdrasil as the media fallback;
- keep Yggdrasil out of the media plane.

Rationale:

- TURN serves only the fraction of peers where direct ICE fails;
- a Yggdrasil bridge would have to support the whole network;
- the planned local relays are temporary and can be signaled over Nostr, so
  they do not need persistent overlay addresses;
- device sync can also be modeled as a WebRTC session discovered through
  Nostr.

If a future feature needs a persistent, dialable overlay address rather than
an on-demand WebRTC session, revisit Yggdrasil then. It is not needed for the
media plane.

## Done (2026-11-13)

- Read ladder reordered at the composition root (`engine.go`):
  local → WebRTC → Bitswap/Yggdrasil → HTTP; the browser ladder
  (local → WebRTC → HTTP) is unchanged by construction.
- TURN: `mediaWebrtc.turnUrls` config appends a host-operated TURN
  relay after the STUN list; `withDefaults` now keeps all four ICE
  schemes (a stray non-ICE scheme still goes); the default list stays
  STUN-only; the js shim passes configured TURN URLs to the browser's
  own RTCPeerConnection. `TestWithDefaultsFiltersIceSchemes` pins the
  new contract.
- Upload fan-out: ticket 06's half (Blossom client, URL in
  PutResponse, composer fold) — see 06's Done section.
- Docs: ticket 12 rode along (NIP TURN/ladder texts, ADR 0038
  amendment naming both superseded positions).

Acceptance: 1–6 hold — the ladder order is the registration order in
engine.go, a plain Nostr client reads `url` from imeta, and the local
store, swarm seed, and Blossom upload all describe the same bytes under
the same cid/sha256 (one `storeBlob` path). Full backend suite green;
`nowebrtc` build green.
