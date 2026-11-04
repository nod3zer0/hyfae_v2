# Ticket 08 — friends feed population, cast names, expertise interaction

**Status:** resolved.
**Follow-up to:** [07-web-run-findings.md](07-web-run-findings.md) (the
first real browser run).

## Findings (second manual browser pass, 2026-11-04)

After ticket 07's fixes shipped and the store was reseeded, the seeded
account's home surfaces still undercooked the pitch:

1. **Home showed only 3 posts, only one of them rated.** The Following
   tab's author set is `follow.list`, not friends — and the demo
   followed only art and fay on the seeded store, so dee's and cay's
   cards never appeared. Exactly three cards across two authors, and
   only the showcase post carried preexisting ratings.
2. **Every expertise chip read the same ~3.1.** A single aged compass
   rating plus a setTrust row compress toward the prior (W=2), so every
   authored cell rounded to the same number. Nothing visibly *moved*
   trust between posts.
3. **People rendered as pubkey prefixes.** The cast's names existed only
   in scenario comments; nothing ever wrote kind-0 profile events, and
   the First Run tour path never pushed profile.set through the seam.

## What was implemented

### Follows (finding 1)

`follow.add` for dee and cay at day −14 (`scenario.go`). The friends
feed goes from art+fay's three cards to eight cards across four tags
(cultivation, substrate, foraging, fermentation), and cay's distrusted
bleach post lands *in* the curated feed — a follower whose card the
trust engine visibly discounts. gus stays deliberately unfollowed: the
spam card belonging to All but not Following is the personalization
pitch.

Following aluminum follows broadcast audiences: a followee who rates
becomes a trust-share sender. cay's day −2 rating of the showcase post
makes him the **fourth share sender** (`expectShareSenders` 3 → 4, and
the demo now receives dee's, fay's, art's, AND cay's self vectors — the
fused showcase trust visibly splits between the dee/cay dissent and the
endorsement pack).

### Names (finding 3)

Eight `profile.set` acts at day −14 (one per persona). `profile.set`
saves the author's own row synchronously but publishes the kind-0 on a
goroutine, so a **new `drainProfiles(ctx, demo, cast)`** in
`demoseed.go` polls `profile.get` for every cast pubkey through the
demo engine until the names have federated to the demo store (deadline
30 s, matching `drainTrustShares` discipline: poll a counter, never
sleep). `seed_profiles_test.go` pins all eight names plus the exact
four-person follow set.

### Cross-ratings (finding 2)

Day −2 gains four cross-ratings so cards outside the showcase carry
visible ratings and cells move each other:

- cay rates the showcase post `art#0` (0.5/−0.4) — the fourth share
  sender AND a second dissent leg in the fan-in.
- art rates `fay#0` (0.85/0.7); fay rates `dee#2` (0.75/0.6).
- **dee rates `fay#1` (0.35/−0.3)** — the counterweight whose sign is
  load-bearing (see Hazard below).

## The hazard this surfaced (dee's fan-in leg muted)

Following dee flipped him into `isGraphMember(dee) == true`, which
activated mechanism-A's endorser trust machinery against him:

- `rating.go`'s `recomputeAfterOwnRating` — after every demo rating,
  each *other* graph-member rater of that post gets their trust under
  the post's tags **absolute-set** from alignment material
  (`recomputeEndorserTrust` → `applyTrustLocked` → `SetSelf`; the
  manual `setTrust 0.9` cell is NOT fused in).
- Pairs are computed **query-time** from the ratings table
  (`EndorserAlignmentForTag`), so a pair exists as soon as both halves
  are judged — whenever the newer half lands.
- Matching is **sign-only**
  (`EndorserAgreement·(2·SelfQuality−1) > 0`); the magnitude of either
  rating is irrelevant.

Two cultivation pairs existed for dee: his load-bearing showcase
dissent (`art#0`, agreement −0.5 vs demo's quality 0.9 — unmatched, by
design) and `fay#1`, which unknowingly carries the cultivation tag with
demo's day-0 verdict on the negative side (quality 0.3). dee's first
draft rated fay#1 with agreement **+0.3** — a positive lean against a
negative-side verdict = *unmatched*. Both pairs unmatched → alignment
evidence R=0, W≈1.96 → belief exactly zero → the discount made his
whole fan-in leg `discountedW = 0` (muted), observed live in the
seeded store.

The tell that pinned the mechanism: changing dee's *quality* (0.6 →
0.35) changed the cited cell **byte-identically** — agreement sign, not
quality, decides matching. The fix flips dee's agreement to **−0.3**
(dee shares the demo's "this batch failed" verdict), making the pair
matched: dee's cultivation cell recomputes to R≈0.98/W≈0.98, belief
clears zero, and the friend's leg re-enters the fan-in **discounted to
half weight — the friend who dissented once, visible but not muted**.
That half-heavy leg IS the dissent story the showcase wants, so the
dissent itself was never touched.

Comment in `scenario.go` records the sign-only rule next to the act so
the hazard cannot be quietly reintroduced.

## Verification

- `go test ./pkg/v3/demoseed/` — green (full suite, 5.98 s), including
  the new `TestSeededProfilesCarryNamesAndFollows` and the fan-in test
  with all four legs unmuted.
- `go test ./cmd/hyfae_ffi/ -run TestDemoSeed` — green.
- `make wasm` rebuilt so the web tier ships the new scenario.
- **User step:** reseed via the demo row's reset — names, four feeds'
  cards, and the moved chips only materialize on a fresh seed. Expected:
  Following shows 8 cards across 4 tags with names; dee's cards carry
  ratings; expertise chips vary per person/tag; the showcase fan-in map
  shows four legs with dee's discounted.

## Deliberate non-goals / open notes

- fay is now the only fermentation expert dee endorses; more cast
  cross-endorsement would require new posts — punt unless the next run
  shows a flat surface again.
- The seed remains bench-deterministic in all counter pins
  (`seed_counters_test.go` updated: `peerShareSenders` 4);
  `demoseed_test.go`'s fan-in message updated to name all four senders.
