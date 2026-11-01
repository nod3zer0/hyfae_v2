# 05: Trust-gated serving — indexers serve the people they trust

Status: resolved 2026-11-01, with one handoff to ticket 07 (the
simulation still builds an ungated fulfiller — see the notes)
Blocked by: ticket 08 recommended (the `Decision.Reason` strings are
rendered there); seam work can start any time

## Problem

The founding design says clients act as caches and indexers **for people
they trust**. The fulfiller has the exact seam — `NewFulfiller(conn,
store, self, trust TrustOracle, minTrust)` with "a requester below
minTrust is ignored" (fulfiller.go:51-55) — but production wires
`nil, 0` at engine.go:1894: everyone is served. Two costs: upload on
behalf of strangers (the DoS surface the comment mentions), and the
social locality that makes referrals valuable is unused.

A second, sharper problem surfaced in the grilling: **the seam cannot
express cold start.** `TrustOracle.Trust(pubkey) float64`
(`netview.go:101-103`) returns a bare float, so a node we have never
heard of collapses to `0.0` — indistinguishable from a known griefer —
even though the WoT engine itself keeps the distinction: `GetScore`
returns `found=false` for "no position under that tag" (`wot.go:618`)
and `GetOpinion` carries uncertainty `u`, documented as "Absent means
absent: found=false, and only u distinguishes a balanced history from an
empty one." Gating on the seam as it stands would starve every fresh
identity while still serving anyone with a thin positive history.

## Design (agreed 2026-10-31 — decisions 3, 8, 9 of the spec)

1. **`pkg/v3/network/serve_policy.go` (new) owns the decision.** A
   `ServePolicy` interface with one method,
   `Decide(requester string, what RequestClass) Decision`, and
   `Decision{Verdict Verdict; Reason string}` over a
   **three-state** `Verdict`: `VerdictTrusted`, `VerdictUnknown`,
   `VerdictDistrusted`. One implementation composes the four inputs; the
   fulfiller keeps a single call at the point where `serves()` lives
   today (`fulfiller.go:430-435`), and **ticket 02's referral emission
   consults the same policy** — there is exactly one author of "what may
   I say to this pubkey". `Reason` is a short stable string because
   ticket 08 renders it verbatim in the Diagnostics panel.
