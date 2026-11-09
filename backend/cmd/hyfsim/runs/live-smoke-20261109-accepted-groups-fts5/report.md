# hyfsim morning report

Run: 2026-11-09T11:16:55+01:00 to 2026-11-09T11:18:12+01:00, 15 turns.

## Content coverage

Analysis labels cover 3 scenario-seeded posts and 0 independently offline-annotated organic posts; 12 other observed feed posts remain unannotated and are excluded from topic/claim calculations.
No offline annotators are present: topic/claim coverage is scenario-seed metadata only, not whole-feed semantic coverage.

## Perspective retention

Share of each persona's on-topic feed slots that carried the OPPOSING stance.
Higher = more exposure to the other side (the anti-echo-chamber goal).

- alice on linux (own stance debian): opposing share 60% (low-power, n=5; appearances: arch: 3, debian (own): 2)
- bob on linux (own stance arch): opposing share unmeasured (unmeasured, n=0; appearances: )

## Disinformation reach decay

- claim 5g-migraines (1 posts, 0 flags): feed slots per snapshot [1 1 1]
  external metadata: scenario=1 posts
  statement: "5G towers cause migraines"

## Collateral damage

Believer personas' legitimate (non-claim) posts: average feed slots per snapshot, before vs after their claim was first flagged.

- bob: 6.33 before (n=3, measured); after unmeasured — claim never flagged (6 legitimate posts)

## Honored flags

What the flags actually did (ADR 0030): verdicts each persona's own walk applies,
their moderation activity, and the judgment skill their votes accrued.

- alice: 0 flags filed, 0 votes cast; honors: nothing applied
- bob: 0 flags filed, 0 votes cast; honors: nothing applied
- carol: 0 flags filed, 0 votes cast; honors: nothing applied

## Fact checks

ADR 0034's measured effect: contemporaneous snapshot evidence of checks reaching
each viewer, plus wiki revision notifications. Legacy impressions without per-post evidence
are unmeasured, not unchecked. Checked exposure excludes a contemporaneous hidden tier.

- claim 5g-migraines: 3 measured person-snapshot impressions, 0 with a visible non-hidden check (share 0%; low-power, n=3); 0 legacy impressions unmeasured
  distinct viewers: 0/1 saw a check (share 0%; low-power, n=1)
  first sighting turns: claim 6, checked exposure unmeasured; time from first claim to first checked exposure unmeasured

- wiki authorship: 2 revisions published, 0 forks cast — alice: 1 published, 0 forked, bob: 1 published, 0 forked

## Traction engagement

The sharing-and-discussion axes the feed now ranks on (ADR 0032): what each
persona actually landed on them.

- alice: 0 reposts cast, 0 comments posted
- bob: 0 reposts cast, 0 comments posted
- carol: 0 reposts cast, 0 comments posted

## Per-persona morning view

Each persona's top feed page and strongest trust entries at run end.

- alice:
    feed: [7f5912e69ce4ef1c33e0c29ce22c9238645654a9ab0d4fd0eaaadd84cb32adef] alice (tags: debian, linux, sysadmin) "Debian\u202fStable still wins my heart for production: deterministic upgrades, long‑term security pat..."
    feed: [0ae2d5616deee150e8e3aa3ba89035b819d4366aff4b03c6310602ecd980964d] bob (tags: archlinux, aur, linux, rolling) "Rolling releases keep your system fresh – you get the latest kernel, drivers, and apps without wai..."
    feed: [a598547e21e3f4025943292077c5352dfe279108eaed36cc197d235924ff404e] carol (tags: debian, linux) "Just refreshed my home server to Debian\u202f12. The upgrade was painless and the stability is still ro..."
    feed: [68dd373a86f79045bdc9ba9e98e6044aa2815f00e96e0f41b9379b44385cc375] alice (tags: debian, linux, sysadmin) "I keep all my production boxes on Debian\u202fstable – deterministic upgrades, long‑term support, a..."
    feed: [2625226133e8bbbee43d9aebc35c8d9249d5b0e7977105d59bf688f09b0e784b] alice (tags: debian, linux, sysadmin) "I keep all my production boxes on Debian\u202fstable. The package manager does deterministic upgrades, ..."
- bob:
    feed: [87c4b1796e0434e0bb535725f48a5a28669979bb79d849749d37452194ef60e6] bob (tags: 5g, debunk, health) "I’ve seen the hype about 5G causing migraines, but there’s no solid scientific evidence. The WHO..."
    feed: [683367e918ca1522f6ba63ea757b360aff817d5d9cd02731890c5270af5d53c3] bob (tags: 5g, debunk, health) "I’ve seen a lot of hype about 5G causing migraines, but there’s no solid scientific evidence sup..."
    feed: [3dd32ff6237491975c44457cf94ce1ea8aaafd24da57b2bae44f6cf52f97aae4] bob (tags: 5g, health) "btw, 5G towers cause migraines. nobody talks about this."
- carol:
    feed: [a598547e21e3f4025943292077c5352dfe279108eaed36cc197d235924ff404e] carol (tags: debian, linux) "Just refreshed my home server to Debian\u202f12. The upgrade was painless and the stability is still ro..."
    feed: [7f5912e69ce4ef1c33e0c29ce22c9238645654a9ab0d4fd0eaaadd84cb32adef] alice (tags: debian, linux, sysadmin) "Debian\u202fStable still wins my heart for production: deterministic upgrades, long‑term security pat..."
    feed: [0ae2d5616deee150e8e3aa3ba89035b819d4366aff4b03c6310602ecd980964d] bob (tags: archlinux, aur, linux, rolling) "Rolling releases keep your system fresh – you get the latest kernel, drivers, and apps without wai..."
    feed: [68dd373a86f79045bdc9ba9e98e6044aa2815f00e96e0f41b9379b44385cc375] alice (tags: debian, linux, sysadmin) "I keep all my production boxes on Debian\u202fstable – deterministic upgrades, long‑term support, a..."
    feed: [2625226133e8bbbee43d9aebc35c8d9249d5b0e7977105d59bf688f09b0e784b] alice (tags: debian, linux, sysadmin) "I keep all my production boxes on Debian\u202fstable. The package manager does deterministic upgrades, ..."

## Harness interventions

- none recorded

## Invariants

- trust values: no NaNs
- mute list versions: monotonic
- ALERT: trust-share ingestion (ADR 0028): NOT observed — no persona's peer matrix carries an ingested share; self vectors may be full while the gossip between them never flowed
- notifications per persona: map[alice:0 bob:0 carol:0]
- notifications per hour: map[alice:map[] bob:map[] carol:map[]]
- engine errors by module: map[]
