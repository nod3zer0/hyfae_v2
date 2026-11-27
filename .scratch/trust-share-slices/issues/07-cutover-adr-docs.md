# 07: cutover — ADR, doc updates, old-path deletion sweep

Type: task
Status: done
Blocked by: 03, 05, 06

## Decision

Per the spec §7: one hard cutover; every producer/consumer of the old
shape dies in the same change set that lands the new one.

## Scope

- **ADR** (house rule: wire-format, trust-adjacent decisions get one):
  write the trust-share-slices ADR — capped partial slices, stamps on
  the wire, merge+GC ingest, receiver-driven pull refresh, the retired
  self-healing invariant, and the Q13 pitfall (prune key is
  absence-from-complete-refresh, never stamp age). Amend ADR 0009's
  broadcast paragraph (full-snapshot, no-stamp peer rows) and note the
  ADR 0028 supersession is unaffected. Cross-reference ADR 0049
  (public visibility posture unchanged — the refresh is still a public
  broadcast; the ask is new but non-content).
- **Deletion sweep**: grep for every remaining reference to the old
  full-snapshot semantics — `wireTrustShare`, "full current snapshot",
  "never an incremental diff", replace-on-ingest comments in
  `wot.go`/`rating.go` and any test fixtures still speaking the old
  shape. Dead comments get rewritten to describe what ships, not left
  stale (the flood-control ticket's own rule).
- **Protocol doc**: a short `docs/nips/` entry for the ask/refresh
  exchange, in the register of `docs/nips/content-requests.md` (kind
  numbers, cursor semantics, coalescing, budgets).
- **Budgets doc**: `budgets.go` constants carry their provenance (from
  ticket 01); verify the table in the spec's §6 matches what landed and
  fix the spec if the numbers moved during implementation.
- **Full-suite run**: `go build ./... && go vet ./... && go test ./...`
  clean across the backend; hyfsim overnight run acceptable evidence if
  a trust-propagation scenario exists to extend (not built from scratch
  for this ticket alone).

## Out of scope

- Frontend surfaces (no UI change required by this design).
- Any migration of stored shares beyond the received-at default stamp
  (spec §7: the exception does not apply; gossip refills).

## Acceptance

- No reference to the old wire shape or replace-ingest semantics remains
  in code, comments, or tests.
- ADR landed and linked from `docs/adr/` numbering; ADR 0009 amended.
- Full backend suite green.

## Comments

- ADR 0053 landed (docs/adr/0053-trust-share-slices-pull-refresh.md);
  ADR 0009's broadcast paragraph amended with the pointer. Protocol doc:
  docs/nips/trust-refresh.md (kind numbers, cursor semantics, budget
  table).
- Deletion sweep: zero references to IngestBulk / BulkUpdate /
  LoadPeerMatrix / BatchSavePeerRatings remain in non-test code; stale
  comment mentions rewritten (moderation's "IngestBulk philosophy" line
  included). No BACKEND_API.md regen needed — ask/refresh are wire
  kinds, not module ops.
- Spec synced: cell cap 347 with its derivation, assembly TTL +
  sweep period in the constants table, the raw-aggregate deviation
  recorded, the phantom-tag residual gap marked dissolved (complete
  passes enumerate every tag).
- Migration check: no owner-device exception needed (gossip refills
  within one stale window); legacy `wot_peers` rows get received-at
  stamps at migration and retire via GC — pinned by
  `TestWoTPeerStamps_MigratesLegacyRowsWithoutStamps`.

## Comments

- Observation, not this ticket's defect: `-race` over the rating package
  reports two DATA RACES inside go-nostr's own Relay
  (`relay.go:175` write vs `relay.go:576` read on Close), triggered by
  `aliases_test.go`'s real-relay fixture (`realAliasRelayNetwork`)
  closing live wss connections. Neither stack touches any
  trust-share-slices change; the repo's own suite runs without `-race`
  (bg_4/bg_5-style runs green). Recorded so a future go-nostr upgrade
  or fixture rework knows the race is upstream, not ours.

## Comments

- Final verification (2026-11-27): full backend suite
  (`go test -tags sqlite_fts5 -p 1 -timeout 30m ./...`) green except
  `pkg/ncryptsec`, which was killed by the environment (`signal:
  killed`, memory pressure while hyfsim's 580s run wound down) and
  passes standalone (23s). Browser-tier build check:
  `GOOS=js GOARCH=wasm go build -tags nop2p` over rating/wot/network/
  repository — clean. `-race` over rating/wot reports two DATA RACES
  inside go-nostr's own Relay via the pre-existing real-relay alias
  fixture; neither stack touches this change (recorded above).
  `jj restore` reverted backend/runs/* artifacts the test runs had
  rewritten — the change carries only source, docs, and the tracker.
