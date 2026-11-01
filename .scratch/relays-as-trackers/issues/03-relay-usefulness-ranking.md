# 03: Measured-usefulness relay ranking and exchange

Status: resolved 2026-11-01, with one handoff to ticket 04 (see the notes)
Blocked by: ticket 01 (ranking signals get credible once lists are
published); can start behind a score seam immediately

## Problem

Relay selection today is topology-only: Convergence keeps the greedy
set-cover of follows' known outboxes (`SelectByCoverageOutbox`), pinned
relays win by fiat, and `DefaultPeerScore` returns everyone-equal with
an explicit "smarter logic later" comment (sourceselector.go). "Who
actually serves us" is measured — and then thrown away: the
contribution ledger records attributed serving (requester-side markers)
and our own serving (responder-side), the canary marks lying relays,
SeenOn records provenance. Ranking by those measured signals is the fix
the exchange mechanism needs before the directory can pick good hubs
rather than merely connected ones.

## Design

1. Inputs (all already produced):
   - contribution ledger attribution: which peer/relay actually served
     our fetches (marker attribution, `b.SetServedRecorder`);
   - canary/wiped verdicts (Healer) → hard-negative;
   - 10002 coverage gain (existing) → soft-positive;
   - freshness: newest event per follow seen per relay (derivable from
     note SeenOn + timestamp).
2. Sink points (both explicit seams, no new infrastructure):
   - `Convergence.weight func(pubkey)` — fold follow-level usefulness so
     coverage planning prefers relays that demonstrably deliver;
   - `SourceSelector.Score` — replace DefaultPeerScore's constant with
     ledger-anchored peer score (serves-me > follows > unknown), which
     ticket 04's direct fetcher then ranks by construction.
3. Exchange half: useful-relay knowledge propagates through tickets
   01+02 (published lists + referrals); no separate gossip kind —
   KindRelayCongestion (events.go:33) already exists for the
   negative/overload analogue if needed later.

## Where

- `pkg/v3/network/convergence.go` — weight seam (field exists).
- `pkg/v3/network/sourceselector.go` — Score seam (field exists).
- `pkg/v3/repository` — ledger read path for per-relay serving stats
  (join marker attribution with note SeenOn).

## Acceptance

- A relay that repeatedly serves our wants stays connected over an
  equally-covering idle one when MaxRelays forces the choice.
- A canary-wiped relay is dropped from scoring regardless of coverage.
- A peer with positive ledger entries outranks unknown peers for direct
  asks (Feeds ticket 04).

## Tests

- Unit: score function fixtures (served/wiped/fresh via fake ledger +
  view) assert ordering, including tie-breaks deterministic.
- Wire (doctrine 1/3): scripted fake fabric where relay A serves, B
  never answers; after N sweeps assert Convergence's target set and the
  selector's candidate order; assert no extra subscription churn beyond
  the existing connect-before-disconnect invariant.
- Regression: pinning still beats every score (documented invariant).

## Implementation notes (2026-11-01)

| File | What went in |
| --- | --- |
| `pkg/v3/network/relayrank.go` | `RelayRanker` — decayed per-relay credit (`tally`, `creditAt`), `RecordServed`, `Score`, `Preference`, `Readout` |
| `pkg/v3/network/peerrank.go` | `PeerTier` + `peerTierTable` (the tier policy as a table), `PeerRanker` — the same `tally`, plus `RecordServed`, `Seed`, `Tier`, `Score` |
| `pkg/v3/network/budgets.go` | `UsefulnessHalfLife`, `UsefulnessFloor`, `UsefulnessCredit`, `PeerTierServed`, `PeerTierFollows` |
| `pkg/v3/network/netview.go` | `SetRelayPreference` + the preference clause in `selectByCoverageLocked`; wiped relays skipped while the coverage map is built |
| `pkg/v3/network/backfill.go` | `SetRelayRanker`, `recordRelayServing` at both `sink.Put` sites (`fetch`, `paginate`) |
| `pkg/v3/network/netstate.go` | `reading.relays[].usefulness`, `SetRelayRanker` |
| `cmd/hyfae_ffi/wire_coordination.go` | `wireUsefulness` (the four legs), `seedPeerRank`, `servedIDs` |
| `cmd/hyfae_ffi/engine.go` | the one `wireUsefulness` call, and the peer leg hung off the requester hook |

