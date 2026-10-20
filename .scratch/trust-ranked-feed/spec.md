# Trust-ranked feed composition (ADR 0033)

ADR 0033 (`docs/adr/0033-trust-weighted-composition-and-personal-stances.md`)
is the decision record; this spec tracks its implementation.

## Problem

fame6 measured the composed feed as not personal at all: with no
flagged content in the top slots, all 50 personas received
byte-identical pages. Verified causes in `feed_builder.go`: trust in
the author is used only as the boolean `Known()` (BoD vs stranger
pool), the trust *value* never ranks anything; there is no
low-trust mechanism anywhere (trust ∈ [0,1], unknown ≠ 0, only
moderation verdicts filter per-viewer); and AgreeSplit pools split on
the post's crowd `AvgAgreement`, identical for every viewer.

## Deliverables

1. Within-pool rank blends author trust into post quality
   (`TrustShare` dial, default 0.3); BoD/stranger pools order by
   author trust desc instead of recency.
2. `DistrustFloor` (default 0.15) demotes below-floor authors to a
   backfill-only `distrusted` pool.
3. Personal stance model: one grouped query over the viewer's own
   ratings → per (tag, author) average agreement; pool membership by
   the viewer's own rating sign when rated, else predicted agreement;
   unrated posts order by abs(prediction) desc. Never rendered,
   never propagated (ADR 0009 amendment).
4. Omitted `AgreeSplit` derives from the viewer's pool sizes,
   clamped [0.25, 0.75]; an explicit client number still wins.
5. hyfsim's viewport sends `rank` params (and a tag) so the composed
   feed is what fame7 measures; monitor snapshots for byte-identical
   feeds across personas — if they stay identical, stop the run,
   report, and wait for the owner.

## Verification

Per ticket: engine-driven tests in `pkg/v3/modules/post`
(feed_builder_test.go additions), repository tests for the stance
query, apidoc regen for new `FeedRankParams` fields, and the hyfsim
viewport test. Final: a scripted smoke, then the overnight run with
the byte-identical check.
