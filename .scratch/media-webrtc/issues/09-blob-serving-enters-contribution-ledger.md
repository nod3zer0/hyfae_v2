# 09: Blob-plane serving enters the contribution ledger and panel

Type: task

Status: open

Blocked by: none

Origin: grilling session 2026-11-12 (issue 08, session outcome).

## Problem

The contribution ledger records only event-plane fetches
(`Fulfiller.SetServeRecorder` / `Backfill.SetServedRecorder` →
`ContributionRepository`, `fn:contribution` axis). WebRTC chunk serving
goes through `ChunkGate`/`media.OpenServe` and the ServePolicy, but
writes no `ContributionEntry` row and increments no `ProvidingPanel`
count. A "you served" story that silently omits the dominant traffic
(media bytes on WebRTC) undermines its own purpose: the user reads
"you served 2 items" while the node pushed 200 MiB of video.

## Decisions (settled in the grilling session, do not re-litigate)

1. **Extend `ContributionEntry` with a kind discriminator**
   (`event` | `blob`); blob rows carry the served sha256 in the ids
   field. The event plane's `ids` semantic stays clean.
2. **One row per served fetch session** (peer + sha256), never per
   chunk — matches the event plane's own rule ("one record per
   delivered fetch", `fulfiller.go:782`). A peer who served 12 of 40
   chunks still helped one fetch: one row, one item. Digest "items"
   means fetches served on both planes.
3. **`Weight` stays 1.0, no cap.** The axis's per-peer top-scorer
   normalization plus exponential decay already bound a viral-video
   peer out-crediting sustained small helpers; a cap is evidence-free
   tuning. If hyfsim later shows otherwise, it is a named-constant
   change with data behind it.
4. **Hook at the point `ChunkGate` already consults ServePolicy** —
   the same single author for "may I serve this peer". The
   matched-to-want anti-gaming rule holds: a chunk request follows a
   `who-has` this node saw.
5. **`CoordRecorder`/`ProvidingPanel` counts increment too** —
   `RecordServed(requester, items)` at the same hook, so the session
   diagnostics panel and the durable ledger agree.

## Implementation notes

- `backend/pkg/v3/repository/repository.go` (`ContributionEntry`),
  `repository/sql/contribution.go` + migration for the kind column —
  follow the repo's existing migration conventions; default `event`
  for existing rows.
- Serve-side seam: `backend/pkg/v3/modules/media/serve.go`
  (`OpenServe`) / `relayleg.ChunkGate` — one `recordServing`-shaped
  callback wired from the composition root, mirroring
  `Fulfiller.SetServeRecorder`.
- Do not let a WebRTC request trigger Bitswap retrieval (existing
  rule, `webrtc-signaling.md` server procedure 1); the ledger row is
  written only when local bytes are actually served.

## Acceptance

1. A unit test where one WebRTC chunk-serve session writes exactly
   one `kind=blob` row naming the requesting peer, and one
   `ProvidingPanel` `ServedItems`/`ServedPeers` increment.
2. hyfsim persona assertion: a browser peer's chunk serving shows in
   its own ledger summary (`contribution` op response).
3. Event-plane rows unchanged: existing contribution and peerrank
   suites pass untouched (kind defaults to `event`).

## Out of scope

The digest itself (ticket 10), byte counting (counts stay id/item
based), any frontend surface.
