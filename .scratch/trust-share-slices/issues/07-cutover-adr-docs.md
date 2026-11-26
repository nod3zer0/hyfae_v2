# 07: cutover — ADR, doc updates, old-path deletion sweep

Type: task
Status: open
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
