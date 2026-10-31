# 05: Trust-gated serving — indexers serve the people they trust

Status: open
Blocked by: none (seam is live; policy choice is the only design work)

## Problem

The founding design says clients act as caches and indexers **for people
they trust**. The fulfiller has the exact seam — `NewFulfiller(conn,
store, self, trust TrustOracle, minTrust)` with "a requester below
minTrust is ignored" (fulfiller.go:51-55) — but production wires
`nil, 0` at engine.go:1894: everyone is served. Two costs: upload on
behalf of strangers (the DoS surface the comment mentions), and the
social locality that makes referrals valuable is unused.

## Design

1. TrustOracle = the v3 WoT module (`wot.GetScore(tag, pk)` — the
   in-memory tagScores path used by post.go's AuthorTrust), scoped to the
   serving tag set, plus the contribution ledger as the own-experience
   anchor (a requester who previously served *us* counts positively —
   main-functions ticket 05's own-experience semantics).
2. Policy (open question in the spec, default proposal):
   serve if follows(requester) OR ledgerScore(requester) ≥ floor OR
   wot score ≥ minTrust; strangers get referrals (ticket 02) but no
   bytes. Config escape hatch to today's serve-everyone posture.
3. Serving is never correctness-critical: delivered notes are verbatim
   and self-verifying (fulfiller comment), so gating affects
   availability economics only — no trust needed for integrity.

## Where

- `cmd/hyfae_ffi/engine.go:1894` — the one-line wiring change + config.
- `pkg/v3/modules/rating`/`wot.go` — score source.
- `pkg/v3/repository` contribution ledger — anchor read.

## Acceptance

- An anonymous, never-seen requester's want is not served
  (and receives at most a referral, per ticket 02, if implemented).
- A follow or reciprocity-positive requester is served identically to
  today.
- Config flag restores serve-everyone; default is gated.

## Tests

- Contract (doctrine 2): three requester fixtures (stranger / follow /
  ledger-positive) against a wired fulfiller — assert serve/no-serve
  outcomes and that a declined want produces no Have emission at all.
- Amplification (doctrine 3): a fresh-handle sweep from below-trust
  requesters costs zero outbound payload bytes (only the ledger write
  path stays) — assert with counting fakes.
- Migration: with the flag on, existing behaviour byte-identical
  (conformance suite rerun).