2. **Inputs**, in decision order:
   - `follows(requester)` — `FollowGraph.IsFollowing` / the inverse
     `Followers(pubkey)` (`pkg/v3/social/follows.go:45-60`), i.e. "this
     stranger reads *me*" is a day-one positive signal needing no
     history;
   - contribution ledger: a requester who has served *us* before
     (main-functions ticket 05's own-experience semantics,
     `b.SetServedRecorder`);
   - WoT score under the serving tag set (`wot.GetScore(tag, pk)` — the
     same in-memory tagScores path `post.go`'s AuthorTrust uses),
     adapted to the network-side interface as the existing pattern
     prescribes ("injected so the network layer never imports the WoT
     engine directly");
   - the **welcome allowance** below, only when the verdict is `Unknown`.
3. **Verdicts → actions** (decision 3):
   - `Trusted` → full service: content bytes, referrals.
   - `Unknown` → **no content bytes, referrals allowed** (ticket 02),
     **plus a bounded welcome allowance**: ≤`BudgetWelcomeItems` (32)
     items and ≤`BudgetWelcomeBytes` (4 MiB) per pubkey per
     `BudgetWelcomeWindow` (1h). Enough for a fresh identity holding a
     restore code to pull the graph it needs; too small to donate an
     archive. The allowance state is per-pubkey and lives beside the
     policy, exported through ticket 08's snapshot.
   - `Distrusted` → silence. Not a FetchReject storm: no emission at all
     (doctrine 3 counts it).
   - The distinction between `Unknown` and `Distrusted` is exactly what
     today's seam cannot express, which is why it widens rather than
     gets inferred from a threshold.
4. **Cold start is not blocked by this gate** — worth stating in the
   code comment, because it is the objection the design answers: the gate
   is on the *serving* rung only. Relay subscription and normal sync are
   never gated, so a brand-new client bootstraps from relays regardless;
   what is gated is "a stranger asks my node for archive content a relay
   already pruned", which is the expensive case by definition. WoT's
   discounted-peer testimony also means a newcomer followed by someone we
   trust scores as soon as the graph synced — the allowance covers the
   window before that, not a permanent lockout.
5. **Serving is never correctness-critical**: delivered notes are
   verbatim and self-verifying (fulfiller comment), so gating affects
   availability economics only — no trust needed for integrity.
6. **Config escape hatch** (`trustGating` off) restores today's
   serve-everyone posture byte-identically, for a network whose user has
   decided upload economics don't apply to them yet.

## Where

- `pkg/v3/network/serve_policy.go` (**new**) + `serve_policy_test.go`.
- `pkg/v3/network/fulfiller.go` — `serves()` becomes one policy call;
  `TrustOracle` widens (or is joined by) the three-state form so
  `found` survives the adapter.
- `pkg/v3/network/netview.go` — the `TrustOracle` interface comment and
  the Mirror's use of it must be re-read: a bare-threshold reader would
  now need the same absent-vs-bad distinction, or an explicit
  compatibility shim. Do not change Mirror's behaviour in this ticket;
  note the divergence.
- `pkg/v3/network/budgets.go` — the three welcome-allowance constants.
- `cmd/hyfae_ffi/engine.go:1894` / `wire_coordination.go` — the wiring
  (follows ∪ ledger ∪ WoT adapter) + config flag.
- `pkg/v3/modules/rating`/`wot.go`, contribution ledger read path.

## Acceptance

- An anonymous, never-seen requester's content want is **not** served
  with bytes; they get a referral (ticket 02) and up to the welcome
  allowance; the snapshot records the decline with its reason.
- A fresh identity that is followed by — or has previously served — the
  answerer is served identically to today.
- A peer the WoT projects as bad, or one that exhausted its allowance,
  gets silence (no emission of any kind).
- Config flag restores serve-everyone; default is gated.
- `unknown` and `distrusted` are distinguishable in the snapshot and in
  tests, never both "0.0".

## Tests

- **Contract (doctrine 2)**: requester fixtures — stranger / follow-me /
  follows-me / ledger-positive / WoT-good / WoT-bad / allowance-exhausted
  — against a wired policy, asserting verdict *and* reason string, and
  that a declined want produces no Have emission at all.
- **Adapter fidelity**: the WoT adapter maps `found=false` →
  `VerdictUnknown` and never to a numeric 0 (the exact bug this ticket
  exists to prevent).
- **Amplification (doctrine 3)**: a fresh-handle sweep from below-trust
  requesters costs zero outbound payload bytes past the allowance total,
  asserted with counting fakes; the allowance itself is bounded per
  window under a fake clock.
- **Migration**: with the flag on, existing behaviour byte-identical
  (conformance suite rerun).

## Implementation notes (2026-11-01)

| File | What went in |
| --- | --- |
| `pkg/v3/network/serve_policy.go` | **new.** `Verdict` (three states, `VerdictUnknown` the zero value so an uninitialised decision is the honest one), `RequestClass` (`AskLocation`/`AskContent`), the stable `Reason*` strings, `Decision{Verdict, Reason, Content, Locations}`, `Allowance` + `NoLimit` + `Fit`, the two interfaces (`ServePolicy`, `ContentMeter`), `ServingInputs`, the `servingSignals` table, `TrustGated`, `WelcomeAllowance` (per-pubkey rolling window: `Reserve`/`Release`/`Readout`) |
| `pkg/v3/network/fulfiller.go` | `SetServing(policy, meter)`; `ask(requester, what)` as the one serving question, consulted at both rungs (`OnDiscovery:352` for locations, `OnFetch:594` for content); `charge`/`refund` around the delivery; `serves()` kept, with the legacy threshold dressed as a `Decision` so both postures travel one path |
| `pkg/v3/network/budgets.go` | `BudgetWelcomeItems` 32, `BudgetWelcomeBytes` 4 MiB, `BudgetWelcomeWindow` 1h, `ServingTrustLine` 0.6, `ServingDistrustLine` 0.5 — both lines with the arithmetic that placed them in their comments |
| `pkg/v3/network/peerrank.go` | `PeerRanker.Credit` — the gate's served-us input, reading ticket 03's tally instead of keeping a second copy of it |
| `pkg/v3/network/netstate.go` | `providing.welcome` rows (`WelcomeReadout`), `SetWelcomeMeter`, and the dropping of `Welcome`'s `omitempty` |
| `pkg/v3/wot/wot.go` | `OverallOpinion(nodeID) (float64, bool)` |
| `cmd/hyfae_ffi/wire_wot_trust.go` | **new.** `servingTrust`: one `wot.Rehydrate` per `servingTrustTTL`, memoised per pubkey, stale-served-while-revalidated, one reload in flight, `servingTrustRetry` backoff on failure, `warm()` for the boot read |
| `cmd/hyfae_ffi/wire_coordination.go` | `servingGateEnabled` (the config's three states), `servingInputs` (the pure mapping), `wireServePolicy` (the install) |
| `cmd/hyfae_ffi/engine.go` | the `trustGating` config section + `trustGatingSpec`; `startBackfill` takes the config; the one `wireServePolicy` call at `:2027` |

Decisions worth keeping:

1. **`found` survives the entire way to the verdict**, which is the ticket's
   reason to exist. The WoT leg reads `wot.OverallOpinion`, `OverallScore`'s
   found-preserving twin, and the pair reaches `TrustGated` intact. The feed
   builder's precedent — `OverallScore() > 0 || Known` — was rejected on purpose:
   it files a decayed-away (i.e. *expired*) reputation as a known middling one,
   which under this gate means silence, so a node we stopped hearing about in
   March would be treated worse than one we never heard of. Pinned by
   `TestWoT_DecayedAwayReadsAbsentEverywhere`: at day 598 `OverallOpinion` returns
   `(0, false)` while `Known` still returns true — which is also why the gate does
   not use `Known`.
2. **Judgement and spending are separate interfaces.** `Decide` never moves a
   counter; `Reserve` lives on `ContentMeter` and has exactly one call site
   (`fulfiller.charge`), deliberately *after* every reason a request can die that
   is not the requester's fault — transport refused, beaten to the handle by a
   faster peer, fulfiller cap backing off. A policy that decided and spent in the
   same call would let a peer's failed fetch drain a stranger's window, and no
   amount of tuning the constants fixes that.
3. **The window books the bytes that actually left.** `charge` releases the
   surplus when the grant exceeds the ask (32 items left, 3 ids asked) and
   `refund` returns a booking whose sends all failed. A trusted requester takes
   the uncapped branch and touches no bookkeeping, but still goes through
   `Allowance.Fit`, so there is one delivery path rather than two that can drift.
4. **The WoT leg is cached because it must not be a read.** Doctrine 3, applied
   to the composition root: this binary keeps **no resident WoT engine** — every
   module calls `wot.Rehydrate` per operation — so an unauthenticated want
   arriving on a socket would otherwise buy a whole-graph rebuild, once per want,
   paid for by whoever sends the want. `warm()` reads synchronously at install so
   a restart does not greet known peers as strangers; after that the request path
   only ever answers from the snapshot in hand and kicks a reload behind it.
5. **A missing host facility stays a nil input.** `servingInputs` leaves
   `FollowsMe`/`IFollow`/`ServedUs`/`Trust` nil rather than installing a closure
   that returns false or zero: the gate's documented posture for a nil input is
   "this host cannot tell me", which falls through to the next signal, while a
   closure returning zero means "this host looked and found nothing" — a different
   sentence on the Diagnostics panel and, on the WoT leg, a different verdict.
6. **Both rungs ask the same object, and the cheaper one is not a loophole.**
   `Locations` comes from the policy rather than being read off the verdict at the
   call site, so a peer whose welcome window is spent stays silent on the
   location rung too — a rate limit you step around by asking for the cheaper
   emission is not one (`fulfiller.go:340-351`).
7. **`providing.welcome` carries no `omitempty`.** `[]` means "a gate stands here
   and no stranger has asked"; absence means "this node has no serving policy at
   all". That distinction is the one the panel exists to keep, and it is also what
   makes the engine-boot proof possible — see the test file's note on why the
   pre-ticket decline string disappearing is the other half of the same read.

Deviations from the plan, all deliberate:

- **Both call sites the ticket names have moved.** `pkg/v3/modules/rating/wot.go`
  does not exist — the engine lives at `pkg/v3/wot/wot.go`; the "production wires
  `nil, 0` at engine.go:1894" line is now `engine.go:1978`, inside `startBackfill`
  (`:1926`), and the gate's install is `:2027`. The `nil, 0` itself is still there
  and stays: the gate is installed *after* construction by `SetServing`, which is
  what lets the off posture be the constructor's own.
- **`TrustOracle` was joined, not widened.** The ticket left the choice open;
  widening would have made the Mirror's threshold read a three-state answer it has
  no use for, and the fulfiller's legacy numeric path still needs the old one.
  `mirror.go:93` therefore still compares a bare float against `minTrust` — and,
  since the divergence the ticket asked to be noted is worth writing down, it also
  returns false when the oracle is nil, the opposite default to the fulfiller's
  nil-serves-everyone. Both halves are latent rather than shipped: `NewMirror` has
  no non-test caller (only `mirror_test.go` and `referral_intake_test.go`), and
  neither does `NetworkView.SetTrustOracle` (only `coverage_test.go`). Related,
  and also untouched: `netview.go:106-108` documents that "the app adapts
  `wot.WoTEngine.GetScore` to this interface" — no such adapter exists anywhere in
  `cmd/`, so that comment describes an intention rather than code.
- **The WoT input is the max over tags, not `GetScore(tag, pk)` under a "serving
  tag set".** No such tag set exists in this binary — nothing anywhere lists the
  tags serving cares about — and a single-tag read makes a peer rated only under
  `rust` a stranger to a node whose serving tag is `go`, which is the cold-start
  starvation this ticket is meant to end, arriving from the other direction.
- **The ledger input is ticket 03's `PeerRanker.Credit`**, not a fresh
  `ContributionRepository` read: the ranker already holds the decayed tally of
  which peers answered our fetches, and the spec's single-author rule applies to
  facts as much as to decisions.
- **Migration is proven as decisions and emissions, not as a run-level byte
  diff.** There is no recorded conformance artifact in the repo to diff against,
  so acceptance 4 is asserted as the same fixture with the flag on and off (same
  stranger, answered vs declined, panel present vs absent) plus the engine-boot
  test. That covers the reason string (`ReasonTrustGate` preserved on both
  branches of the legacy path) and the emission set; a real two-build wire diff of
  a simulation run is **not measured** and would be ticket 06/07 work.
- **The Tests section's "with the flag on, existing behaviour byte-identical"
  reads backwards** against design 6 and acceptance 4, which make gated the
  default and the *off* flag the escape hatch. Implemented in that direction: the
  escape hatch is what restores the old node.

**Handoff to ticket 07.** `pkg/hyfsim/relaybackfill.go:203` still builds
`network.NewFulfiller(…, nil, 0)` with no `SetServing`, so **simulated personas
serve everyone** while the shipped app gates. The sim cannot reuse this ticket's
mapping to fix that: `servingGateEnabled` and `servingInputs` are unexported in
package `main`, so a sim gate means either repeating the mapping in `pkg/hyfsim`
or moving it to a shared package. Left as an open question on purpose rather than
decided unilaterally, because it is a measurement decision: a gated sim measures
this ticket's economics, an ungated one measures the pre-ticket network, and the
answer decides what the after-run figures mean.

### Tests

**38 new test functions** across six files, plus one two-subtest boot proof in a
seventh:

`pkg/v3/network/serve_policy_test.go` (11: the requester-fixture contract —
stranger asking for bytes, a spent window, a stranger asking where to look, no
WoT installed at all, the WoT knowing nothing, a *balanced history reading the
same as an empty one*, a thin positive one, one positive point, negative mass, a
distrusted peer asking the cheap question, a peer that reads what we publish, a
peer we follow, a peer that answered our fetches, an unnamed requester, a fully
decayed ledger row and the weakest tally the ledger still keeps — verdict *and*
reason for each on both rungs; signal precedence; the locations capability per
requester; a zero-value gate refusing content and saying so; `Allowance.Fit` as a
fail-closed prefix; the window bounding, rolling over, staying bounded in size,
and surviving concurrent reserves without overshoot; every `Verdict` and every
`Reason` distinct) ·
`serve_gate_test.go` (10: the same decisions through a real `Fulfiller` answering
a peer — a known peer served exactly as before, a stranger keeping the referral
but not the inventory, silence for a distrusted requester, byte and item caps
truncating rather than refusing, a spent window silencing both rungs, a failed
delivery refunding, a 36-fetch sweep over six handles that cannot outrun one
window, and a node with no policy still emitting the legacy reason) ·
`cmd/hyfae_ffi/wire_wot_trust_test.go` (5: absent-vs-zero through the real store
and a real `Rehydrate`, then through `Decide`; one graph read per window for 100
*distinct* pubkeys; one reload in flight staying one; a store failure keeping the
last good graph and not retrying per want; a failed boot recovering without a
restart) ·
`wire_serve_policy_test.go` (7: each follow edge earning service end to end with
a third-party-edge negative control, the ledger input being the ranker's own
tally, the WoT inputs keeping `found` at the socket, the reason/precedence table,
flag-off restoring the old node, the config's four states, a nil fulfiller being
a no-op) ·
`pkg/v3/wot/wot_test.go` (+4) and `wot_decay_test.go` (+1) for
`OverallOpinion` ·
`wire_coordination_test.go` (`TestServingGateStandsOnARealBoot`, 2 subtests: the
gate standing on a default boot and the panel absent when disabled).

**Mutation-checked.** Eight mutants, each broken on purpose and each restored
afterwards (md5-checked): swap the two follow arguments (M1), drop `found` and
read the bare float (M2), ignore the config flag (M3), skip `SetWelcomeMeter`
(M4), make the cache always-stale (M5), drop the ledger input (M6), delete the
install call in `engine.go` (M7), typo the `trustGating` json tag (M8).
**Two survived the first battery, and both survivors were my tests being
vacuous, not the code being fine:**

- **M1** — a follow in either direction earns `VerdictTrusted` with identical
  emissions, so no amount of wire assertion can see the swap. Fixed by
  extracting the mapping into `servingInputs`, a pure function of its arguments,
  and pinning the reason strings and their precedence in
  `TestServingInputs_EverySignalNamesItself`. The emission tests' comments and
  the file header now say which claims they cannot hold; the header records that
  the first version of the file claimed otherwise. Worth knowing generally:
  **the snapshot records reasons for refusals and not for services granted**, so
  at emission level a gate's direction of judgement is not observable at all
  today.
- **M5** — `assert.Equal(t, 2, readCount())` passes on a cache that reloads per
  ask and has simply not finished. Fixed with
  `assert.Never(readCount > 2, 200ms)`, which is the only way to say "no second
  reload was started" rather than "not yet".

**Suite status.** `go test ./...` exit 0 with zero `FAIL` lines; `gofmt -l`
silent on every file this change touches. Eighteen other files under
`cmd/hyfae_ffi` and `pkg/v3/network` (including `p2p/swarm` and `yggdrasil`) were
already formatter-dirty before this change and are left that way per CLAUDE.md —
none of them is a file this ticket edited, and running a tree-wide format would
have buried a 17-file diff under whitespace.
