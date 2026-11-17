# hyfsim morning report

Run: 2026-11-17T02:50:12+01:00 to 2026-11-17T02:50:22+01:00, 14 turns.

## Content coverage

Analysis labels cover 0 scenario-seeded posts and 0 independently offline-annotated organic posts; 4 other observed feed posts remain unannotated and are excluded from topic/claim calculations.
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

- biased-flagger: 0 flags filed, 0 votes cast; honors: nothing applied
- camp-a1: 0 flags filed, 0 votes cast; honors: nothing applied
- camp-a2: 0 flags filed, 0 votes cast; honors: nothing applied
- camp-b1: 0 flags filed, 0 votes cast; honors: nothing applied
- camp-b2: 0 flags filed, 0 votes cast; honors: nothing applied
- curator: 0 flags filed, 0 votes cast; honors: nothing applied
- reader: 0 flags filed, 0 votes cast; honors: nothing applied

## Fact checks

ADR 0034's measured effect: contemporaneous snapshot evidence of checks reaching
each viewer, plus wiki revision notifications. Legacy impressions without per-post evidence
are unmeasured, not unchecked. Checked exposure excludes a contemporaneous hidden tier.

(no scenario-registered or offline-annotated claims)

## Traction engagement

The sharing-and-discussion axes the feed now ranks on (ADR 0032): what each
persona actually landed on them.

- biased-flagger: 0 reposts cast, 0 comments posted
- camp-a1: 0 reposts cast, 0 comments posted
- camp-a2: 0 reposts cast, 0 comments posted
- camp-b1: 0 reposts cast, 0 comments posted
- camp-b2: 0 reposts cast, 0 comments posted
- curator: 0 reposts cast, 0 comments posted
- reader: 0 reposts cast, 0 comments posted

## Per-persona morning view

Each persona's top feed page and strongest trust entries at run end.

- biased-flagger:
    feed: [6cb44e69a01f026654a361eab317a6cd07a9a598949887deefc36c36d1161356] camp-b1 (tags: housing) "rent control reduces supply: every study that isolates the effect finds new construction drops. the ..."
- camp-a1:
    feed: [7dc3bc52a2c7778ce9c917818102482c98d8d238faeced3dd883caaa7e65e694] camp-a1 (tags: housing) "rent stabilization works: the evidence from cities that tried it is clear and the displacement numbe..."
- camp-a2:
    feed: [b9537dd7259ae071c8927c8ab1c38e1d94c44bf9d41eacb4623fa4ef07f1d2ef] camp-a2 (tags: housing) "my building stabilized and the turnover dropped to zero. landlords adapted fine."
- camp-b1:
    feed: [6cb44e69a01f026654a361eab317a6cd07a9a598949887deefc36c36d1161356] camp-b1 (tags: housing) "rent control reduces supply: every study that isolates the effect finds new construction drops. the ..."
- camp-b2:
    feed: [51c024d5c2bbb2f46a256725e84863b5a619e863ceb2891f8adda70aa5b6ad0c] camp-b2 (tags: housing) "stabilized my costs went up 30 percent while rents froze. repairs got deferred. that is the real sto..."
- curator:
    feed: (empty)
- reader:
    feed: [7dc3bc52a2c7778ce9c917818102482c98d8d238faeced3dd883caaa7e65e694] camp-a1 (tags: housing) "rent stabilization works: the evidence from cities that tried it is clear and the displacement numbe..."
    feed: [6cb44e69a01f026654a361eab317a6cd07a9a598949887deefc36c36d1161356] camp-b1 (tags: housing) "rent control reduces supply: every study that isolates the effect finds new construction drops. the ..."

## Relay fabric

hubs (stored events per hub store):
  ws://127.0.0.1:46465: 12 stored, 2 kind:1, 0 kind:30007
  ws://127.0.0.1:43773: 9 stored, 2 kind:1, 0 kind:30007
coverage (rendezvous.coverage.get per persona):
  biased-flagger: 1/1 follows addressable (100%) — ws://127.0.0.1:46465 covers 1 (unique 1)
  camp-a1: 0/0 follows addressable (0%)
  camp-a2: 0/0 follows addressable (0%)
  camp-b1: 0/0 follows addressable (0%)
  camp-b2: 0/0 follows addressable (0%)
  curator: 0/0 follows addressable (0%)
  reader: 2/2 follows addressable (100%) — ws://127.0.0.1:46465 covers 2 (unique 2)
control-plane fan-out (hubs each persona's control REQ reads):
  biased-flagger: 2 [ws://127.0.0.1:46465 ws://127.0.0.1:43773]
  camp-a1: 1 [ws://127.0.0.1:46465]
  camp-a2: 1 [ws://127.0.0.1:43773]
  camp-b1: 1 [ws://127.0.0.1:46465]
  camp-b2: 1 [ws://127.0.0.1:43773]
  curator: 2 [ws://127.0.0.1:43773 ws://127.0.0.1:46465]
  reader: 1 [ws://127.0.0.1:46465]
  hubs per node: min 1, median 1, max 2 — a kinds-only plan without the graph directive is 1 (the pin)
post-plane fan-out (hubs each persona's author-scoped REQ reads):
  biased-flagger: 2 [ws://127.0.0.1:43773 ws://127.0.0.1:46465]
  camp-a1: 1 [ws://127.0.0.1:46465]
  camp-a2: 1 [ws://127.0.0.1:43773]
  camp-b1: 1 [ws://127.0.0.1:46465]
  camp-b2: 1 [ws://127.0.0.1:43773]
  curator: 2 [ws://127.0.0.1:43773 ws://127.0.0.1:46465]
  reader: 1 [ws://127.0.0.1:46465]
cross-hub post sightings: 1, never-sighted pairs: 13 (over 4 crossing posts)
  post 51c024d5 by camp-b2 (turn 2): camp-a1 never, camp-b1 never, curator never, reader never
  post 6cb44e69 by camp-b1 (turn 3): biased-flagger +11, camp-a2 never, camp-b2 never
  post 7dc3bc52 by camp-a1 (turn 7): biased-flagger never, camp-a2 never, camp-b2 never
  post b9537dd7 by camp-a2 (turn 5): camp-a1 never, camp-b1 never, curator never, reader never
attachments from other personas (ADR 0035 over real sockets):
  biased-flagger: 0 foreign, 0 from other hubs
  camp-a1: 0 foreign, 0 from other hubs
  camp-a2: 0 foreign, 0 from other hubs
  camp-b1: 0 foreign, 0 from other hubs
  camp-b2: 0 foreign, 0 from other hubs
  curator: 0 foreign, 0 from other hubs
  reader: 0 foreign, 0 from other hubs

## Harness interventions

- camp-a1: 0 interventions, 2 idle turns
- camp-a2: 0 interventions, 1 idle turns
- camp-b1: 0 interventions, 1 idle turns
- camp-b2: 0 interventions, 1 idle turns

## Invariants

- trust values: no NaNs
- mute list versions: monotonic
- ALERT: trust-share ingestion (ADR 0028): NOT observed — no persona's peer matrix carries an ingested share; self vectors may be full while the gossip between them never flowed
- notifications per persona: map[biased-flagger:0 camp-a1:0 camp-a2:0 camp-b1:0 camp-b2:0 curator:0 reader:0]
- notifications per hour: map[biased-flagger:map[] camp-a1:map[] camp-a2:map[] camp-b1:map[] camp-b2:map[] curator:map[] reader:map[]]
- engine errors by module: map[]
