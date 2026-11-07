# 04: retire the peer-plane (WebRTC for events), fix the protocol boundary

Type: task
Status: resolved

## Context

A design-review grilling session (2026-11-05) set out to design multi-source
media swarming over WebRTC and, in doing so, surfaced a real inconsistency in
this project's own protocol boundary: WebRTC is supposed to exist solely to
move media blob bytes peer-to-peer once relays have signaled who's willing to
send them — but `DirectFetcher` (`backend/pkg/v3/network/directfetch.go`,
ADR 0017/relays-as-trackers ticket 16, kind 21008 `PeerSignal`) uses the exact
same WebRTC machinery to fetch arbitrary **Nostr events** (posts, replies,
articles) from one already-known peer. That's a second, unrelated reason to
open a WebRTC connection, and it duplicates a job the want-list protocol
(kind 30008, `backend/pkg/v3/network/backfill.go`) already does reliably over
relays.

Confirmed via code trace: `DirectFetcher` is the **sole** consumer of the
"peer plane" (as opposed to the "blob plane," which this folder's other
tickets are about) — `PeerSession`/`PeerSession.Ask` (`backend/pkg/rtc/peer.go`,
the `hyfae-peer/1` data channel) and the kind-21008 ask-side signaling wiring
(`backend/pkg/rtc/relayleg/leg.go`, `peerleg.go`, `peerconn.go`) have no other
caller anywhere in the tree. Retiring `DirectFetcher` therefore retires the
whole peer-plane subsystem, not just one call site.

## Decision

**The protocol boundary rule, settled and to be documented as such:** Nostr
relays carry every event — posts, comments, ratings, flags, wiki content,
want-lists, trust-shares, and the WebRTC signaling handshakes themselves.
Nothing except the actual media blob bytes ever needs a transport besides
relays. WebRTC exists solely to move media peer-to-peer, signaled over
relays, because that's what lets a smaller creator's post go viral without
the traffic bottlenecking on their own upload bandwidth (ticket 05 in this
folder is the media-swarming design this boundary clears room for).

Retire `DirectFetcher`'s event-fetch path entirely. Anything that currently
falls back to it should rely on the want-list protocol instead — if that
reveals a real latency or reliability gap want-lists don't already cover,
that is a want-list-protocol ticket, not a reason to keep a second transport
alive for one use case.

## Scope

- Delete `backend/pkg/v3/network/directfetch.go` and its tests.
- Delete the peer-plane transport it was the sole consumer of:
  `PeerSession`/`PeerSession.Ask` and the `hyfae-peer/1` channel in
  `backend/pkg/rtc/peer.go`; the peer-plane wiring in
  `backend/pkg/rtc/relayleg/leg.go`, `peerleg.go`, `peerconn.go` (confirm
  before deleting whether `peerconn.go`'s `Fetch`/`Peer`/`Deliver`/`Close`
  interface or `PeerManager` pool shape is shared with the blob plane at
  all — if it's genuinely peer-plane-only, it goes too; if any of it is a
  shared abstraction the blob plane (ticket 05) also needs, keep that part
  and only delete the peer-plane-specific pieces).
  **Also check `peerserve.go`/`directserve.go`** (the answer/server side of
  the peer plane, mentioned as having zero references to `PeerSession` in
  the consumer trace but not yet confirmed dead themselves) before deleting
  — verify independently rather than assuming symmetry with the ask side.
- Kind 21008 (`network.KindPeerSignal`): check whether ticket 05's media
  swarming design ends up needing its own signaling kind, or whether it can
  retire 21008 entirely and mint a fresh one scoped explicitly to media (do
  not reuse 21008 "as-is" for a different purpose without re-examining its
  payload shape, which was event-ask-specific) — this is ticket 05's call to
  make, not this ticket's.
- `docs/adr/0023-custom-kinds-registry.md`: mark kind 21008 retired (or
  reassigned, per the bullet above) following the kind-30005 pattern.
- Update ADR 0017 (direct-mode fetch) and any ADR/doc describing
  `DirectFetcher` as a live mechanism — mark it retired, note why (duplicated
  the want-list protocol, violated the WebRTC-is-for-media boundary), and
  point at this ticket.
- Write up the protocol-boundary rule itself somewhere durable — a new short
  ADR, or an addition to ADR 0048 (relays-as-trackers) — so future additions
  get checked against one sentence instead of the boundary re-blurring the
  next time someone wants a transport shortcut.

## Out of scope

- Nothing about the blob/media plane (`pkg/rtc`'s `Manager`/`fetch.go`,
  kind 21006) changes here — ticket 05 owns that.
- Do not implement ticket 05's media swarming as part of this ticket; this
  one is pure retirement + boundary documentation.

## Testing

Full backend test suite passes with `directfetch.go` and the peer-plane
files gone. Repo-wide grep confirms no leftover references to
`DirectFetcher`, `PeerSession`, `hyfae-peer/1`, or kind 21008's ask-side
wiring outside historical docs/ADR prose.

## Resolution (2026-11-07)

Removed the direct-event fetcher, server, session pool, source selection,
signaling/discovery vocabulary, configuration switches, diagnostics and their
frontend readouts. Relay want-list retrieval remains the only event retrieval
path. The media `rtc.Manager`, kind 21006 signaling, STUN configuration,
transfer limits and HTTP fallback remain, as do relay serving policy and
contribution accounting. The separate libp2p media swarm was not changed into
an event transport.

ADR 0051 records the binding boundary. ADR 0017 and the former discovery ADR
are marked historical/retired, and the kind registry reserves retired 21008
and 11003 against silent reuse. Media swarming and any new media vocabulary
remain ticket 05's scope.

### Verification

- `go -C backend test -count=1 -p 1 -timeout 5m -tags sqlite_fts5 ./...` passed.
  This includes the FFI integration tests that failed/timed out in the earlier
  unbounded full run and then passed in a focused rerun.
- `go -C backend test -count=1 -timeout 2m -tags sqlite_fts5 ./pkg/v3/network
  ./pkg/v3/modules/rendezvous ./pkg/rtc/...` passed after the final comment and
  architecture-diagram cleanup.
- `flutter test` passed all 755 tests. `flutter gen-l10n` completed after the
  retired localization strings were removed.
- ERD and architecture-documentation freshness checks passed; affected-package
  `go vet` passed. API manifests were regenerated with no resulting change.
- The `nowebrtc` FFI package compiled, but that invocation ran no matching
  tests (`[no tests to run]`); it is not claimed as a runtime media test.
- Active Go/Dart sources and the current architecture diagram have no remaining
  retired transport symbols. Remaining named references are historical ADR or
  protocol-retirement text.
- `flutter analyze` reported four unrelated pre-existing lint infos in the
  generated bindings and `secret_store_io_test.dart`, with no errors.

A supplemental focused `go test -race` run was **not green**. It reported races
between connection establishment and `Close` inside `go-nostr v0.52.3`, reached
by existing real-WSS tests; `pkg/rtc`, `pkg/rtc/relayleg` and rendezvous passed.
The ordinary complete backend suite above is green. No race-clean claim is made
for the WSS test suite.

No browser/render, fresh live-wasm or live-fabric validation was performed;
unit and integration tests do not establish visual presentation or responsive
layout.