Decisions worth keeping:

1. **Relay credit is measured, not read out of the ledger.** `contribution_ledger`
   keys rows by *peer* and has no relay column, so it cannot answer "which relay
   delivers" without a schema change and a join. The signal already existed
   unJoined: `ConnectionManager.Query` stamps every returned note's `SeenOn` with
   the endpoint that answered, and `Backfill` knows exactly which notes it had to
   go and dig for. Joining those two at the `sink.Put` sites is the whole
   measurement — and because the keys are relays *this node dialed*, the map is
   bounded by the connection set and needs no eviction policy.
2. **The preference is a tie-break, never a veto.** It is consulted only where
   the set-cover gain is already equal, so a measured signal can never reduce
   coverage — which is the only reason it is safe to put in front of a set-cover
   at all. `TestSelectByCoverage_PreferenceCannotBuyCoverage` installs a
   preference 125× the ranker's own ceiling and asserts the better-covering relay
   still wins.
3. **The wiped verdict is applied where the coverage map is built**, not at each
   call site: one clause covers all four production consumers of the shared core
   and both directions (inbox and outbox flavors) at once. Pins are outside it
   because they are added after the coverage plan, and the verdict is not
   permanent — the canary's next hit clears it, so the exclusion self-reverses.
4. **Two rankers, one `tally`.** Relay and peer credit are the same decay
   arithmetic with different subjects and different tiers, so `tally`/`creditAt`
   live once.
5. **Tiers are decades and credit is capped below a decade**, so the score bands
   are disjoint: unknown 0, follows 10, served 20–28. Asserted as the band
   (`TestPeerRanker_BandsDoNotOverlap`) rather than as one pair, so widening
   `UsefulnessCredit` breaks a test instead of quietly letting a stranger
   out-score a peer who has served us.
6. **Peer credit is fed live *and* seeded.** Live: the `SetServedRecorder`
   callback engine.go already has, on the requester hook only — the responder
   side files our own serving under our own pubkey, which is not evidence about a
   peer. Durable: `seedPeerRank` folds `ListContributions` rows in at boot, each
   stamped with its own `served_at` so a month-old row decays out on this
   ranker's clock rather than being revived.
7. **The two decay curves are deliberate** (this ranker: a day; the ledger's
   WoT-axis read: a week). They differ because the cost of being wrong differs —
   a gossiped reputation that moves daily re-publishes across the neighbourhood,
   while a wrong direct-fetch first guess costs one query round.

Deviations from the plan, all deliberate:

- **Neither seam the ticket named is the one that received the relay signal.** The
  plan folded usefulness into `Convergence.weight func(pubkey)`; that function
  scores *audience members*, so two relays covering the same author get the same
  weight from it no matter what they have ever delivered — it cannot express the
  ticket's own acceptance 1. The signal went to a new per-relay seam on the view
  (`NetworkView.SetRelayPreference`) instead, which all four coverage call sites
  consult.
- **`SourceSelector` is still not constructed in production** — `NewSourceSelector`
  has no non-test caller, and `DirectFetcher` (its only consumer, at
  `directfetch.go:50`) is likewise unwired. So acceptance 3 is implemented and
  proven at the selector seam (`s.Score = rank.Score`, both orders asserted in
  `peerrank_select_test.go`) but nothing installs it until ticket 04 builds the
  selector. The ranker is fed and seeded today; the leg changes no decision yet.
- **`SetCoverageWeight` remains inert.** Nobody installs a per-author weight, and
  installing a trust-weighted audience was deliberately not done here: that
  changes *which follows get reached*, which is a different question from which
  relay reaches them, and it deserves a measured input rather than a guessed one.
- **`pkg/v3/repository` did not change.** The ticket's "join marker attribution
  with note SeenOn" read path is unnecessary given decision 1, and
  `ListContributions` already exists — that is what the boot seed reads.
