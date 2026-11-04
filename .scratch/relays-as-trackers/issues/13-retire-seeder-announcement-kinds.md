# 13: retire the orphaned seeder-announcement protocol

Type: task
Status: done

## Context

A design-review (2026-11-04) traced the seeder/swarm module's three
nostr-kind announcements end to end:

- `KindSeederAnnouncement` (20094): zero production call sites — nothing
  ever constructs or publishes one.
- `KindPeerAddress` (10094): `StartAnnouncer` is invoked once from
  `p2pswarm.Service.Run` (`service.go:249`), but `Swarm.SetManager`
  (`modules/swarm/swarm.go:96-113`) is never called from the current
  composition root, so the `relay.Manager` it needs is nil and nothing is
  ever actually published.
- `KindSeedingReport` (30094, in code `PeerAttestation`): `PublishPeerAttestations`
  reads a ledger with no writer (`signaling.go:88-91`) — publishes nothing
  in practice.
- Ingestion (`sync.go:55` `RegisterSync`) is never called anywhere in
  production — its own doc comment admits "nothing calls this today."

This three-kind announcement/discovery layer is confirmed dead code,
distinct from the swarm's actual Bitswap block-exchange machinery
(`host.go`, `gateway.go`, `blockstore.go`), which **is** live and
production-wired for media blobs (`cmd/hyfae_ffi/wire_swarm.go`, compiled by
default on native/desktop/Android builds). Do not touch the live
block-exchange code in this ticket — only the three orphaned kinds and
their dead plumbing.

