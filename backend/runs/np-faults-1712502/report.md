# hyfsim morning report

Run: 2026-11-17T01:57:18+01:00 to 2026-11-17T01:57:53+01:00, 14 turns.

## Content coverage

Analysis labels cover 0 scenario-seeded posts and 0 independently offline-annotated organic posts; 3 other observed feed posts remain unannotated and are excluded from topic/claim calculations.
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

- author: 0 flags filed, 0 votes cast; honors: nothing applied
- late: 0 flags filed, 0 votes cast; honors: nothing applied
- watcher: 0 flags filed, 0 votes cast; honors: nothing applied

## Fact checks

ADR 0034's measured effect: contemporaneous snapshot evidence of checks reaching
each viewer, plus wiki revision notifications. Legacy impressions without per-post evidence
are unmeasured, not unchecked. Checked exposure excludes a contemporaneous hidden tier.

(no scenario-registered or offline-annotated claims)

## Traction engagement

The sharing-and-discussion axes the feed now ranks on (ADR 0032): what each
persona actually landed on them.

- author: 0 reposts cast, 0 comments posted
- late: 0 reposts cast, 0 comments posted
- watcher: 0 reposts cast, 0 comments posted

## Per-persona morning view

Each persona's top feed page and strongest trust entries at run end.

- author:
    feed: [25382782448be8bae5b3eae3fa8322ec193753659931d9493a57f7f8f6bf2589] author (tags: signal-test) "fault-run post three: after heal"
    feed: [1b5846bdceaec9aa06fc5ecae455951a6543ba73e0322f73b03f9f2e441fd301] author (tags: signal-test) "fault-run post two: published during the partition"
    feed: [a9b9ec6f625c540634f069eab2bee5fe9c72d4f052c9df3b73e54b0635d8867e] author (tags: signal-test) "fault-run post one: before any fault"
- late:
    feed: (empty)
- watcher:
    feed: [25382782448be8bae5b3eae3fa8322ec193753659931d9493a57f7f8f6bf2589] author (tags: signal-test) "fault-run post three: after heal"
    feed: [1b5846bdceaec9aa06fc5ecae455951a6543ba73e0322f73b03f9f2e441fd301] author (tags: signal-test) "fault-run post two: published during the partition"

## Relay fabric

hubs (stored events per hub store):
  ws://127.0.0.1:45797: 5 stored, 3 kind:1, 0 kind:30007
  ws://127.0.0.1:33099: 4 stored, 2 kind:1, 0 kind:30007
  ws://127.0.0.1:33197: 3 stored, 1 kind:1, 0 kind:30007
coverage (rendezvous.coverage.get per persona):
  author: 0/0 follows addressable (0%)
  late: 0/0 follows addressable (0%)
  watcher: 0/0 follows addressable (0%)
control-plane fan-out (hubs each persona's control REQ reads):
  author: 3 [ws://127.0.0.1:33099 ws://127.0.0.1:33197 ws://127.0.0.1:45797]
  late: 1 [ws://127.0.0.1:33197]
  watcher: 1 [ws://127.0.0.1:33099]
  hubs per node: min 1, median 1, max 3 — a kinds-only plan without the graph directive is 1 (the pin)
post-plane fan-out (hubs each persona's author-scoped REQ reads):
  author: 3 [ws://127.0.0.1:33197 ws://127.0.0.1:33099 ws://127.0.0.1:45797]
  late: 1 [ws://127.0.0.1:33197]
  watcher: 1 [ws://127.0.0.1:33099]
cross-hub post sightings: 2, never-sighted pairs: 4 (over 3 crossing posts)
  post 1b5846bd by author (turn 9): late never, watcher +5
  post 25382782 by author (turn 12): late never, watcher +2
  post a9b9ec6f by author (turn 5): late never, watcher never
attachments from other personas (ADR 0035 over real sockets):
  author: 0 foreign, 0 from other hubs
  late: 0 foreign, 0 from other hubs
  watcher: 0 foreign, 0 from other hubs

## Harness interventions

- author: 0 interventions, 3 idle turns
- watcher: 0 interventions, 3 idle turns

## Invariants

- trust values: no NaNs
- mute list versions: monotonic
- ALERT: trust-share ingestion (ADR 0028): NOT observed — no persona's peer matrix carries an ingested share; self vectors may be full while the gossip between them never flowed
- notifications per persona: map[author:0 late:0 watcher:0]
- notifications per hour: map[author:map[] late:map[] watcher:map[]]
- engine errors by module: map[]
