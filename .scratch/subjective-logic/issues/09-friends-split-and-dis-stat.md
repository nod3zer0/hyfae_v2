# 09 - Friends-split badge and the shared dis() statistic

Type: task
Status: resolved
Blocked by: 02, 03

## Two deliverables, one statistic

**The `dis()` table.** For every pair of direct friends (and self
vs each friend): mutual disagreement over co-rated posts —
`post_rating` agreement axis, the form ticket 01 picked. Refreshed
on rating ingest, materialized beside the trust graph. Below the
`n_min` co-rating floor → independence (α = 0, today's behavior;
the correction only bites where data exists). This table is the
effort's shared organ — ticket 10 consumes it unchanged.

**The per-post friend fusion.** The inputs: each friend's *stated*
agreement on the post (the only per-post testimony that exists;
`handleFriendAgreements`, `rating.go:598`, is today's complete
picture — a list to eyeball, ADR 0009). New computation: statement
→ opinion (a ∈ [−1,1] maps to b=(1+a)/2, d=(1−a)/2, one unit of
evidence), discount by the reader's trust opinion of that friend —
cross-tag composition = **mean of P over the post's tags** (the
decision-7 choice, min-of-P named as the pessimistic alternative in
the code comment) — then fuse with the **dependence discount**:
where `dis(A,B)` says A and B almost never disagree, B's mass counts
reduced (α = 1 − normalized dis, heuristic per decision 10, not the
formal consensus operator — say so in the comment).

State readout for the UI: **split** (both b and d high, u low —
real conflicting testimony), **consensus** (one side dominant),
**thin** (u high — nobody spoke). Thresholds in the one config
place, justified.

## The legs table and the prohibition (decision 11 — verbatim, this
is the ticket that defines them)

One statistic, consumers differ by legs:

- `(rater A, rater B)` → dependence discount in every fusion (this
  ticket; 05's tally via 03's fusion; 07's endorsers; 10's checks).
- `(author, rater)` → author feedback state (ticket 10).
- `(self, rater)` → display flavor only: the badge can read "your
  usual dissenter approves this".
- **`(self, ·)` never enters evidence weights.** Agreement with the
  viewer is an echo amplifier, disagreement a contrarian amplifier.
  Trust weights testimony; `dis` only counts independent voices.

## UI

Badge in the post view / compass, beside the friend-agreements list
— the list itself **stays exactly as it is** (individually
attributed real stances, trust-ordered; the badge explains itself
against it: "these friends, these stances"). ADR 0009 reasoning
goes in the handler's doc comment so a future reader doesn't
"improve" the badge into a blend. Frontend per the design doctrine
(`docs/agents/design-doctrine.md` — read before UI work); state
colors/tokens from the theme, no raw hex; the split/thin/consensus
states need copy that matches the confidence principle (thin is not
"nobody cares", it's "nobody has spoken yet" — coordinate copy with
`.scratch/transparency-and-confidence`).

Feed-row variant: NOT here — fog (map.md), rides the same read.

## Acceptance

- `dis()` unit: two friends who never disagree co-rating the same
  posts → their joint praise moves b like ~one voice (epsilon-pinned
  vs a single endorser), not like two; the same pair disagreeing on
  half the posts → counts near two.
