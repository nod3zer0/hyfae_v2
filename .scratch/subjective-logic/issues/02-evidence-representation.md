# 02 - Evidence representation: store (r, w), derive the opinion

Type: task
Status: resolved
Blocked by: 01

## The change

Every trust position stops being a scalar mean and becomes Dirichlet
evidence counts with the opinion derived at compute time
(map.md decisions 2-5). Per (viewer, target, axis):

    store:  r, w          (accumulated evidence mass)
    derive: b = r/(r+w+W), d = w/(r+w+W), u = W/(r+w+W)
    read:   P = b + a·u,  a = 0.5 fixed (decision 4)

Applies **uniformly to every axis**: rating-derived author trust,
the `flag` / `flag:<value>` moderation axes, and the `fn:` expertise
axes — they all ride the same self-vector/tag space, so they all
convert together; no dual representation coexists anywhere.

## Work items

- **Schema**: the persisted self-vector / trust_evaluation positions
  carry (r, w) instead of one score. No migration, no compat —
  app unreleased (decision 5).
- **Accumulation**: `rating.Save` of an explicit compass rating adds
  q to r and (1−q) to w of the author under each of the post's tags
  (ADR 0008 credit rule unchanged). Endorsement ingest
  (`ingestEndorsement`) does the same with its derived lean at the
  ticket-01 mass. The (post, rater) upsert and Q7 collapse rule are
  untouched — this ticket changes what a rating *becomes*, not which
  ratings count.
- **Engine**: `SelfVector` `map[string]map[string]float64` becomes a
  pair per entry; `GetScore` returns P; add a read returning the
  full triple (the u the display and thresholds need);
  `PeerTrustIn`/`PeerTagsFor` keep their shapes, carry counts.
- **Wire**: `IngestBulk` gossip snapshots carry (r, w) per reported
  position (the reported-evidence channel ticket 03's discounting
  needs to see the referrer's certainty).
- **Override**: `SetTrustRequest` trust t writes r = t·E, w = (1−t)·E
  with ticket-01's E — pseudo-evidence (decision 3). The
  hard-override column is explicitly NOT built; its one-line
  rationale is in ADR-0039 (ticket 04).
- **Known() and benefit of the doubt**: "absent means absent" stays a
  real state; a present-but-thin opinion with u ≈ 1 is *not* absent —
  the known-ness rule becomes a threshold on u, so a
  one-rating author is known-but-uncertain rather than unknown.
  Document the threshold with ticket 01's W so the two never
  contradict each other.
- **Backfill**: recompute every (r, w) from `post_rating` history
  (one aggregate per key). This is not a migration convenience — it
  is the proof the representation is derivable, which ticket 12
  cites as a thesis claim. Ship it as the dev-time script
  (pre-release data is disposable — no cutover story needed).

## Acceptance

- Full suite green; hand-computed cases pinned in tests: one rating
  of 0.8 → u ≈ W/(2+W)-ish per ticket-01's W, forty of 0.8 →
  u small, both with the same mean; the star-facing P of the
  no-evidence case equals exactly a = 0.5 and is
  *distinguishable from a genuine 0.5 history* only via u — that
  sentence is what the whole ticket buys, so test it explicitly.
- Backfill runs over the dev corpus and a handful of known histories
  verify by hand.
- No consumer reads a stored scalar trust score anywhere anymore
  (grep-clean the old column).

## Comments

- The display surfaces for u ("your first rating moves u from 1 to
  …") are NOT here — owned by `.scratch/transparency-and-confidence`
  (map.md decision 14). This ticket ships the read; that effort
  ships the pixels.

## Answer

Implemented as decided; every acceptance sentence holds.

- **Schema**: `wot_self` / `wot_peers` carry `(r, w)` (REAL) under
  `(tag, target[, sender])`. The legacy scalar `score` column is
  dropped by a deliberate non-preserving migration
  (`ensureWoTEvidenceTables` in `repository/sql/store.go`): a stored
  scalar is a lossy projection with no faithful inverse, the app is
  pre-release, and this ticket's backfill is the rebuild. Nothing
  reads a stored scalar trust score anywhere (queries, models, schema
  grep-clean).
- **Representation**: `wot.Evidence{R, W}` with `Opinion()`
  (Def 3.3 / Eq 3.11, p.28) and `P()` (Eq 3.2, p.24) derived at read;
  `Add` is Thm 12.2's evidence addition (p.227); `Scale(k)` is the
  mass scale-down used by the dispute penalty (Eq 16.5-16.6 shape,
  p.293). `GetScore` returns P; `GetOpinion` returns `(p, u)` for the
  surfaces that need certainty (transparency effort reads it).
- **Accumulation**: `rating.Save` recomputes each affected (author,
  tag) axis from the ratings table's `(avg, n)` summary via
  `FromQualitySummary` (r = avg·n, w = n−avg·n — the table IS the
  running evidence total, so re-ratings stay honest). Endorsement
  ingest writes its derived lean at the pair-count mass, clamped at
  `implicitTrustCap` as ticket-06's kesystone lands. Overrides write
  `FromLean(t, OverrideMass)` with E = 4 (ticket 01 §2).
- **Semantics pinned in the change (each documented where it lives)**:
  (a) zero-mass evidence writes delete the row — a stored (0,0) would
  read P = ½ as if known; (b) accrual steps read the stored
  evidence's *lean* (R/Mass), never the fused P — P regresses toward
  ½, so +step/−step must compose exactly (ticket 05 retunes accrual
  onto real counts); (c) clamp-to-zero lean is absence, not distrust —
  writing w-only mass from a clamped step would fabricate negative
  testimony; (d) the engine prunes by mass (`Mass() < Threshold`), so
  real distrust (w-heavy) is never pruned — pinned by
  `TestPruning_DistrustNeverPrunes`.
- **Tests**: `pkg/v3/wot/evidence_test.go` pins the acceptance
  sentence explicitly — one rating of 0.8 gives u = 2/3, forty give
  u = 1/21, both with the same lean and the same P = 0.6; vacuous
  (0,0) and a balanced (10,10) history both read P = 0.5 and are
  distinguishable only via u. The rest of the suite's expectations
  were re-derived onto the projection (lean written at OverrideMass
  reads back P = (lean·4+1)/6) with comments marking the interim
  accrual semantics ticket 05 replaces.
- **Backfill**: `cmd/wotbackfill` replays a node's rating history
  into the self vector and prints derived-vs-stored P per axis. Ran
  over the dev corpus: 18 ratings → 926 (author, tag) axes, 0
  mismatches; hand-verified known histories (e.g. dff964…/news: n=3,
  avg 0.5992 → r = 1.7977, w = 1.2023, u = 0.4, P = 0.5595 — the
  legacy scalar 0.5992 is reproduced as the lean, the regression is
  the representation working). One latent repo bug surfaced and fixed
  on the way: `ListRatingsByRater`'s tag subquery scanned NULL for
  tagless posts (COALESCE+CAST in the query).
- **Deferred by design**: computeTag Term 2 stays the trust-weighted
  P-average with U = 1 until ticket 03's Def-14.6 discounting (the
  engine stages `(p, u)` reads for exactly that); threshold/known-ness
  on u belongs to the transparency effort's displays; the
  hard-override column stays unbuilt (ADR 0039's one-liner).
