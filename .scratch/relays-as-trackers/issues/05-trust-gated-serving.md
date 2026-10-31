# 05: Trust-gated serving — indexers serve the people they trust

Status: open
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
