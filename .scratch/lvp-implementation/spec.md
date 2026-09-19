# Spec: Topic-relay discovery (ticket 10)

**Status:** ready-for-agent

## Problem Statement

From the user's perspective: they follow a tag — say some niche subject none of
their friends write about — and the Hyfae app shows them an empty feed, forever.
Not because nothing exists, but because the only relays the app knows to ask
are the three hardcoded day-zero bootstrap relays (`relay.damus.io`,
`nos.lol`, `relay.nostr.band`), and none of those carry the tag's community.
The relay set the user's friends got them to (ticket 04's convergence) is
good for content their *friends* touch; it says nothing about a tag nobody in
their circle has posted yet.

From the network's perspective: the day-zero seed is, by design, a boot
loader — the ADR that introduced it calls a fixed relay list "failing to
demonstrate the product's core resilience claim" — and it has quietly become
the whole answer. The mechanism that was supposed to take over from it was
never built.

## Solution

A user who *did* find a good relay for a tag can say so — one ordinary signed
event, "I find relay R useful for tag T", published under their own identity.
Users reading those signals don't count them; they weigh them, through their
own trust graph, exactly the way every other signal in the network works: a
relay recommendation from someone I trust moves my client, a recommendation
from a stranger doesn't. When enough trusted signals point at a relay I'd
never heard of for a tag I care about, my client connects to it — alongside,
never instead of, the coverage-based convergence I already have. The
bootstrap seed stays what it was always meant to be: ignition for day zero,
not the discovery mechanism.

## User Stories

1. As a user who found a relay active for a niche tag, I want to tell the
   network "this relay is good for this tag," so that people who trust me
   don't have to rediscover it blind.
2. As a user, I want my own signal about a relay to be a signed event from
   my identity, so that no one can forge relay recommendations in my name
   and my signal carries the same authenticity as everything else I publish.
3. As a user, I want my client to recommend relays on my behalf when it has
   direct evidence — a relay that consistently served good content for a tag
   I follow — so that good discoveries propagate without me doing clerical
   work.
4. As a user following a tag my friends don't touch, I want my client to
   learn which relay to ask from *people I trust*, so that an empty local
   feed can become non-empty.
5. As a user, I want a stranger's relay signal to have no effect on my
   client, so that someone I don't trust can't steer me toward a hostile or
   useless relay.
6. As a user, I want two trusted friends' conflicting relay signals for the
   same tag resolved by how much I trust each of them, so that the resolution
   reflects my own relationships, not a global vote.
7. As a user, I want relay adoption from signals to compose with the
   follow-based convergence I already have, so that topic discovery adds
   candidates without ever replacing the coverage selection that keeps my
   friends' content reachable.
8. As a user, I want my WoT in a flagger—or a signaler—to decide whether
   their signal affects me at all, so that no aggregation of strangers can
   outvote one person I actually trust.
9. As a user on a fresh install, I want the bootstrap relays to connect me
   long enough to learn my friends' relay lists and their topic signals, so
   that the hardcoded seed stops mattering quickly rather than defining my
   network forever.
10. As a user, I want a signal I issued to be retractable by convention —
    signaling is an ongoing statement, not a permanent record — so that a
    relay I once found useful and no longer do stops being recommended by me.
11. As a client developer, I want the signal to be an ordinary Nostr event
    any client can produce, so that interoperable tooling can emit or consume
    relay signals without Hyfae-specific machinery.
12. As a privacy-conscious user, I want my topic signals to say "relay R is
    useful for tag T" and nothing about *what I read*, so that issuing a
    signal is not a confession of interest in the tag.
13. As a user, I want my client to prefer exchanging topic signals with
    trusted friends directly where possible, so that useful signals don't
    depend on a public relay choosing to carry them — with public-relay
    reading as the baseline that always works.

## Implementation Decisions

- The signal is a **`kind:30002` Nostr event** — reused, not invented, per
  ADR 0011's reuse-by-default policy. `kind:30002` joins `kind:1985` in ADR
  0023's reused-but-loaded list.
- The signal's payload is the pair (relay URL, tag): a relay-address tag
  plus a `t` tag. Issuing one is a statement *by the signer about a relay's
  usefulness for a tag* — deliberately not a statement that the signer reads
  the tag (story 12): the meaning is "this relay serves this tag well."
- Signals are **WoT-weighted on consumption, never aggregated raw**. The
  weight is the existing trust the reader has in the signaler — the same
  per-tag-capable trust the rating module already computes. No stranger
  weight equals no effect (story 5); conflicting trusted signals resolve by
  the reader's own trust values (story 6).
- The component lives in the **`network` package** beside the existing
  `signaler` (NIP-65 relay-list signaling) as a sibling — same package,
  separate concern. It subscribes to `kind:30002` through the engine's
  normal subscription machinery and exposes its output to ticket 20's query
  routing as *per-tag relay candidates*.
