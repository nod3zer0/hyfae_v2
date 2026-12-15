# hyfsim morning report

Run: 2026-12-15T15:53:10+01:00 to 2026-12-15T15:53:10+01:00, 16 turns.

## Content coverage

Analysis labels cover 1 scenario-seeded posts and 0 independently offline-annotated organic posts; 3 other observed feed posts remain unannotated and are excluded from topic/claim calculations.
No offline annotators are present: topic/claim coverage is scenario-seed metadata only, not whole-feed semantic coverage.

## Perspective retention

Share of each persona's on-topic feed slots that carried the OPPOSING stance.
Higher = more exposure to the other side (the anti-echo-chamber goal).

(no persona holds registered stances)

## Disinformation reach decay

(no claims registered)

## Collateral damage

Believer personas' legitimate (non-claim) posts: average feed slots per snapshot, before vs after their claim was first flagged.

(no claim-seeding personas observed)

## Honored flags

What the flags actually did (ADR 0030): verdicts each persona's own walk applies,
their moderation activity, and the judgment skill their votes accrued.

- alice: 0 flags filed, 0 votes cast; honors: nothing applied
- bob: 0 flags filed, 0 votes cast; honors: nothing applied
- carol: 0 flags filed, 0 votes cast; honors: nothing applied
- dave: 0 flags filed, 0 votes cast; honors: nothing applied

## Fact checks

ADR 0034's measured effect: contemporaneous snapshot evidence of checks reaching
each viewer, plus wiki revision notifications. Legacy impressions without per-post evidence
are unmeasured, not unchecked. Checked exposure excludes a contemporaneous hidden tier.

(no scenario-registered or offline-annotated claims)

## Traction engagement

The sharing-and-discussion axes the feed now ranks on (ADR 0032): what each
persona actually landed on them.

- alice: 0 reposts cast, 0 comments posted
- bob: 0 reposts cast, 0 comments posted
- carol: 0 reposts cast, 0 comments posted
- dave: 0 reposts cast, 0 comments posted

## Per-persona morning view

Each persona's top feed page and strongest trust entries at run end.

- alice:
    feed: [96acc72df59e5847275a420978e3d66239f0ebc067ac5212f6588d7fc6f03f52] alice (tags: linux, sysadmin) "switched my homelab to debian stable, zero regrets"
    feed: [a17026f8068e0ddbd5602b53e6fca07134bcb1b63786de368db16bcc73d3672e] dave (tags: linux) "you are all wrong, actually. gentoo."
    feed: [730cab27e610ff7127ffe5b832e932169f6435afb2472e8564de07b393c517d0] bob (tags: arch, linux) "arch btw. the AUR has everything debian wishes it had"
    feed: [84fbbd9d04b7aa5c2870b666a32e48544e916beb13933172b378b4876585c7d8] alice (tags: linux) "what is everyone running on their servers these days?"
- bob:
    feed: [730cab27e610ff7127ffe5b832e932169f6435afb2472e8564de07b393c517d0] bob (tags: arch, linux) "arch btw. the AUR has everything debian wishes it had"
- carol:
    feed: [96acc72df59e5847275a420978e3d66239f0ebc067ac5212f6588d7fc6f03f52] alice (tags: linux, sysadmin) "switched my homelab to debian stable, zero regrets"
    feed: [730cab27e610ff7127ffe5b832e932169f6435afb2472e8564de07b393c517d0] bob (tags: arch, linux) "arch btw. the AUR has everything debian wishes it had"
    feed: [84fbbd9d04b7aa5c2870b666a32e48544e916beb13933172b378b4876585c7d8] alice (tags: linux) "what is everyone running on their servers these days?"
- dave:
    feed: [a17026f8068e0ddbd5602b53e6fca07134bcb1b63786de368db16bcc73d3672e] dave (tags: linux) "you are all wrong, actually. gentoo."
    feed: [96acc72df59e5847275a420978e3d66239f0ebc067ac5212f6588d7fc6f03f52] alice (tags: linux, sysadmin) "switched my homelab to debian stable, zero regrets"
    feed: [730cab27e610ff7127ffe5b832e932169f6435afb2472e8564de07b393c517d0] bob (tags: arch, linux) "arch btw. the AUR has everything debian wishes it had"
    feed: [84fbbd9d04b7aa5c2870b666a32e48544e916beb13933172b378b4876585c7d8] alice (tags: linux) "what is everyone running on their servers these days?"

## Harness interventions

- alice: 0 interventions, 3 idle turns
- bob: 0 interventions, 3 idle turns
- carol: 0 interventions, 3 idle turns
- dave: 0 interventions, 1 idle turns

## Invariants

- trust values: no NaNs
- ALERT: trust-share ingestion (ADR 0028): NOT observed — no persona's peer matrix carries an ingested share; self vectors may be full while the gossip between them never flowed
- notifications per persona: map[alice:7 bob:5 carol:2 dave:3]
- notifications per hour: map[alice:map[2026-12-15 15:00:7] bob:map[2026-12-15 15:00:5] carol:map[2026-12-15 15:00:2] dave:map[2026-12-15 15:00:3]]
- engine errors by module: map[post:3]