Separately, if it were ever revived as-is, `KindSeedingReport` (30094) has
a real design flaw independent of being dead: it's a third-party
reputation claim ("I attest peer Z delivered N bytes") shaped as
parameterized-replaceable, so each new attestation **overwrites** the
previous one rather than accumulating a time-series — the opposite of what
a Subjective-Logic trust engine needs (compare to `KindRating`/`KindDispute`,
public non-replaceable, explicitly for this reason per ADR 0023). It also
skips the graph-membership trust gate its siblings both have
(`storePeerAttestation`, `sync.go:176-206`, vs. `storeSeederAnnouncement`'s
and `storePeerAddress`'s checks) and carries no expiration tag.

## Decision

Delete the three-kind announcement/discovery layer outright. Relays-as-
trackers already has a proven, production discovery pattern for the same
general problem (kind 11003 `PeerCapability` announcements, tickets 10/04d).
If swarm-peer-discovery is ever actually needed, build it as an extension
of that pattern — don't revive this one, even in reshaped form.

## Scope

- Delete `BuildSeederAnnouncement`, `StartAnnouncer`, `PublishPeerAttestations`,
  `BuildPeerAttestation`, `RegisterSync`, and the three kind constants
  (`KindSeederAnnouncement`, `KindPeerAddress`, `KindSeedingReport`) from
  `backend/pkg/v3/network/p2p/swarm/events.go`, `sync.go`, `signaling.go`.
- Delete `Swarm.SetManager` and any other plumbing that exists solely to
  feed these three publish paths, in `backend/pkg/v3/modules/swarm/swarm.go`
  — verify nothing else depends on it first (it's reportedly unreachable
  today, but confirm before deleting).
- Remove the one-off call to `StartAnnouncer` from `p2pswarm.Service.Run`
  (`service.go:249`).
- Leave `host.go`/`gateway.go`/`blockstore.go`/`routing.go`/`prefetch.go`
  and the Bitswap fetch/seed hooks in `wire_swarm.go` untouched — these are
  live and unrelated to the announcement layer.
- `docs/adr/0023-custom-kinds-registry.md`: remove the "still unlisted"
  callout for these three kinds (they're retired, not merely undocumented
  now) — follow the pattern kind 30005 already uses there ("retired, number
  not reused").
- Check for and remove any now-dead repository/schema rows these kinds fed
  (grep for seeder/attestation-specific tables before assuming none exist).

## Testing

Run the full swarm package's existing test suite after deletion to confirm
nothing outside the three dead call sites depended on them (it shouldn't,
per the review's call-graph trace, but verify rather than assume). `go
build ./...` / `go vet ./...` across the whole backend is the real bar
here given how dead-but-still-compiling code can hide a surprise import.

## Comments

Implemented. Deleted from `backend/pkg/v3/network/p2p/swarm/`:
- `events.go`: `KindSeederAnnouncement`/`KindPeerAddress`/`KindSeedingReport`
  constants, `SeederAnnounceTTL`/`PeerAddressInterval` (unused once their
  only callers went), `SeederAnnouncement`/`PeerAddress`/`PeerAttestation`
  structs and their Build/Parse pairs. Kept `PeerAddressTTL` — still used by
  the surviving `UpsertPeerAddrFromPost` fallback path.
- `sync.go`: rewritten down to just `UpsertPeerAddrFromPost` (its sole
  surviving function) — deleted `RegisterSync`, the `rateLimiter` type,
  `storeSeederAnnouncement`, `storePeerAttestation`, `storePeerAddress`,
  `seederPruneLoop`, `routePruneLoop`, and `EmitFunc` (all orphaned once
  `RegisterSync`'s only caller tree went to zero).
- `signaling.go`: deleted `StartAnnouncer`, `attestationLoop`,
  `announceAddress`, `PublishPeerAttestations`. Kept `PublishNIP94`,
  `FindSeeders`, `SeederInfo`, `CacheAndAnnounce` — unrelated to the three
  retired kinds.
- `service.go` / `service_stub.go`: deleted `(*Service).SetManager` on both
  build tags and the `mgr *relay.Manager` field (service.go) — both existed
  solely to feed `StartAnnouncer`; removed the `go StartAnnouncer(...)` call
  from the `start()` handler; dropped the now-unused `relay` import from
  both files.
- `backend/pkg/v3/modules/swarm/swarm.go`: deleted `(*Swarm).SetManager`
  (the module-level wrapper — zero callers found anywhere, confirmed by
  grep before deleting), trimmed the `OnHostChanged` doc comment's forward
  reference to it, dropped the now-unused `relay` import.
- `docs/adr/0023-custom-kinds-registry.md`: replaced the "still unlisted"
  paragraph with a retirement note, following the kind-30005 pattern
  (numbers not reused).

**What I found checking `Swarm.SetManager`'s dependents** (ticket asked to
verify before deleting): zero callers anywhere in the tree. Its only
purpose, per its own doc comment, was wiring a `relay.Manager` into the
Service so `StartAnnouncer` could actually reach relays — and nothing in
the current composition root ever constructed a `relay.Manager` to pass it
in the first place. Deleting it therefore also made `(*Service).SetManager`
on both build tags dead (it had no other caller), so I deleted those too —
not explicitly named in the ticket's scope list, but squarely "plumbing
that exists solely to feed these three publish paths," which the ticket's
own wording already covers.

**Repository/schema check** (ticket's last scope bullet): no tables or
columns were dropped. `p2p_seeder`, `p2p_reputation`, and `p2p_peer_addr`
are each still read by live code unrelated to the retired kinds —
`FindSeeders`/`GetSeedersForCID` (the live Bitswap resolve path, used from
`service.go`/`service_stub.go`'s `seedersFind` RPC), `ListReputation` (the
`stats.community` RPC), and `ListPeerAddrsLive`/`friendPeerAddrs` (the
`peers.addrs`/`routes.stats` RPCs) all still consume these tables. Only the
gossip *write* path (the three kinds) is gone; `migrate_legacy.go`'s
one-time legacy-data copy remains each table's last active writer. Dropping
schema here would have broken those still-live reads — correctly out of
scope, not merely unaddressed.

**Verification**: `go build ./...` and `go vet ./...` clean on both the
default (`!nop2p`) and `nop2p` build tags. `go test ./pkg/v3/network/p2p/swarm/...
./pkg/v3/modules/swarm/... ./cmd/hyfae_ffi/...` passes cleanly when run
serially (`-p 1`); run with default package parallelism it hit a flaky,
pre-existing port-contention failure in `cmd/hyfae_ffi` (two test binaries
racing for the same real yggdrasil/libp2p port 4001) — confirmed unrelated
to this change by re-running serially and by the fact no code I touched
affects port selection. Full-tree `go test ./...` showed two more failures
at the time I ran it — `TestModeration_VoterAlignmentScoredAgainstSelfVote`
and `TestERD_IsUpToDate`/`TestERD_MermaidShape` — both from sibling tickets
(subjective-logic 14 and flood-control 01's schema changes) being actively
edited by other forks in this same working copy at that moment, not from
anything in this ticket's diff; `go build ./pkg/v3/modules/moderation/...`
was clean moments later once that sibling fork's edit settled. Repo-wide
grep confirms no leftover references to `20094`/`10094`/`30094`/
`KindSeederAnnouncement`/`KindPeerAddress`/`KindSeedingReport`/
`BuildPeerAttestation`/`RegisterSync`/`StartAnnouncer`/
`PublishPeerAttestations`/`BuildSeederAnnouncement` outside historical
doc-comment prose (which accurately still describes where the surviving
repository tables' data originally came from).

**Not touched, confirmed pre-existing and unrelated**: `go vet -tags nop2p
./...` fails on `pkg/v3/modules/swarm/livepeers_test.go` —
`(&swarm.Swarm{}).LivePeerPubs` is undefined under the `nop2p` tag because
`livepeers.go` is `!nop2p`-only with no stub twin. This predates this
ticket (I never touched `livepeers.go`/`livepeers_test.go`) and is a
separate, pre-existing gap — worth its own ticket if it matters, not fixed
here.
