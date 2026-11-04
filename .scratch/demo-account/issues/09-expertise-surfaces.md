# Ticket 09 — trustworthy expertise surfaces

**Status:** in progress (Part A landed; Part B = frontend pending).
**Follow-up to:** [08-feed-names-follows.md](08-feed-names-follows.md).

## Findings (third manual browser pass, 2026-11-04)

1. **Most posts carry one tag → one valued chip.** Of 11 posts, only
   the showcase post had 2 tags; every other card showed a single
   (valued or unvalued) chip.
2. **Trust Reputation radars max at 2 axes** (dee: foraging,
   fermentation). Radar axes derive from the tags of the viewer's own
   rated-post history, so an author needs rated posts under ≥3 tags.
3. **Every card reads "Thread (0)"** except the two that got comments
   back in ticket 02.
4. **No rater popularity on cards.** Twitter-style decks show a count
   next to the action; the Rate button had nothing (the wire carries
   `numRaters` on every row, the frontend parses it into `likeCount`,
   and nothing rendered it).
5. **Scale confusion:** the card chip shows ×5 ("2.3") while the
   "Why this trust score" sheet shows the raw cell ("0.46") — same
   number, two scales, no bridge.
6. **The fan-in sheet hides its inputs:** only fusedP is painted;
   per-leg numbers (trustP/trustU, reportedR/W, discountedR/W) ride the
   response and the parsed model but never reach the canvas.
7. **"We need a real expertise chart to demonstrate our network."**

## User decisions (2026-11-04)

- /5 scale everywhere; the raw 0.46 stays as secondary detail.
- Both charts: the enriched profile radar AND a network expertise
  matrix on the People surface.
- Rater count = per-post rating count next to the Rate button (like
  other social networks), not an aggregate per tag.

## Part A — seed content (this change)

- dee#2 (chanterelle brine) → `[fermentation, foraging]`: foraged
  mushrooms in brine; the demo's day-0 0.9 rating now feeds both axes,
  and the card shows two valued chips.
- fay#1 (the flop) → `[cultivation, substrate]`: a spent-ground block
  is a substrate story too; the demo's day-0 0.3 rating feeds two axes,
  giving fay a fermentation/cultivation/substrate radar.
- **art#1 stays `[substrate]`-only** (intentional deviation from the
  approved plan): re-tagging it `[substrate, cultivation]` would route
  the day-0 0.45 rating into art/cultivation's compass and homogenize
  BOTH of art's axes to ≈2.3 — the exact flatness this whole round is
  aimed at. art keeps cultivation ≈(day −10 0.9 evidence) vs substrate
  (0.9 aged + 0.45 fresh).
- NEW dee#3 post at the end of day −2: stove-dried ceps,
  `[preservation, foraging]`; demo rates `@by:dee#3` (0.8/0.6) at day 0.
  dee's radar reads foraging (3 rated) / fermentation (1) /
  preservation (1).
- Two more comments (finding 3): art on fay#1, fay on dee#2 — threads
  show on four posts now. `post.commented` lands on the root authors
  (fay, dee), so the demo's notifications pin (8) stands.
- Counter pins: `feedRows` 11 → 12 (seed_counters_test, FFI x3,
  seed_feed message); history rows 8 → 9 (eight stated ratings + the
  repost-derived row).

### Trust-machinery side effects (checked before landing)

- dee/cultivation alignment untouched (dee has no cultivation posts) —
  the ticket-08 unmuted leg survives.
- fay#1's new `substrate` tag means demo's day-0 rating now ALSO
  recomputes dee/substrate alignment (art#0 pair unmatched + fay#1 pair
  matched): dee/substrate cell ≈ R 1.0 / W 0.96 — an honest mid-value
  the network matrix displays. No test pins it.
- dee#3's `[preservation, foraging]` rating is pure compass (dee has no
  doubly-judged posts under either tag) — no alignment writes.
- fay/fermentation gains a matched alignment pair (fay-rated dee#2 at
  0.6 agreement vs demo's 0.9 quality, same side): cell R≈1.55/W≈0.5.

## Part B — frontend (pending)

See plan: Rate (N) count from `display.likeCount`; /5 unification in
the trust sheet (node + sentence l10n keys); per-leg numbers on
`_PeerNode` + legend formula line; optional second (own-quality)
polygon + per-axis rated-count captions in `RadarChart`; network
expertise matrix widget fed by `networkGraphProvider`
(`rendezvous.graph` `trustTags`), reachable via a Map/Expertise switch
in `NetworkMapScreen`. Doctrine: tokens only, ≥11px painter words, no
new `fontSize:` literals, caller localizes, legends share paint
constants with the canvas.

## Verification (Part A)

- `go test ./pkg/v3/demoseed/ -count=1` — green (6.6 s).
- `go test ./cmd/hyfae_ffi/ -run TestDemoSeed -count=1` — green.
- gofmt/vet clean on touched files.