- **Composition contract with ticket 04's convergence**: convergence
  (`SelectByCoverage`) remains the sole decider of *coverage* — which relays
  keep the user's follows reachable. Topic discovery is an additional input
  that can only *add* a relay to the connected set for a tag, never veto one
  convergence selected. A relay adopted via topic signals is justified by
  tags; a relay adopted via convergence is justified by coverage; the union
  is the connection set.
- **No new persistent store for v1.** Signals are consumed, weighted, and
  held in memory for the session; the WoT weight is recomputed from the
  trust graph on each read, so a stale signal about a since-departed friend
  carries no weight. If profiling later shows cold-start gaps (a user wants
  yesterday's signals before the subscriptions refill), a repository
  persistence layer is a follow-up, not part of this ticket.
- **Friend-to-friend direct exchange** of the signal — the same pushed
  coordination channel trust-shares already use — is named by ADR 0013 as
  desirable future work. Reading signals back off public relays is the
  baseline that ships in this ticket; direct exchange is an optimisation
  layered on later (story 13), deliberately not in scope here.
- **Self-signaling is allowed and encouraged** (story 3): the client may
  issue signals on the user's behalf from direct evidence — a relay that
  repeatedly served good content for a followed tag. ADR 0008's "ratings
  must be issued directly" rule applies to ratings, which feed trust and
  therefore propagation; a relay signal feeds nothing but relay hints and is
  correspondingly lower-stakes.
- **Retraction by re-issue** (story 10): `kind:30002` is parameterized-
  replaceable. Issuing a fresh signal for the same (relay, tag) pair
  supersedes the old one by the same identity — no deletion primitive, no
  tombstone.
- **Ticket 20 consumes this ticket's output**: topic discovery emits
  per-tag relay candidates; ticket 20's feed routing decides when a
  tag-scoped query consults them. The two are separate tickets because the
  criteria that prove "signals work" are disjoint from the criteria that
  prove "feeds route by them".
- **Trust source**: per ADR 0008/0009 the weight is derived from the
  reader's per-tag trust in the signaler where the trust graph has tag
  granularity, and from their overall trust in the signaler otherwise. A
  signal never *creates* trust and never propagates through the trust
  vector — it is consumed at one hop: reader's trust in signaler, full stop.

## Testing Decisions

- **One seam: the engine boundary**, matching tickets 04, 13, and 16. All
  tests drive a real `engine.Engine` against `enginetest.FakeNetwork` with a
  sqlstore `:memory:` store — the same harness as the existing network
  tests. No new seams introduced.
- A good test asserts **externally observable behaviour only**: "publishing
  a signal puts a `kind:30002` event with the right tags on the fake
  network"; "after a trusted peer's signal, the topic-discovery component
  offers that relay as a candidate for the tag"; "after an untrusted peer's
  signal, it offers nothing"; "convergence's coverage selection is
  unchanged by the presence or absence of topic signals (the union, not the
  replacement)". It never asserts internal call sequences, intermediate
  data structures, or goroutine counts.
- **WoT integration is tested through a real `wot` engine instance** fed
  the trust scenarios the behaviour needs (trusted signaler, untrusted
  signaler, two conflicting trusted signalers) — the same pattern the
  rating module's propagation tests use, not a stubbed trust oracle.
- Prior art: `network/convergence*_test.go` (selection honoured), the
  backfill tests (fake-driven multi-user flows), the rating module's
  `enginetest` tests (cross-user trust effects).

## Out of Scope

- **Ticket 20 (feed routing)** — what queries *do* with topic-discovered
  candidates. This ticket emits them; routing them is ticket 20's job.
- **Direct friend-to-friend signal exchange** — ADR 0013's named future
  work; the public-relay baseline ships here first.
- **Signal persistence across restarts** — in-memory for v1, weighed live
  from the trust graph.
- **Relay operator behaviour** — nothing here asks relays to do anything;
  signals are client-side events, and relay operators keep no special role
  (ADR 0022's no-admin thesis applies).
- **Trust propagation changes** — this ticket consumes the trust graph as
  it exists. Whether ticket 09's propagated vector should feed the weighting
  is ticket 09's own open integration question, not this ticket's.

## Further Notes

- Origin: ticket 10 (`issues/10-topic-relay-discovery.md`), whose criteria
  this spec elaborates; the split of feed-routing into ticket 20 was decided
  during the tracker-reconciliation review
  (`.scratch/tracker-reconciliation/issues/02-ticket-10-disposition.md`).
- Design authority: ADR 0013 (discovery + convergence), ADR 0011 (reuse),
  ADR 0008/0009 (trust semantics), ADR 0023 (kind registry).
- ADR 0013's one ambiguity this spec resolves: the ADR doesn't say whether
  signals persist or how retraction works; this spec chooses session-memory
  and replaceable-kind re-issue respectively.
