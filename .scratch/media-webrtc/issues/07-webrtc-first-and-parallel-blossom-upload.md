# 07: WebRTC-first media ladder and parallel Blossom upload for Nostr compatibility

Status: open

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

## Open decision: Yggdrasil fallback vs TURN

Nostr relays already provide signaling and can continue to do so regardless
of which fallback transport is chosen. The open question is only about the
media-byte path when WebRTC cannot connect directly.

### Option A — TURN

- Standard WebRTC fallback.
- Works natively with ICE in the browser.
- Requires operating a TURN server or using a hosted service.
- Does not add a second transport stack.
- Does not provide static overlay addresses for future local relays or
  device sync.

### Option B — Yggdrasil as a fallback transport

- Reuses the same overlay planned for future local relays and device sync.
- Gives browser/mobile users a static address if they join as leaf nodes.
- Requires a bridge peer for browsers because the page cannot open raw
  sockets.
- Adds a second transport stack beside WebRTC.
- Does not improve WebRTC NAT traversal itself; it bypasses WebRTC when
  direct ICE fails.

### Recommendation

If the goal is only browser media reliability, TURN is the simpler and more
direct solution. If Yggdrasil is already planned for local relays and device
sync and we are willing to operate the bridge peers, then using it as the
media fallback is reasonable because it reuses infrastructure we already
intend to have.
