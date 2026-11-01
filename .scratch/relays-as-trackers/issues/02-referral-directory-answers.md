# 02: Referral directory answers ("does anyone know where X is?")

Status: resolved 2026-11-01, with one open item for ticket 05 (below)
Blocked by: ticket 01 (referrals are only credible once everyone
publishes own lists; the hook can be built behind the same wiring)

## Problem

The want-list answers only from holdings: a peer that doesn't hold
author X's content stays silent (fulfiller.go discovery phase, ids
only), so no *location* information flows on a miss. Meanwhile every
node persists exactly that location knowledge — the `nodeRelays` table
of peers' NIP-65 lists, plus SeenOn provenance on held events. Turning
misses into referrals makes the want-list a gossip directory: "hey, does
anyone know where user X is these days?" is answered by the trusted
neighborhood in one relay round, the founding design idea.

## Design (agreed 2026-10-31 — decisions 1, 2, 7 of the spec)

1. A directory want is an ordinary 21000 want whose filter names
   authors (already supported — Gap.Authors). New behaviour is on the
   responder side only.
2. **Carrier: a new coordination kind `21007 Referral`** — not a Have
   variant. 21000-21006 are taken (21006 is the WebRTC signaling kind);
   21007 verified free in `pkg/v3/network/events.go`. Rationale: a
   referral grants no bytes and must not overload "I hold" with "I don't
   hold" — the ambiguity Bitswap had to split back into HAVE/DONT_HAVE —
   and it needs its own dampening budget and conformance parser.
   Payload mirrors `NotHeldError.Suggest` (`directfetch.go:22,108`) so
   relay-plane and peer-plane referrals stay interchangeable:
   `{author, relays[], seen_at (the 10002's updated_at), ttl}`.
3. New fulfiller hook (same shape as `SetNameSearcher`/`SetDTagSearcher`
   — engine.go:1898-1931 shows the wiring pattern), e.g.
   `SetRelayReferrer`: when the fulfiller cannot answer an author-shaped
   want with ids, it consults its `nodeRelays` table (and freshest
   SeenOn of held items) and emits the 21007. Untrusted-but-verifiable
   by construction: the referral carries the 10002's timestamp; a lying
   peer can only waste one query round, never poison content
   (BitTorrent/PEX's lesson, minus PEX's unauthenticated-data).
4. **Who may answer: trust-positive answerers only, and no more than 3
   per want.** The responder consults ticket 05's `ServePolicy` before
   referring (decision 9: one policy decides "what may I say to this
   pubkey"), and the requester accepts ≤`BudgetReferralsPerWant` hints.
   An unauthenticated stranger must not be able to steer our queries at
   all — that is PEX's poison vector with a signature on it.
   Degradation is graceful: no referral from strangers simply falls back
   to today's behaviour (our own `relayList.fetch` +
   `FallbackToBootstrap`).
5. **Freshness floor: 7 days, flat**, measured against
   `node_relay_lists.updated_at` (the column exists; the versions table
   can give churn later if a per-author shorter TTL is ever wanted).
   Older knowledge → silence, not a hint.
6. Requester side (Backfill): on referral, merge hinted relays into the
   want's RelayHints for the follow-up fetch — the existing
   Filter.RelayHints/SeenOn machinery (backfill.go Gap.toFilter) already
   carries hints to the query planner.
7. **Loop guard**: an author already asked-about in this request's chain
   is never re-asked, and the chain is capped by the existing `MaxHops`
   (3). Referrals are answers, never forwards — there is no code path
   that re-gossips a received 21007, and a test asserts none appears.
8. Referrals reuse the discovery-phase `AnswerTTL` (no new timer): a
   re-asked gap inside the window is answered once.

## Where

