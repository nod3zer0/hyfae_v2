# Trust shares propagate along follow edges, not just friendships

Date: 2026-10-19
Status: superseded by ADR 0050 (public trust-shares replace follow-scoped, gift-wrapped delivery)

This document records the follow-edge design implemented on 2026-10-19.
Its recipient selection, receiver follow gate, gift-wrapping, follow-based
consent model, and per-follower costs no longer describe the implementation.
ADR 0050 and the retire-friendships specification record the replacement.
The `wot.IngestBulk` threshold and self-vector-only propagation remain in
force.

## Context

ADR 0009 ("Trust propagation") — through its own-opinion broadcast — made the rating module gossip each
node's **self vector** — its own `RateRequest` judgments — to its
accepted friends, sealed gift-wrapped per recipient, to be ingested by
`wot.IngestBulk` into the receivers' peer matrices. The formula
`S[a] = W1·t[a] + W2·W3·(Σₙ t[n]·M[n][a] / Σₙ t[n])` needs received
shares to have anything to weight: with an empty peer matrix the WoT
reduces to the node's own ratings alone, and the second term — the
part that makes the web a *web* — is dead code.

The 2026-10-19 overnight simulation run (400 turns, six LLM personas)
proved the friend-only audience never fills:

- The simulated cast follows densely but almost never completes a
  friendship handshake (a two-message request/accept dance is a high
  bar for a chatty persona, and it turns out to be a high bar for real
  users too — most real Nostr-style graphs are follow-heavy and
  friend-light).
- Result: `broadcastTrustShare` had an empty recipient list run after
  run; peer matrices stayed empty; every persona's feed placement
  stayed unpersonalized — the exact failure mode the metrics surfaced.

The chicken-and-egg has a second layer: `wot.IngestBulk` gates senders
through `isSenderTrusted` at `IngestThreshold` (0.1) — a sender with no
score in the receiver's self vector has its shares dropped. That gate
is deliberate (it is what keeps a stranger flood from poisoning the
matrix), but with a friend-only audience it never even got the chance
to evaluate a share.

The ticket that proposed seeding friendship handshakes into the
simulation was rejected by the user on the spot: *"We need to rethink
the propagation of wot as direct friendships seems like too high of a
bar for this."* The bar is the product's problem, not just the sim's.

## Decision

The trust-share audience is the **follow graph**, and consent is the
follow itself:

- **Sender side** (`rating.broadcastTrustShare`): recipients =
  accepted friends ∪ the followers of self (`FollowRepository.
  ListFollowers` — the reverse `follow_edges` lookup, indexed). A node
  that is both friend and follower receives exactly one sealed copy
  (sorted, de-duplicated, deterministic).
- **Receiver side** (`rating.ingestTrustShare` → `trustedShareSender`):
  a share from `sender` is honored iff `sender` is an accepted friend
  **or** `sender` is in *the receiver's own* follow list
  (`FollowRepository.List`). The receiver never trusts its way through
  someone else's graph: shares cross exactly the follow edges pointing
  at the sender, and each receiver independently decides which of those
  edges it consumes.
- **Wire format unchanged**: per-recipient sealed gift-wrap,
  self-vector-only broadcast (a node never re-gossips shares it
  received — loop-freedom of ADR 0009 is preserved verbatim), same
  `TrustShareDebounce`.
- **Quality gate unchanged**: `wot.IngestBulk`'s `IngestThreshold`
  still decides whether an admitted sender's scores are worth
  ingesting. The follow edge opens the door; the score threshold still
  decides how much the opinion counts. No change to the wot engine.

The rating module already held a `FollowRepository` (plumbed, unused —
its `st.follows` field dates from the original wiring); this decision
gives it its job.

## Consequences

**Privacy stance, on the record.** Your ratings of *public* posts
become visible to your followers, sealed (only the recipient can open).
This is a deliberate relaxation of the friend-only scoping, and it is
defensible because: (a) the underlying judgments are already public —
they aggregate into the post's public compass (`numRaters`,
`avgQuality`, `avgAgreement`); (b) delivery stays per-recipient sealed,
so followers learn *your* vector, not each other's; (c) the recipient
set is your own follower list — people who publicly subscribed to your
output. The friend-only option can return later as a *tightening*
(per-share audience setting); the current shape is what makes the WoT
function at all on realistic graphs. Users who want a smaller audience
unfollow — the follow graph is already the product's consent surface.

**The sim bootstrap.** The follow audience only helps if self vectors
have content. The overnight run also proved the LLM cast rates almost
never on its own, so the harness now couples comments to ratings (a
comment carries `agreement`/`quality`; the driver lands them as a
rating of the root post — sim-local policy, engine contract untouched;
see the hyfsim ticket 04 record). With comment-coupled ratings seeding
self vectors past `IngestThreshold`, follow-edge shares actually land,
and personalization closes end to end.

**Costs.** A node with many followers signs and seals one envelope per
follower per debounced broadcast — the same per-recipient sealing the
friend path already paid, at follower scale; the debounce absorbs
rating bursts. The reverse lookup is an index scan over
`idx_follow_edges_followed`.

**Tests.** `TestRating_PropagatesATrustedFollowingsBroadcast` (follows
alone carry a share), `TestRating_FollowingDoesNotOpenTheWrongDirection`
(alice following bob must not make bob's broadcasts honored from alice —
edges point at the sender), and the pre-existing friends-path tests,
which all stay green: friends remain in the union.