- Fusion unit: split state reachable and distinguishable from thin
  (the two states the list currently cannot distinguish — this is
  the ticket's thesis sentence).
- ADR 0009 tests all still green (the list is untouched by
  construction — new computation beside it, not inside it).
- Badge renders in all three states + the `(self, ·)` flavor line;
  doctrine guard tests green.

## Answer

**The legs table stores facts; the statistic is derived, never
stored.** `co_ratings(rater_a, rater_b, post_id, conflict,
created_at)` with the canonical pair order `rater_a < rater_b` is the
only schema addition (`repository/sql/schema.sql`). It is refreshed as
a discipline of rating ingest itself — `RatingRepository.Save` ends in
`RefreshCoRater` ("the discipline that keeps the legs table
materialized beside the ratings, never stale"): delete the (post,
rater) rows, re-insert from a self-join of that post's ratings, so a
re-rate flips the conflict without double-counting the post. Because
every row is derivable from ratings alone, `RebuildCoRatings` is the
one-shot repair that brings an older database to exactly what
continuous ingest would have maintained — wotbackfill calls it and
prints "verified: the co-rating legs table matches the rating
history". The test suite pins rebuild ≡ incremental on a perturbed
history.

**The statistic.** `dis(X,Y)` is the Laplace-smoothed sign-conflict
rate `(c+1)/(n+2)` over the agreement axis of co-rated posts —
symmetric, bounded, leniency-robust, the form ticket 01 picked. Zero
("stance unknown") conflicts with nothing. The dependence weight is
`independenceWeight(n,c) = 1` below the `n_min = 5` floor (decision
10: below the floor every pair counts independent, today's behavior;
5 mirrors Community Notes' five-rating bridge floor), else
`1 − |2·dis − 1|`: an echo chamber (dis → 0) and an adversarial
mirror (dis → 1) BOTH read dependent; the coin-flip rate 0.5 reads
fully independent. The unit pins: (9,0) → 2/11, (9,9) → 2/11,
(8,4) → 1, (4,0) → 1.

**The fusion is count addition over trust- and dependence-discounted
voices — the p.231 hybrid heuristic, named in the code comment, NOT
the formal α-consensus operator.** Speakers are trust-ordered (pubkey
tiebreak); each stated agreement `a ∈ [−1,1]` becomes
`FromLean((1+a)/2, mass)` where `mass = trust × min over
already-fused voices of the pair independence weight`, and trust is
the mean of P over the post's tags (decision 7; min-of-P stands named
as the pessimistic alternative in the comment). The acceptance's clone
sentence pins exactly, at P = 0.7: a solo voice reads `b = 7/27
≈ 0.259`; two independent voices read `7/17 ≈ 0.412`; a clone pair
(n = 9, c = 0 → weight 2/11) reads `b = 91/311 ≈ 0.293` — like one
voice, not two. The "half the posts" sentence is the (8,4) → weight 1
pin: the pair counts as two.

**State thresholds: the split test is a balance ratio, not an
absolute horn floor — this is the one deviation from the ticket's
draft shape.** "Both b and d high" as an absolute floor is
unreachable at realistic trust: a perfectly balanced pair of
equally-trusted friends (P = 0.7) reads `b = d = 7/34 ≈ 0.206`, and
`b = m/(2m+2)` approaches 1/2 only as mass runs to infinity, so any
floor worth the name (~0.25) would class every realistic balanced
split as consensus. Instead the badge reads the ratio of the WEAKER
horn against the opinion's OWN stronger horn: split when
`weaker/stronger ≥ 0.5` (a balanced pair reads 1; a 3-to-1 pile-on
reads 1/3 → consensus), thin when `u ≥ 0.9` (nobody, or almost
nobody, has spoken), consensus otherwise. The thesis sentence pins:
same two voices, debate → split at `b = d = 7/34`, `u = 10/17`;
silence → thin; pile-on → consensus at `b = 7/17` — and the
agreements list beside the badge is byte-for-byte the pre-ticket
surface (ADR 0009's existing test, untouched and green).

**The `(self, ·)` leg is display flavor by construction, and the
prohibition is enforced by separation, not vigilance** — the fusion
never receives self's stats. `DissentersApproving` is computed
afterward from `(self, rater)` legs only, when self rated the post:
friends with `n ≥ 5`, smoothed disagreement rate `≥ 0.5`, who landed
on self's side. The pin: 8 co-rated posts, 7 conflicts → the
dissenter is named on the same-side post, absent on the
opposite-side post, and a below-floor friend never qualifies.

**The badge is placed in the thread view under the post card —
deliberately NOT in the compass.** The ticket offered both; the
compass is a rating INPUT surface, and showing "your friends lean
this way" while the reader is mid-rating would anchor the very stance
the badge reports on. The handler's doc comment carries the ADR 0009
reasoning (the badge explains itself against the list: "these
friends, these stances" — it aggregates the reader's own perception,
never predicts). Frontend: one quiet line, `surfaceHigh` fill,
hairline `Border.all(outline, 0.5)`, icon + text (never color alone),
Semantics label, hidden on loading/error — an auxiliary read, never a
blocking state. Copy follows the confidence principle: thin is "No
one in your circle has rated this yet", not indifference; the flavor
line is plural-aware (en one/other, cs one/few/many/other). Widget
test pins all three states distinguishable, the flavor singular and
plural, Czech localization, and the no-badge silence; the doctrine
guards and the l10n guards are green.

**Scope that was deliberately NOT taken:** 05's flag tally and 07's
endorser fusion do not get the dependence discount retrofitted here —
the legs table is the shared organ, and each consumer wires into it as
its ticket lands (10 next). The feed-row badge variant stays fog
(map.md) — the badge reads per-render through
`rating.friendAgreements`, so the variant rides the same read when it
lands.

**Deferred, per standing instruction:** hyfsim reruns wait for ticket
11; the co-rating facts are wall-clock-independent, so time-skipped
simulations need no seam here.
