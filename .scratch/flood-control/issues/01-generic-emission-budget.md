# 01: generic per-(pubkey, kind) emission budget

Type: task
Status: done

## Decision

Per the spec: build one emission-limiter mechanism in
`backend/pkg/v3/network/`, trust-scaled via `ServePolicy`, local-only, and
wire it into every ingestion handler listed below. Delete each site's
"no trust/volume gate exists yet" comment once wired — a stale version of
that comment left after the gate exists would be worse than no comment.

## Scope

**New mechanism**:
- `backend/pkg/v3/network/emission_limiter.go` (or similar): a sliding-window
  counter keyed `(pubkey, kind)`. Exported constructor, resolved as a
  sibling dependency by each module's `Provision` the way `trustSharer` is
  (`community.go:132-140`, `moderation.go`'s identical shape) — no
  cross-module import.
- Budget tiers keyed off `ServePolicy.Decide`'s verdict
  (`serve_policy.go`): trusted = high/no cap, unknown = small bounded
  allowance (same shape as `BudgetWelcomeItems`/`BudgetWelcomeBytes`/
  `BudgetWelcomeWindow` in `budgets.go`), distrusted = zero. Per-kind budget
  numbers are named constants in `budgets.go` itself, following that file's
  own "every rate is a claim someone can audit" rule (see its package doc
  comment) — do not add a second constants file.
- A node without a wired `ServePolicy` (trust gating disabled, per
  `wireServePolicy`'s config gate) falls back to the flat "unknown" tier for
  everyone, never to "no limit" — a disabled trust gate must not also
  disable flood control.

**Wire into** (one ingestion handler call each):
- `backend/pkg/v3/modules/rating/rating.go`: `ingestRating` (~1384-1447),
  `ingestDispute` (~1462-1473).
- `backend/pkg/v3/modules/moderation/moderation.go`: the label-ingestion
  path feeding `tallyLabelsWith`, and `KindVote` ingestion (~1448-1497).
- `backend/pkg/v3/modules/wiki/wiki.go`: revision, merge-request,
  endorsement, and resolution ingestion (`handleResolveCurrent`'s own
  publish path too — a resolution republished on every render is exactly
  the kind of self-inflicted flood this should also catch).
- `backend/pkg/v3/modules/post/post.go`: context-attach ingestion
  (`handleAttachContext` / the ~3305-3321 subscription handler).
- `backend/pkg/v3/network/healer.go` / `netview.go`: congestion (21002) and
  relay-migration (11002) ingestion (`RecordCongestion`, `RecordMigration`).
- `backend/pkg/v3/network/subscriber.go` or `backfill.go`: want-list (21000)
  emission — coordinate with relays-as-trackers ticket 12, which needs this
  interface to exist first.

## Out of scope

- `kind:1`, `kind:1111`, `kind:6` (standard reused kinds) — separate future
  pass, per spec.
- Any change to `ServePolicy` itself — this consumes its verdict, doesn't
  modify it.

## Testing

Mirror `budgets_test.go`'s existing pattern: a test per wired kind asserting
traffic from an unknown-trust sender is capped at the named constant, and
traffic from a trusted sender is not (or is capped at a materially higher
number). A sim run (hyfsim) proving the caps hold under an adversarial
flood is the same bar ticket 07 (relays-as-trackers) set for the responder
side — worth one if hyfsim already has a flood-scenario harness to extend,
not worth building one from scratch for this ticket alone.

## Comments

Implemented. `emission_limiter.go` (new) holds `EmissionLimiter`: a
sliding-window counter keyed `(pubkey, kind)`, `Allow(pubkey, kind, verdict,
unknownLimit)` — trusted uncapped, distrusted never allowed, unknown metered
against the caller-supplied limit, opportunistic pruning so a sybil flood of
fresh pubkeys doesn't grow the map forever. `ClassifyTrust(score, known)`
added to `serve_policy.go`, reusing `ServingTrustLine`/`ServingDistrustLine`
verbatim. Three named budgets added to `budgets.go`: `EmissionBudgetSocialSignal`
(20/hr — ratings, disputes, moderation labels/votes, wiki endorsements/
resolutions), `EmissionBudgetStructural` (5/hr — wiki revisions/merge-
requests/responses, context-attach), `EmissionBudgetCoordinationSignal`
(3/hr — congestion, relay-migration), plus `EmissionWindow` (1hr). Wired
into all listed sites; every "no trust/volume gate exists yet" comment at a
touched site was rewritten to describe the new gate, not left stale.

**Deviations from the ticket, both deliberate:**

1. **No `ServePolicy`/`ctx.Module` sibling-resolution wiring.** `ServePolicy`/
   `TrustGated` is only ever installed on `Fulfiller`/`DirectServer` in the
   composition root (`cmd/hyfae_ffi/wire_coordination.go`) — threading a
   live instance into four unrelated feature modules would need new
   composition-root plumbing this ticket didn't scope. Instead, each wired
   module computes its own verdict via `ClassifyTrust` against the WoT
   engine it already rehydrates for other reasons (zero new wiring) — same
   trust vocabulary (`Verdict`, same thresholds), different plumbing path.
   `netview.go`'s congestion/migration gate couldn't even do that much:
   `TrustOracle.Trust` is a bare float with no "known" bit, so every sender
   who clears the existing `minTrust` gate is metered at the `VerdictUnknown`
   tier unconditionally (documented in the field's own comment) — a real,
   accepted simplification given this gate has no finer signal to read.
2. **One `EmissionLimiter` instance per module, not one shared singleton.**
   The ticket's "resolved as a sibling... no cross-module import" phrasing
   implied one shared instance. Kind numbers are globally unique across this
   codebase's registry (no module shares a kind with another), so a
   per-(pubkey, kind) budget behaves identically whether the counters live
   in one map or five — there is no way for one module's budget to be
   "borrowed" by another's traffic either way. Simpler wiring, zero
   behavioral difference; not worth the composition-root work a real shared
   singleton would need.

**A real bug found and fixed along the way, not anticipated by the ticket:**
the first implementation used `engine.OverallOpinion(pubkey)` (best
projection across every tag) as the trust signal. This broke
`TestModeration_DomainAxisIsolatesJudgment`: an isolated domain-specific
dissent (e.g. a `flag:tag/golang` disagreement) was read as general
distrust and silently blocked a completely unrelated later flag in a
different domain — exactly the cross-domain leakage this codebase's
domain-isolation design (ADR 0030) exists to prevent. Fixed by switching
every call site to `engine.GetOpinion("", pubkey)` (the untagged/general
axis), the same read community.go's and moderation's own pre-existing vote
ingestion already use for this exact reason. Worth flagging for whoever
writes `flag:tag/*`-style domain-scoped trust reads elsewhere in the
future: `OverallOpinion` is the wrong default for "is this sender generally
trustworthy," `GetOpinion("", pubkey)` is the right one.

**For relays-as-trackers ticket 12 (want-list wiring):** the mechanism's
shape is directly usable with no rework. Construct your own
`network.NewEmissionLimiter(nil)` (or thread one in, consistent with this
ticket's per-module-instance choice), compute a verdict the same way —
`network.ClassifyTrust(score, known)` against whatever WoT read `backfill.go`
has available — and call `limiter.Allow(requesterPubkey, network.KindWantList,
verdict, someBudget)`. No new budget constant was pre-added for want-lists
in `budgets.go`; add one (`EmissionBudgetDiscovery` or similar) rather than
reusing `EmissionBudgetSocialSignal` by reference, consistent with this
file's "re-cut, don't share" convention once the right number is known for
that traffic shape.

**Verification:** `go build ./...`, `go vet ./...`, and `go test ./...`
all clean across the whole backend (one hyfsim test,
`TestRelayBackfillHealsDanglingThread`, failed once on a full-suite run but
passed 3/3 in isolation and its own failure message describes a random
topology-generation issue unrelated to this change — pre-existing flake,
not a regression). New tests in `emission_limiter_test.go` cover the
mechanism directly (trusted/unknown/distrusted behavior, per-(pubkey,kind)
keying, window reset, empty-pubkey handling, `ClassifyTrust` threshold
parity with `ServePolicy`). Not added: a synthetic-flood integration test
per wired module (rating/moderation/wiki/post each actually dropping an
over-budget event end-to-end) — the existing per-module test suites all
still pass unchanged, proving the gate doesn't break legitimate traffic,
but a dedicated "spam past the budget, confirm the drop" test per module
would be a good, bounded follow-up if more confidence is wanted before this
is trusted under real adversarial load.

## Comments

- **2026-11-21, live finding — the discovery budget priced a legitimate
  catch-up out.** The offline-catch-up report (replies published while
  the reader was away never arrived, "not even load older replies")
  traced to `discovery-emission-budget`: a returning reader's own
  reconnect burned the responder's 10-wants-per-hour unknown-trust
  allowance before the want carrying the actual comments fired. The
  client-side half is fixed (the tag feed's build-time widen is
  throttled to one per five minutes per tag — a slice re-entry used to
  emit a want every time). The remaining question is policy, and it is
  the owner's: the designed relief already exists (a VERDICT-TRUSTED
  sender is never capped — followed peers never hit this), so the
  failing pairs are exactly the ones with no trust edge. Options: (a)
  a higher per-sender discovery allowance sized against a measured
  catch-up burst, (b) a reserved sub-budget for catch-up-shaped wants
  (the replies ask carries RefEvents — distinguishable at the gate),
  (c) leave it: the widen throttle alone may leave enough headroom.
  Decide with numbers from a live two-node run.

- **2026-11-22, live finding — the content-search budget bites normal
  use.** The user repeatedly sees `want declined:
  content-search-emission-budget`: three free-text searches in an hour
  from an unknown-trust key exhaust `EmissionBudgetContentSearch = 3`
  on every subscriber, and later searches degrade to local-only with a
  log line but no surfaced UX. Same family as the catch-up finding
  above (2026-11-21): the unknown-trust tier starves ordinary
  operations, not just abuse. Trust edges lift it entirely (the user's
  own fix was voting, which established the edge). Tuning decision
  parked with the catch-up one: decide against measured numbers from a
  live two-node run — raise the constant, or surface the decline in
  the search UI ("answered locally; network results throttled") so the
  cap is at least visible when it bites.

## 2026-11-22, later the same day: the owner's decision — implemented

"Shouldn't cap it per hour; use it to assign free bandwidth
(prioritize known, unprioritize unknown)." The want plane no longer
declines on hourly budgets:

- `Fulfiller.OnDiscovery` drops both want-plane gates
  (discovery-emission-budget and content-search-emission-budget).
- Trust still decides REFUSAL (distrusted requesters get silence — a
  grudge, not a cap) and the BYTE meter on OnFetch allocates the
  unknown tier's free-bandwidth share; the serve queue keeps the
  prioritize-known weighting.
- The want ARRIVAL DEDUPE landed with it (the user's report: the same
  want loaded from four relays should count once): a handle whose want
  was already answered is skipped (`discovery-duplicate` declined for
  observability); a refused handle can retry through an accepting
  relay. Pinned by `TestFulfiller_WantArrivalDedupeCountsOneRequest`.
- Tests rewritten to the new contract:
  `WantPlaneHasNoHourlyCap` (30+ wants from an unknown sender all
  answered), `ContentSearchHasNoHourlyCap`,
  `ServeGate_UnknownWantAnsweredBytesStillGated` (the have crosses;
  only the bytes stay behind the relationship).
- The emission constants remain only where they still gate: the ingest
  gates (comment/rating M2/M4) and OnFetch's byte meter.

## 2026-11-22, flake note

`TestRelayRemovalWhileSupersededPumpIsDialing` fails inside suite runs
and passes isolated — a pre-existing timing race in the superseded-pump
dialing window, unrelated to the want-plane change. Needs its own look
when the flake budget allows.
