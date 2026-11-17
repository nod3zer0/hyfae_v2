# hyfsim morning report

Run: 2026-11-17T01:40:53+01:00 to 2026-11-17T01:41:13+01:00, 14 turns.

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

- reader-a: 0 flags filed, 0 votes cast; honors: nothing applied
- reader-b: 0 flags filed, 0 votes cast; honors: nothing applied
- reader-c: 0 flags filed, 0 votes cast; honors: nothing applied
- seed: 0 flags filed, 0 votes cast; honors: nothing applied

## Fact checks

ADR 0034's measured effect: contemporaneous snapshot evidence of checks reaching
each viewer, plus wiki revision notifications. Legacy impressions without per-post evidence
are unmeasured, not unchecked. Checked exposure excludes a contemporaneous hidden tier.

(no scenario-registered or offline-annotated claims)

## Traction engagement

The sharing-and-discussion axes the feed now ranks on (ADR 0032): what each
persona actually landed on them.

- reader-a: 0 reposts cast, 0 comments posted
- reader-b: 0 reposts cast, 0 comments posted
- reader-c: 0 reposts cast, 0 comments posted
- seed: 0 reposts cast, 0 comments posted

## Per-persona morning view

Each persona's top feed page and strongest trust entries at run end.

- reader-a:
    feed: [3aaa9a6e0959e97cb6d5a153a50ef12dd2877dbc70700e0448fbf9055d8678e5] seed (tags: signal-test) "signal three: final marker of the spread run"
    feed: [4da11acb3bc50c47137eb5c687e09bbc30135175c3cf09674b7bb1a34f347bde] seed (tags: signal-test) "signal two: second marker, same tag, later beat"
    feed: [21f4d82c6ce6debeb512627633a0bc1d8f8097a0af09fe37c8950ed186f6611d] seed (tags: signal-test) "signal one: propagation check across the fabric"
- reader-b:
    feed: [3aaa9a6e0959e97cb6d5a153a50ef12dd2877dbc70700e0448fbf9055d8678e5] seed (tags: signal-test) "signal three: final marker of the spread run"
    feed: [4da11acb3bc50c47137eb5c687e09bbc30135175c3cf09674b7bb1a34f347bde] seed (tags: signal-test) "signal two: second marker, same tag, later beat"
    feed: [21f4d82c6ce6debeb512627633a0bc1d8f8097a0af09fe37c8950ed186f6611d] seed (tags: signal-test) "signal one: propagation check across the fabric"
- reader-c:
    feed: [3aaa9a6e0959e97cb6d5a153a50ef12dd2877dbc70700e0448fbf9055d8678e5] seed (tags: signal-test) "signal three: final marker of the spread run"
    feed: [4da11acb3bc50c47137eb5c687e09bbc30135175c3cf09674b7bb1a34f347bde] seed (tags: signal-test) "signal two: second marker, same tag, later beat"
    feed: [21f4d82c6ce6debeb512627633a0bc1d8f8097a0af09fe37c8950ed186f6611d] seed (tags: signal-test) "signal one: propagation check across the fabric"
- seed:
    feed: [3aaa9a6e0959e97cb6d5a153a50ef12dd2877dbc70700e0448fbf9055d8678e5] seed (tags: signal-test) "signal three: final marker of the spread run"
    feed: [4da11acb3bc50c47137eb5c687e09bbc30135175c3cf09674b7bb1a34f347bde] seed (tags: signal-test) "signal two: second marker, same tag, later beat"
    feed: [21f4d82c6ce6debeb512627633a0bc1d8f8097a0af09fe37c8950ed186f6611d] seed (tags: signal-test) "signal one: propagation check across the fabric"

## Relay fabric

hubs (stored events per hub store):
  ws://127.0.0.1:39735: 7 stored, 3 kind:1, 0 kind:30007
  ws://127.0.0.1:36467: 5 stored, 3 kind:1, 0 kind:30007
  ws://127.0.0.1:42805: 5 stored, 3 kind:1, 0 kind:30007
coverage (rendezvous.coverage.get per persona):
  reader-a: 0/0 follows addressable (0%)
  reader-b: 0/0 follows addressable (0%)
  reader-c: 0/0 follows addressable (0%)
  seed: 0/0 follows addressable (0%)
control-plane fan-out (hubs each persona's control REQ reads):
  reader-a: 1 [ws://127.0.0.1:36467]
  reader-b: 1 [ws://127.0.0.1:42805]
  reader-c: 1 [ws://127.0.0.1:39735]
  seed: 3 [ws://127.0.0.1:36467 ws://127.0.0.1:39735 ws://127.0.0.1:42805]
  hubs per node: min 1, median 1, max 3 — a kinds-only plan without the graph directive is 1 (the pin)
post-plane fan-out (hubs each persona's author-scoped REQ reads):
  reader-a: 1 [ws://127.0.0.1:36467]
  reader-b: 1 [ws://127.0.0.1:42805]
  reader-c: 1 [ws://127.0.0.1:39735]
  seed: 3 [ws://127.0.0.1:42805 ws://127.0.0.1:36467 ws://127.0.0.1:39735]
cross-hub post sightings: 6, never-sighted pairs: 0 (over 3 crossing posts)
  post 21f4d82c by seed (turn 3): reader-a +4, reader-b +11
  post 3aaa9a6e by seed (turn 13): reader-a +1, reader-b +1
  post 4da11acb by seed (turn 10): reader-a +4, reader-b +4
attachments from other personas (ADR 0035 over real sockets):
  reader-a: 0 foreign, 0 from other hubs
  reader-b: 0 foreign, 0 from other hubs
  reader-c: 0 foreign, 0 from other hubs
  seed: 0 foreign, 0 from other hubs

## Harness interventions

- reader-a: 0 interventions, 2 idle turns
- reader-c: 0 interventions, 2 idle turns

## Invariants

- trust values: no NaNs
- mute list versions: monotonic
- ALERT: trust-share ingestion (ADR 0028): NOT observed — no persona's peer matrix carries an ingested share; self vectors may be full while the gossip between them never flowed
- notifications per persona: map[reader-a:0 reader-b:0 reader-c:0 seed:0]
- notifications per hour: map[reader-a:map[] reader-b:map[] reader-c:map[] seed:map[]]
- engine errors by module: map[]