- `pkg/v3/network/referral.go` (**new file** — Code shape rule 1: the
  kind constant, builder, parser and dampening live here, not in
  `fulfiller.go`'s switch) with `referral.go`'s own test file.
- `pkg/v3/network/events.go` — the `KindReferral = 21007` registration.
- `pkg/v3/network/budgets.go` — `BudgetReferralsPerWant = 3`,
  `ReferralFreshnessFloor = 7 * 24h`.
- `pkg/v3/network/fulfiller.go` — the hook + emission call only; reuse
  the delta-suppression/AnswerTTL memory so repeats suppress (doctrine 3).
- `pkg/v3/modules/rendezvous/rendezvous.go` — read side of nodeRelays
  already exists for `coverage.get`; expose the freshest-per-author row
  (with `updated_at`, since the floor is measured against it).
- `pkg/v3/network/backfill.go` — referral intake into RelayHints, with
  the loop guard's asked-set.
- `pkg/v3/network/netstate.go` — referrals emitted/accepted/ignored-stale
  counters (ticket 08).

## Acceptance

- A want for an author the answerer never served returns a signed 21007
  naming the relays of that author's latest known kind-10002, with
  `seen_at` and TTL.
- The requester then fetches those relays without new round trips
  through bootstrap.
- A referral older than 7 days is never emitted; a referral from a
  below-trust peer is never emitted **and never trusted on intake**
  (both directions gated); duplicate wants inside AnswerTTL are answered
  once; more than 3 hints for one want are not consumed.

## Tests

- Wire test (doctrine 1): two fake-fabric neighborhoods on disjoint
  relays plus one bridge peer holding X's 10002 — assert the want gets a
  referral, then the requester queries exactly the hinted relays.
- Conformance (doctrine 2): referral note is signed, carries source
  proof fields, and parsing a forged referral can only affect query
  targeting (assert content verification still gates ingestion).
- Amplification (doctrine 3): K simultaneous wants for the same unknown
  author from K requesters → answer count bounded by the existing
  jitter/marker discipline; no referral is ever re-gossiped (assert no
  second-hop emission exists — referrals are answers, not forwards).

## Implementation notes (2026-11-01)

Landed as one change on top of issue 09. Files, as planned, plus the
composition root:

| File | What went in |
| --- | --- |
| `pkg/v3/network/referral.go` | kind's payload (`Referral`), `ParseReferral`, `newReferral` (the builder that enforces the caps), `trustableAt`, `referralLedger` |
| `pkg/v3/network/budgets.go` | `BudgetReferralsPerWant = 3`, `ReferralFreshnessFloor = 7d` — the first two constants in the file; the older scattered rates stay put for ticket 07's ratchet |
| `pkg/v3/network/events.go` | `KindReferral = 21007`, in `IsCoordinationKind` and `CoordinationKinds` |
| `pkg/v3/network/fulfiller.go` | `refer` hook + `SetRelayReferrer`, `offerReferral` on the miss path, `claimReferral`, the ledger's prune |
| `pkg/v3/network/subscriber.go` | `Requester.RecordReferral`, `case KindReferral` in `ingest` |
| `pkg/v3/network/backfill.go` | `RecordReferral` intake, `relayHint` memory, `hintsFor`, `paginate` aiming, `Pending().ReferralHints` |
| `pkg/v3/network/netstate.go` | `RequestCounts.Referrals`, `PendingReadout.ReferralHints` |
| `pkg/v3/repository{,/sql}` | `NodeRelayListRepository.ListVersion` — the version anchor, so age is measurable |
| `cmd/hyfae_ffi/wire_coordination.go` | `wireRelayReferrer`, the store-side directory read |
| `cmd/hyfae_ffi/engine.go` | the one-line wiring call beside the other hooks |

Decisions worth keeping:

1. **The referral path hangs off the one decline that can be turned into an
   answer.** `OnDiscovery`'s miss used to record `nothing-new` for both "I hold
   nothing" and "someone already announced it"; the default branch now keeps
   `held` (the matcher's answer before delta-suppression) so only the first
   reaches the referral path, and records **exactly one** decline reason per
   request — `offerReferral` returns `""` when it emitted, else the reason
   (`referral-stale`, `referral-repeat`, `referral-unsigned`, or
   `nothing-new` when the directory never heard of the author). Two keys for
   one miss would have broken the answered/received ratio the panel shows.
2. **Age comes from the version anchor, not from the wall.** `ListVersion`
   (added here) reads `node_relay_list_versions`, so an emptied list still
   reports when it was emptied, and a list synced from a backup yesterday is
   as stale as the day it was stamped — which is what the flat 7-day floor
   actually means. `ListVersion` returning 0 (never stored) is reported as
   "unknown author", never as an edition at the epoch.
3. **Only outbox and "both" rows are referred** (the adapter decides): an
   inbox relay is where an author *reads*, so their bytes are not there, and a
   list of pure inboxes must be silence rather than a hint to a dead end.
4. **The ledger is keyed (requester, author), not (handle, author).**
   Backfill re-asks an unfilled gap under a fresh handle every sweep, and an
   author-shaped want is precisely the one that stays unfilled — that is why it
   keeps being asked. Per-handle dampening would therefore have been no
   dampening at all. A side effect of the author half of the key: a want naming
   five authors gets three on the first pass (the per-want cap) and the other
   two on the next sweep, so a wide want is answered completely in two rounds
   instead of being truncated forever.
5. **The intake memory holds a deadline, not a stamp**, and one predicate
   (`relayHint.alive`) answers "is this still a lead" in both the read path and
   the panel — inclusive, matching `trustableAt`, because a hint the intake
   accepts and the read refuses at the same instant reads as a hint that never
   arrived. That boundary was a real bug caught by the tests.
6. **Referrals are never stored, never mirrored, never forwarded.** The
   `KindReferral` case returns before the store and the Mirror see the note, so
   a hint dies with the node that heard it. This is the loop guard, and why the
   kind carries no hop count: the ticket's `MaxHops` chain-guard guards a path
   that does not exist (`MaxHops` belongs to `DirectFetcher`, which *does* act
   by asking the next peer).

Deviations from the plan, all deliberate:

- **The reader lives in the composition root, not in `rendezvous.go`.** The
  ticket put the freshest-per-author read in the module; spec code-shape rule 2
  puts adapters in `wire_coordination.go`, and `NodeRelayLists().List` +
  `ListVersion` already are the read, so the module would have been a
  pass-through. `wire_coordination.go`'s own header had named this adapter as
  incoming.
- **The hint aims Layer 1, not the fetch.** The plan said "merge into the
  want's RelayHints for the follow-up fetch"; a `FetchRequest` is *published*
  to our own outbox rather than aimed at relays, so there is nothing to aim.
  What can be aimed is the historical author query (`paginate`), which is where
  a page of an author's older history is actually read from — so
  `hintsFor(authors)` feeds that filter, read once per gap walk rather than per
  page, so a hint arriving mid-walk cannot move the targets under a cursor.
- **Trust gating is half done, on purpose.** The responder answers only peers
  it would serve (`f.serves(w.From)`, tested). The *intake* gate the acceptance
  names — "never trusted on intake" from a below-trust peer — needs the
  `ServePolicy` seam ticket 05 introduces: `Backfill` today has no trust oracle
  of any kind, and bolting a second one onto it here would have produced two
  answers to "is this peer trustworthy". What the intake does gate on: our own
  echo, the referrer's TTL clipped to our floor, clock skew, not-newer, and the
  per-hint relay cap. **Open item: ticket 05 must gate `RecordReferral`.**
  The exposure in the meantime is documented at the call site and is the one
  `ReplyTo.RelayHints` already carries (a stranger's NIP-10 field reaches the
  same `Filter.RelayHints` today, and `GetHistoricalRelays` dials an
  unresolvable hint as a WSS address): a hostile peer can spend our bandwidth
  on a relay of its choosing, bounded in count by the budgets and worthless in
  effect because nothing a relay returns is believed without its signature.

Counters, since ticket 08 asked for them by name: `emitted/answered.referrals`
(hints given), `received.referrals` (hints seen — including our own echo off
the relay we published to), and the reasons `referral-from-self`,
`referral-expired`, `referral-not-newer`, `referral-stale`, `referral-repeat`,
`referral-unsigned`. Hints *currently held* is `reading.pending.referralHints`.
Accepted is derived, not counted: received minus the `referral-*` declines,
which is why every non-acceptance carries a label.

### Tests

`referral_test.go` (9: grammar round trip, `From` taken from the signature not
the payload, the parse rejections, cap/dedupe/sort, the floor's edge, TTL
clipping, ledger one-per-window and memory bound) ·
`referral_serve_test.go` (15: emission on the author miss, SeenOn-only
delivery, the two "we should not refer" holds, the name-search want a hook
owns, re-ask suppression, prune, stale silence, both budget halves, signing,
the sign-before-claim order, trust gate, one-decline-per-request reconciled
against the snapshot) ·
`referral_intake_test.go` (10, one of them a 3-case table: the hint steering a
real query, self-echo, expired/generous-TTL/future-stamped refusals, the relay
cap, stale-does-not-overwrite-fresh, aging out, the inclusive deadline, memory
bound, and the subscriber neither storing, mirroring nor queueing a hint) ·
`referral_wire_test.go` (2, on the `memNet` fabric: a want out, a hint back and
an author gap that was unreachable in the fixture closed by reading the hinted
relay — with the control asserted first, and the returned bytes checked
verbatim; plus unknown-author silence).

**Mutation-checked.** Every gate above was then broken on purpose, one at a
time, and each break had to make a named test fail: 21 mutations (drop the
per-want cap, widen the freshness floor by 1000×, drop either relay cap, relax
`ParseReferral` twice, force `trustableAt` true, make the ledger always/never
claim, drop the `held`-empty condition, widen `referrable()`, remove the
sign-before-claim order, remove the self-echo / not-newer / memory-bound /
inclusive-deadline branches, unwire the ledger's suppression, remove
`sweepNow`, delete `paginate`'s `hintsFor` call, let the Subscriber's
`KindReferral` case fall through, send to `ref.Relays` instead of `SeenOn`,
rename the counted kind) — **21 killed, 0 survived**, every one by an
assertion rather than by a compile error.

Two of those 21 initially survived, and both were test defects worth
recording because the same mistake is easy to repeat here:

- The Subscriber test fed `ingest` an **unsigned** referral. `NoteStore.Put`
  ignores a note with no ID and `Mirror.qualifies` refuses one, so the
  "not stored / not amplified" assertions passed with the routing case's
  `return` deleted: the fixture never reached the code under test. It signs
  through `SignNote` now, and asserts a non-empty ID before claiming anything.
  (It also asserts `Drain()` is empty — the user-visible half of the same rule:
  a hint must not turn up in the app's note queue either.)
- One mutation was "killed" only because deleting the floor check left an
  unused variable. Rewritten to keep compiling, it then failed two real
  assertions. A mutation battery that reports compile errors as kills proves
  nothing, so the record above is deliberately kills-by-test.

### Suite status, and a pre-existing flake found on the way

Full `go test ./...`: green except `cmd/hyfae_ffi`'s
`TestRelayModuleFfiRoundTrip` ("removed relay still visible in relay.list after
5s"), which reproduced on the **parent** revision at the same rate — 2 of 8
invocations failing at `-count=2` both on this change and on `omsqotny`
(issue 09), the ghost always carrying `source:"discovered", isCustom:false` and
bimodal timing (passes in 0.17 s, fails at the full 5 s poll). Not this
ticket's; it is not load-dependent either, since `-count=2` reproduces it with
one package running. Worth its own ticket — now filed as
`relay-robustness/issues/07-superseded-pump-ghost-relay.md`, with a frequency
table and the three candidate code paths: the lingering row keeps the `relayType`
the test set while losing its `isCustom` flag, which is what the read path does
when the pin is gone but the *pool* still holds the wire
(`relay.list` is built from `ConnectedRelayIDs`, `relay.go:338`) — not the
discovered-relay path re-adding a URL, which was this note's first guess and is
wrong.
