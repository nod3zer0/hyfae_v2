# 02 - Evidence representation: store (r, w), derive the opinion

Type: task
Status: open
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
  rationale is in ADR-0038 (ticket 04).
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
