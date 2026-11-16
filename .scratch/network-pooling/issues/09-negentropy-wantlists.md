# 09 — Negentropy reconciliation for want-lists

Status: resolved

## Problem

Phase-A discovery (kind 30008 want → Have id lists) costs bandwidth proportional to the *responder's matching set*, not the difference between the two nodes. Two peers holding 10 000 overlapping notes by a followed author exchange thousands of ids they both already have — delta suppression only stops *repeats within one handle*, not ids the requester already holds (the responder does not know the requester's set). The follow-observed report (ticket 08) names *who* a node is behind on; computing *what exactly* is missing still burns Have rounds proportional to set size.

NIP-77 negentropy (set reconciliation: sorted-range fingerprints, bandwidth proportional to the symmetric difference, not the sets) is the standard nostr answer. An extension to the want-list plane would make gap-fill cost O(missing ids) instead of O(matching ids).

## Design sketch (to be grilled before implementation)

1. **A new phase-A mode on WantList**: `Mode: "negentropy"` (or a sibling kind) — instead of answering with a Have id list, the responder engages in reconciliation over "ids matching this filter".
2. **Frame transport**: negentropy is a message-pair protocol (init → response, possibly multiple rounds). Relay-mode custom ephemeral kinds (the 2100x family) carry the frames, p-tagged to the counterparty; direct mode runs them over the authenticated connection where available. Relays cannot content-filter frames — the p-tag addressing and existing serve-gate/byte budgets bound the surface.
3. **Set scoping**: the responder's set is "ids matching the want's filter"; the requester's set is "ids I already hold that match the same filter". Both sides compute locally; only fingerprints cross the wire until the final delta (a privacy improvement over today's Have: the responder never reveals its full holdings, the requester never reveals its full set).
4. **Composition with ticket 08**: the follow-observed comparison names the author; a negentropy-mode author want then computes the exact missing ids — "who, then what", replacing blind `Since`-wants whose Have answers re-enumerate everything.
5. **Budgets**: reconciliation rounds metered by the existing ServePolicy rungs and welcome-byte budget; a peer forcing large reconciliations pays from its own headroom (the `charge/refund` seam).

## Open questions

- Library: go-nostr ships a negentropy implementation — evaluate whether its frame format can ride the existing coordination kinds or needs its own.
- Do relays in the wild break on unknown ephemeral kinds with large-ish payloads (frame size vs `max_message_length`)? Measure on the fixture net first.
- Multiple simultaneous reconciliations per peer: cap (one outstanding per want content-identity, the `wantKey` discipline).

## Acceptance (when implemented)

- Two fixture-net nodes with 1000 shared + 5 divergent ids reconcile the 5 with frames whose total bytes are bounded by a function of 5 (measured, not set-size).
- A peer attempting unbounded reconciliation is cut off by the serve budget (existing test shape).
- Falls back to plain Have when the responder does not advertise the mode (capability negotiation on the watermark/relay-list surface or a WantList field).

Status: resolved

## Comments (grilled 2026-11-16, implemented same day)

Grilled decisions: go-nostr nip77 core (already a dep, pure Go); frames on kind 21009 (peer-to-peer over our coordination plane — NIP-77's relay envelopes don't apply, our counterparty is a client); author-scoped sets composing with 08; one-way (requester learns its missing ids, fetches via ordinary phase-B); caps 10k/4096/one-per-peer with byte-rung metering; first-responder claimant lock; AnswerTTL fallback to plain want only on the capable-but-silent path; fingerprints' privacy accepted for now (the responder learns approximately the requester's holdings of that author — future work lands in the capabilities doc's keys).

Implementation: network/negentropy.go — RequestAuthorReconciliation (capability-gated, one outstanding per author+peer), RecordReconciliationFrame (claimant lock, rounds, HaveNots -> wanted/fetch), Fulfiller.OfferReconciliation (location rung + emission budget, sealed author set, LRU sessions, set-cap fallback to a handle-correlated Have), gap flow prefers reconciliation for capable reporters, RecordHave drops the correlated session. Tests: negentropy_test.go — wire round-trip, missing-capability-never-attempts, the scripted scenario (bob misses 5 of carol's 35 notes alice holds; frames compute the difference; fetch delivers verbatim), serve-gate path. All green.
