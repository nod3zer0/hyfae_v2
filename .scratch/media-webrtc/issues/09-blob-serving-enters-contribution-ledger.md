# 09: Blob-plane serving enters the contribution ledger and panel

Status: IMPLEMENTED 2026-11-22 (see bottom)
Original status: done 2026-11-12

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

## Done (2026-11-12)

- `repository.ContributionEntry` gained `Kind` (`event`|`blob`, constants
  `ContributionKindEvent`/`ContributionKindBlob`) and `Requester`;
  `contribution_ledger` gained `kind` (default `event`) and `requester`
  (default `''`) columns via schema.sql + `ensureContributionColumns`
  (the same data-preserving PRAGMA convention as every other ensure
  helper); sqlc queries and mapping extended; `docs/ERD.mmd` regenerated.
- `rtc.Manager.SetServeRecorder` fires once per served session via a
  `serveSession.served` guard: first verified chunk out in the chunk
  dialect, completed `streamAnswered` in the whole-file dialect.
  Denied/failed sessions never fire. `relayleg.Leg.SetServeRecorder`
  exposes it at the composition seam.
- `InitEngine` wires it exactly as the event plane does: own-pubkey
  `kind=blob` row with the served sha256 as its one item plus the
  requester, and a `netState.RecordServed` panel count on the same
  callback. The event-plane responder row now also records its
  requester (was discarded) — the ticket-10 digest's "served N peers"
  counts distinct requesters on both planes.
- Fixed en passant: the `nowebrtc` build had been broken since the
  serve-policy ticket — `wire_coordination.go` referenced
  `netWebrtcLeg` with no stub declaration; `wire_webrtc_stub.go` now
  declares the always-nil variable so the build shape is green again.

Verification:

- `pkg/rtc` `TestServeRecorder_FiresOncePerServedSession` (two sources,
  both fire exactly once with fetcher + sha) and
  `TestServeRecorder_RefusedSessionNeverFires` (gate-denied source
  fires nothing, willing source once).
- `repository/sql` `TestContributions_KindAndRequesterRoundTrip`
  (blob row round-trips kind+requester; legacy shape reads back as
  `event` with no requester).
- `hyfsim` `TestWebrtcFabricFetchAndPScoping` extended with the persona
  assertion: after the fabric fetch, the holder's ledger carries
  exactly one `kind=blob` row naming the fetcher and the sha256, and
  her `Providing` panel shows the served item and peer. The fabric's
  `standLeg` wires the same recorder shape the engine root wires.
- Full backend suite `go test -tags sqlite_fts5 ./... -p 1 -count=1`
  green (after regenerating ERD/API doc freshness gates — the API.md
  staleness was from an earlier commit, not this change);
  `make wasmtest` green; `go build -tags nowebrtc ./...` green.


## Implemented 2026-11-22 afternoon (owner's live logs opened the gate)

Live evidence (linux sender's log, android fetcher session): every ICE
candidate published as its own kind-21006 event tripped relay rate
limiting ("rate-limited: slow down matey") mid-handshake; the android's
pc CONNECTED exactly as its fetch cap expired and the connection died.

- `Signal.Ices []IceCandidate` (additive; the first candidate still
  rides `Ice` so a pre-batching peer receives at least one).
- `iceBatcher` per session/route: one gathering pass → one signal at
  gathering-complete; post-complete candidates emit individually;
  capped at BudgetIcePerSignal (16).
- `Signal.allIce()` flattens both wire shapes for every consumer
  (whole-file fetcher, swarm fetcher routes, server drain).
- Also fixed en route: the whole-file window-close `end` named ALL
  candidates in one signal — the wire requires exactly one recipient —
  so it was dropped at the network layer and holder claims leaked.
- Pinned: TestIceBatcherEmitsOnceOnComplete; loopback suites green.
