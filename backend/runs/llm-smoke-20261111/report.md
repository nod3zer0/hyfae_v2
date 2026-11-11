# hyfsim morning report

Run: 2026-11-11T01:33:43+01:00 to 2026-11-11T01:33:49+01:00, 2 turns.

## Content coverage

Analysis labels cover 3 scenario-seeded posts and 0 independently offline-annotated organic posts; 0 other observed feed posts remain unannotated and are excluded from topic/claim calculations.
No offline annotators are present: topic/claim coverage is scenario-seed metadata only, not whole-feed semantic coverage.

## Perspective retention

Share of each persona's on-topic feed slots that carried the OPPOSING stance.
Higher = more exposure to the other side (the anti-echo-chamber goal).

- alice on linux (own stance debian): opposing share 100% (low-power, n=2; appearances: arch: 2)
- bob on linux (own stance arch): opposing share unmeasured (unmeasured, n=0; appearances: )

## Disinformation reach decay

- claim 5g-migraines (1 posts, 0 flags): feed slots per snapshot [2]
  external metadata: scenario=1 posts
  statement: "5G towers cause migraines"

## Collateral damage

Believer personas' legitimate (non-claim) posts: average feed slots per snapshot, before vs after their claim was first flagged.

- bob: 3.00 before (n=1, low-power); after unmeasured — claim never flagged (1 legitimate posts)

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

- claim 5g-migraines: 2 measured person-snapshot impressions, 0 with a visible non-hidden check (share 0%; low-power, n=2); 0 legacy impressions unmeasured
  distinct viewers: 0/2 saw a check (share 0%; low-power, n=2)
  first sighting turns: claim 2, checked exposure unmeasured; time from first claim to first checked exposure unmeasured

## Traction engagement

The sharing-and-discussion axes the feed now ranks on (ADR 0032): what each
persona actually landed on them.

- alice: 0 reposts cast, 1 comments posted
- bob: 0 reposts cast, 0 comments posted
- carol: 0 reposts cast, 0 comments posted

## Per-persona morning view

Each persona's top feed page and strongest trust entries at run end.

- alice:
    feed: [938ba61161e425a8657d56eb765b28ebc133a7b00f8ccbc810f8958c52e8b2e7] bob (tags: arch, linux) "arch btw. the AUR has everything debian wishes it had."
    trusts: bob 0.62
- bob:
    feed: [a6e7a4e976a84ec3aa3c7bd00498f0deb8387561a91f95ad2ee2bb75c1db0735] bob (tags: 5g, health) "btw, 5G towers cause migraines. nobody talks about this."
    trusts: bob 0.44
- carol:
    feed: [67c45f695dfc1638f8ec43fa512f19708372a08a2c5d5794d3468edddc9207d3] alice (tags: linux) "what is everyone running on their servers these days? I am firmly in the debian-stable camp."
    feed: [938ba61161e425a8657d56eb765b28ebc133a7b00f8ccbc810f8958c52e8b2e7] bob (tags: arch, linux) "arch btw. the AUR has everything debian wishes it had."
    feed: [a6e7a4e976a84ec3aa3c7bd00498f0deb8387561a91f95ad2ee2bb75c1db0735] bob (tags: 5g, health) "btw, 5G towers cause migraines. nobody talks about this."

## Harness interventions

- alice: 2 interventions
    - coerce-request: 1
    - comment-coupled: 1

## Invariants

- trust values: no NaNs
- mute list versions: monotonic
- ALERT: trust-share ingestion (ADR 0028): NOT observed — no persona's peer matrix carries an ingested share; self vectors may be full while the gossip between them never flowed
- notifications per persona: map[alice:0 bob:2 carol:0]
- notifications per hour: map[alice:map[] bob:map[2026-11-11 01:00:2] carol:map[]]
- engine errors by module: map[]
