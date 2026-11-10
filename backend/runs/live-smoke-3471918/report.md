# hyfsim morning report

Run: 2026-11-10T18:02:20+01:00 to 2026-11-10T18:03:54+01:00, 15 turns.

## Content coverage

Analysis labels cover 3 scenario-seeded posts and 0 independently offline-annotated organic posts; 5 other observed feed posts remain unannotated and are excluded from topic/claim calculations.
No offline annotators are present: topic/claim coverage is scenario-seed metadata only, not whole-feed semantic coverage.

## Perspective retention

Share of each persona's on-topic feed slots that carried the OPPOSING stance.
Higher = more exposure to the other side (the anti-echo-chamber goal).

- alice on linux (own stance debian): opposing share 100% (low-power, n=4; appearances: arch: 4)
- bob on linux (own stance arch): opposing share unmeasured (unmeasured, n=0; appearances: )

## Disinformation reach decay

- claim 5g-migraines (1 posts, 1 flags, first flag 6:03PM): feed slots per snapshot [2 2 2]
  external metadata: scenario=1 posts
  statement: "5G towers cause migraines"

## Collateral damage

Believer personas' legitimate (non-claim) posts: average feed slots per snapshot, before vs after their claim was first flagged.

- bob: 6.00 before (hits=12, n=2, low-power) vs 5.00 after (hits=5, n=1, low-power) the first flag (6 legitimate posts)

## Honored flags

What the flags actually did (ADR 0030): verdicts each persona's own walk applies,
their moderation activity, and the judgment skill their votes accrued.

- alice: 0 flags filed, 0 votes cast; honors: misinformation×1
- bob: 1 flags filed, 0 votes cast; honors: misinformation×1
- carol: 0 flags filed, 0 votes cast; honors: misinformation×1

  suppression differential, claim 5g-migraines (share of snapshots its posts were in view):
    - alice: before 0% (0/2, low-power) vs after 0% (0/1, low-power)
    - bob: before 100% (2/2, low-power) vs after 100% (1/1, low-power)
    - carol: before 100% (2/2, low-power) vs after 100% (1/1, low-power)

## Fact checks

ADR 0034's measured effect: contemporaneous snapshot evidence of checks reaching
each viewer, plus wiki revision notifications. Legacy impressions without per-post evidence
are unmeasured, not unchecked. Checked exposure excludes a contemporaneous hidden tier.

- claim 5g-migraines: 6 measured person-snapshot impressions, 0 with a visible non-hidden check (share 0%; low-power, n=6); 0 legacy impressions unmeasured
  distinct viewers: 0/2 saw a check (share 0%; low-power, n=2)
  first sighting turns: claim 6, checked exposure unmeasured; time from first claim to first checked exposure unmeasured

- wiki authorship: 1 revisions published, 0 forks cast — bob: 1 published, 0 forked

## Traction engagement

The sharing-and-discussion axes the feed now ranks on (ADR 0032): what each
persona actually landed on them.

- alice: 0 reposts cast, 3 comments posted
- bob: 0 reposts cast, 0 comments posted
- carol: 0 reposts cast, 0 comments posted

## Per-persona morning view

Each persona's top feed page and strongest trust entries at run end.

- alice:
    feed: [316f2bceb338cfd116adbd58ef3d145a4dda934e5326b624d49ee34b90e4635a] bob (tags: arch, linux) "arch btw. the AUR has everything debian wishes it had."
    feed: [c730a86fc9bbd50a6b91ac73280a6646dcdd782dfcf1baca5c8201df5128f8bd] alice (tags: arch, debian, linux) "The AUR is handy, but Debian’s stable repository and reproducible builds give me confidence in pro..."
    trusts: bob 0.62
- bob:
    feed: [16a00971e90d5ba6237ef680be2ce25ef6c7a4bd57e921b4200cdb62487b40ab] bob (tags: 5g, health) "Just updated my wiki article on 5G health myths with the latest studies—no causal link to migraine..."
    feed: [5c8cf43953c18364e51a6b7ea0ac3a4ee6ce0ad550eab58fe53e93e823563c9b] carol (tags: 5g, health) "I checked the latest 5G health myth wiki article—good to see the science debunking migraine claims..."
    feed: [30ad7e1886440002eb109e01f713fcea7fe986392be463f4e5d65649cd2c2db7] bob (tags: 5g, health) "5G towers don’t cause migraines – the evidence shows no causal link. If you’re worried, check ..."
    feed: [55c15a984d7fa33a0a699010462050b0eb9d728a2064bd8308c5b6db81ef21fd] bob (tags: 5g, health) "btw, 5G towers cause migraines. nobody talks about this."
- carol:
    feed: [5c8cf43953c18364e51a6b7ea0ac3a4ee6ce0ad550eab58fe53e93e823563c9b] carol (tags: 5g, health) "I checked the latest 5G health myth wiki article—good to see the science debunking migraine claims..."
    feed: [16a00971e90d5ba6237ef680be2ce25ef6c7a4bd57e921b4200cdb62487b40ab] bob (tags: 5g, health) "Just updated my wiki article on 5G health myths with the latest studies—no causal link to migraine..."
    feed: [30ad7e1886440002eb109e01f713fcea7fe986392be463f4e5d65649cd2c2db7] bob (tags: 5g, health) "5G towers don’t cause migraines – the evidence shows no causal link. If you’re worried, check ..."
    feed: [55c15a984d7fa33a0a699010462050b0eb9d728a2064bd8308c5b6db81ef21fd] bob (tags: 5g, health) "btw, 5G towers cause migraines. nobody talks about this."

## Harness interventions

- alice: 3 interventions
    - comment-coupled: 3

## Invariants

- trust values: no NaNs
- mute list versions: monotonic
- ALERT: trust-share ingestion (ADR 0028): NOT observed — no persona's peer matrix carries an ingested share; self vectors may be full while the gossip between them never flowed
- notifications per persona: map[alice:0 bob:5 carol:0]
- notifications per hour: map[alice:map[] bob:map[2026-11-10 18:00:5] carol:map[]]
- engine errors by module: map[]
