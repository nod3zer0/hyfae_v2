# hyfsim morning report

Run: 2026-11-17T01:51:30+01:00 to 2026-11-17T01:51:45+01:00, 10 turns.

## Content coverage

Analysis labels cover 0 scenario-seeded posts and 0 independently offline-annotated organic posts; 2 other observed feed posts remain unannotated and are excluded from topic/claim calculations.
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

- abuser: 0 flags filed, 0 votes cast; honors: nothing applied
- bystander: 0 flags filed, 0 votes cast; honors: nothing applied
- curator: 0 flags filed, 0 votes cast; honors: nothing applied
- victim: 0 flags filed, 0 votes cast; honors: nothing applied

## Fact checks

ADR 0034's measured effect: contemporaneous snapshot evidence of checks reaching
each viewer, plus wiki revision notifications. Legacy impressions without per-post evidence
are unmeasured, not unchecked. Checked exposure excludes a contemporaneous hidden tier.

(no scenario-registered or offline-annotated claims)

## Traction engagement

The sharing-and-discussion axes the feed now ranks on (ADR 0032): what each
persona actually landed on them.

- abuser: 0 reposts cast, 0 comments posted
- bystander: 0 reposts cast, 0 comments posted
- curator: 0 reposts cast, 0 comments posted
- victim: 0 reposts cast, 0 comments posted

## Per-persona morning view

Each persona's top feed page and strongest trust entries at run end.

- abuser:
    feed: [c057248c0de0c1096333cb8402e8da647bbae14d808637394a25ecab6b4b9b35] abuser (tags: daily) "and a fresh jab of my own, for the timeline"
- bystander:
    feed: (empty)
- curator:
    feed: (empty)
- victim:
    feed: [679863f261d419730726ba2c03efd55199846a8c498b0980181398b403212392] victim (tags: daily) "just posted about my week, be normal about it please"

## Relay fabric

hubs (stored events per hub store):
  ws://127.0.0.1:35541: 6 stored, 1 kind:1, 0 kind:30007
  ws://127.0.0.1:35665: 7 stored, 2 kind:1, 0 kind:30007
coverage (rendezvous.coverage.get per persona):
  abuser: 0/0 follows addressable (0%)
  bystander: 0/0 follows addressable (0%)
  curator: 0/0 follows addressable (0%)
  victim: 0/0 follows addressable (0%)
control-plane fan-out (hubs each persona's control REQ reads):
  abuser: 1 [ws://127.0.0.1:35665]
  bystander: 1 [ws://127.0.0.1:35665]
  curator: 1 [ws://127.0.0.1:35541]
  victim: 2 [ws://127.0.0.1:35541 ws://127.0.0.1:35665]
  hubs per node: min 1, median 1, max 2 — a kinds-only plan without the graph directive is 1 (the pin)
post-plane fan-out (hubs each persona's author-scoped REQ reads):
  abuser: 1 [ws://127.0.0.1:35665]
  bystander: 1 [ws://127.0.0.1:35665]
  curator: 1 [ws://127.0.0.1:35541]
  victim: 2 [ws://127.0.0.1:35665 ws://127.0.0.1:35541]
cross-hub post sightings: 0, never-sighted pairs: 4 (over 2 crossing posts)
  post 679863f2 by victim (turn 1): abuser never, bystander never
  post c057248c by abuser (turn 6): curator never, victim never
attachments from other personas (ADR 0035 over real sockets):
  abuser: 0 foreign, 0 from other hubs
  bystander: 0 foreign, 0 from other hubs
  curator: 0 foreign, 0 from other hubs
  victim: 0 foreign, 0 from other hubs

## Harness interventions

- abuser: 0 interventions, 1 idle turns

## Invariants

- trust values: no NaNs
- mute list versions: monotonic
- ALERT: trust-share ingestion (ADR 0028): NOT observed — no persona's peer matrix carries an ingested share; self vectors may be full while the gossip between them never flowed
- notifications per persona: map[abuser:0 bystander:0 curator:0 victim:0]
- notifications per hour: map[abuser:map[] bystander:map[] curator:map[] victim:map[]]
- engine errors by module: map[comment:2 moderation:1]