- **The snapshot gained `reading.relays[].usefulness`** (the ticket did not name
  `netstate.go`): a per-relay table already existed for the relay rows, and a
  second parallel table of "the same relays, other numbers" is the shape that
  drifts. The Flutter side does not parse `reading.relays` at all yet — nothing in
  `frontend/lib` references the relay rows — so this is API-only for now, and the
  per-relay rows stay ticket 08's open follow-up.

**Handoff to ticket 04:** install `PeerRanker.Score` on the `SourceSelector` it
constructs. `wireUsefulness` returns the ranker for exactly that; nothing else
should construct a second one.

No counters were added: ranking decides, it does not emit. The one readout is
`reading.relays[].usefulness`, whose zero means "no evidence" and not "a bad
report" — documented at the field, because a panel that renders 0 as a failing
grade would invent a judgement the measurement never made.

### Tests

`relayrank_test.go` (7: serving measured and absence merely unevidenced, the
half-life, the inclusive floor and retirement past it, volume saturating at the
ceiling, readout order/stability/idempotence, nil and zero-value rankers, the
preference being the score) ·
`relayrank_select_test.go` (5, one of them a 2-case table over the outbox and
inbox flavors: the tie broken by measurement with the lexicographic control
asserted first, preference cannot buy coverage, a canary-wiped relay dropped
however much it covers and restored when the verdict clears, pinning beats every
score, and the Convergence-level acceptance 1 under `MaxRelays = 1`) ·
`relayrank_backfill_test.go` (5: a filled id gap credits the answering relay and
nothing else, one query returning a held and a fresh note credits 1 not 2, an
author-gap page credits its delivered notes, a relay that answers nothing earns
nothing with the outgoing query asserted as the control, an unwired ranker
changes the fetch nothing) ·
`peerrank_test.go` (6: served > follows > unknown, disjoint bands, decay then
retirement back to the follow standing, seed restoring a restart while a
month-old row stays unevidenced, seed merging rows and saturating, nil/no-social
postures and junk markers ignored) ·
`peerrank_select_test.go` (2: `SourceSelector.Candidates` ordered served→follows→
unknown with a ranker installed, and the old alphabetical order with a nil one) ·
`netstate_test.go` (+1: the relay rows carry the credit, unwired reads zero).

**Mutation-checked.** Every gate was then broken on purpose, one at a time, and
each break had to make a named test fail: 13 mutations (ignore the preference;
consult the preference before the gain; let a wiped relay stay a candidate; never
decay; never retire a stale tally; no relay ceiling; a served peer losing its
tier; no peer ceiling; every peer counting as served; the follow graph never
consulted; drop the credit at either `sink.Put` site; credit everything returned
held or not) — **13 killed, 0 survived**, every one by an assertion rather than
by a compile error. Two notes for whoever repeats this:

- "Never decay" first killed only because deleting the decay left `age` unused.
  Rewritten as `math.Pow(1.0, …)` — same semantics, still compiles — it then
  failed five named tests. A battery that reports build failures as kills proves
  nothing (the same trap as ticket 02's mutation 12).
- The control assertions earned their keep twice while writing the tests: a sink
  fixture that recorded without forwarding to the store made "the gap closed"
  false, and a `fakeConn` that was never queried would have made "answers nothing
  earns nothing" vacuous. Both were caught by the control line, not the
  measurement line.

**Suite status.** `go test ./...` is clean. It was not on the first attempt: one
`cmd/hyfae_ffi` failure appeared, and piping the run through `grep -v | tail` lost
its name under the swarm logs — the mistake, not the failure. Re-run with output
redirected to a file, then three `-count=2` runs of that package:
`TestRelayModuleFfiRoundTrip` failed, failed, passed, at
`engine_test.go:495` ("removed relay still visible in relay.list after 5s", the
relay listed `source:"discovered", connected:true`). That is the pre-existing pump
race, not this change: it is recorded at `engine_test.go:461-470` as a product
race the test now polls for instead of snapshotting, ticket 02's notes saw the same
assertion fail on this ticket's parent, and no file this ticket touched is on that
path. Its true shape is worse than the "~1 in 5, fixed in change `voyxomrx`" note
in `user-testing-readiness/issues/10` claims — filed as
`relay-robustness/issues/07-superseded-pump-ghost-relay.md`.

