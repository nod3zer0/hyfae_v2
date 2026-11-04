# 17: canary explicitly watches identity-critical kinds

Type: task
Status: done

## Context

A design-review grilling session (2026-11-04) found `canary.go`'s
freshness watchdog only incidentally covers whatever was last published to
a relay (`TickCanary` probes `view.PublishTarget(relayID)`,
`canary.go:46-95`, which records the target "for every publish, not just
the author's own content" — `connection_manager.go:292-299`). There's no
dedicated tracking for specific important kinds — a profile untouched
since your last note would go unprotected if a relay silently dropped it,
since canary is watching your notes, not your profile.

A follow-up survey confirmed exactly four kinds share this risk profile
(low publish frequency, high loss cost, no other recovery mechanism):
profile (kind:0), follow-list (kind:3, `pkg/v3/modules/follow/follow.go`),
relay-list (kind:10002), and this project's own peer-capability
announcement (kind:11003). Nothing else in the custom-kind registry
qualifies — confirmed this node doesn't even publish a Blossom BUD-03
server list (kind:10063), so that candidate is moot.

## Decision

Canary gains a dedicated per-relay freshness target for each of these four
kinds, independent of "whatever was last published" — i.e., probe each
kind's own latest-known event per relay, not just the single most-recent
publish regardless of kind.

## Scope

- `backend/pkg/v3/network/canary.go`: extend `TickCanary` (or whatever
  tracks `PublishTarget`) to track a small, fixed set of per-kind targets
  per relay — `{0, 3, 10002, 11003}` — alongside the existing "newest
  publish of any kind" target, not instead of it.
- On detecting one of these four missing/wiped from a relay, trigger the
  same self-republish path canary already uses for notes (reuse, don't
  duplicate the republish mechanism — only the detection scope is new).
- Named constant for the kind list (e.g. `CanaryIdentityKinds`), not an
  inline literal — this codebase's established convention.

## Out of scope

- Any change to the republish mechanism itself.
- Any new kind beyond these four — confirmed complete by the design
  session's own survey; don't speculatively add more.

## Testing

A relay that's wiped a profile (but still serves the author's newest note)
gets detected and the profile re-published. Same for follow-list,
relay-list, and peer-capability independently — each kind's loss is
detected even when the others are intact.

## Comments

Implemented as scoped. `CanaryIdentityKinds = []int{0, 3, 10002, 11003}`
and `isCanaryIdentityKind` added to `canary.go`. `NetworkView` gained a
parallel `identityTargets map[string]map[int]publishTarget` field plus
`RecordIdentityTarget`/`IdentityTarget`/`IdentityTargetRelays`
(`netview.go`) — a second, independently-keyed target map alongside the
existing `publishTargets`, not a repurposing of it. `connection_manager.go`'s
`publishTo` now calls `RecordIdentityTarget` unconditionally right after the
existing `RecordPublishTarget` call; the kind-filtering lives inside the
view method, so the call site needed no conditional.

`TickCanary` gained a second loop, separate from the existing per-relay
one, with its own `identityMisses map[identityMissKey]int` counter
(`{relay, kind}` keyed) on the `canary` struct. **Judgment call, not
explicitly specified by the ticket**: this loop deliberately does NOT call
`MarkWiped`/`ClearWiped` — it fires `onWiped(relayID)` directly on its own
threshold crossing. Reasoning: `WipedForMe` is a single relay-level flag
whose existing meaning is "the general note target is missing"; routing an
identity-only miss through the same flag would mean the general loop's
next hit (`ClearWiped` on every successful general-note probe) could
immediately erase an identity-caused wipe verdict on the very next tick,
even though the identity problem is still live. Keeping the two signals
independent — same callback, separate state — avoids that interference
without inventing a multi-reason wipe-tracking scheme the ticket didn't
ask for. Confirmed via `Redeliverer.Redeliver` (the callback's actual
handler, `cmd/hyfae_ffi/engine.go:2304-2309` → `redelivery.go`) that no
new republish plumbing was needed either way: it already rebuilds its
full state-revision bundle (profile, follow list, relay list, peer
capability) from live module state on every call, regardless of which
signal triggered it — so "reuse the same self-republish path" from the
ticket's scope was satisfied by calling the existing `onWiped` unchanged.

**Tests added** (`canary_test.go`):
`TestCanary_IdentityKindWipedIndependentlyOfGeneralNote` (table-driven over
all four kinds, confirms the verdict fires on the identity loss alone
while the general `WipedForMe` flag stays false) and
`TestCanary_IdentityKindHitResetsItsOwnCounter`.

**Verification**: `go build ./...`, `go vet ./...` clean. `go test
./pkg/v3/network/...` and the targeted `TestCanary*`/`TestPublish*`/
`TestConnection*` run are all green. A full-tree `go test ./...` run
showed unrelated failures (a `retention` package build error, ERD-doc
drift, and `delivery_queue_test.go` assertion failures) — confirmed by
isolated re-runs to be concurrent, in-progress edits from sibling tickets
(15's new retention package, 18's `connection_manager.go` bootstrap-fallback
work) active in the same working copy at the time, not caused by this
ticket's diff; `TestPublish_*` (the tests that actually exercise the
`publishTo` function this ticket also touches) all pass.
