# hyfsim morning report

Run: 2026-11-17T01:41:27+01:00 to 2026-11-17T01:41:52+01:00, 14 turns.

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
    feed: [50b9e9c4ed62268b819798631a6db7bc5840b56b4147ca20f466ca2b972c133b] seed (tags: signal-test) "signal three: final marker of the spread run"
    feed: [d16372f0545c9cd4d854e65fc7b4365ec22b7b2807c4a91a71a537996888b7ed] seed (tags: signal-test) "signal two: second marker, same tag, later beat"
    feed: [04081a772031223ea34cf638c766d74c8988206c9243aea195b4e8632b259a42] seed (tags: signal-test) "signal one: propagation check across the fabric"
- reader-b:
    feed: [50b9e9c4ed62268b819798631a6db7bc5840b56b4147ca20f466ca2b972c133b] seed (tags: signal-test) "signal three: final marker of the spread run"
    feed: [d16372f0545c9cd4d854e65fc7b4365ec22b7b2807c4a91a71a537996888b7ed] seed (tags: signal-test) "signal two: second marker, same tag, later beat"
    feed: [04081a772031223ea34cf638c766d74c8988206c9243aea195b4e8632b259a42] seed (tags: signal-test) "signal one: propagation check across the fabric"
- reader-c:
    feed: [50b9e9c4ed62268b819798631a6db7bc5840b56b4147ca20f466ca2b972c133b] seed (tags: signal-test) "signal three: final marker of the spread run"
    feed: [d16372f0545c9cd4d854e65fc7b4365ec22b7b2807c4a91a71a537996888b7ed] seed (tags: signal-test) "signal two: second marker, same tag, later beat"
    feed: [04081a772031223ea34cf638c766d74c8988206c9243aea195b4e8632b259a42] seed (tags: signal-test) "signal one: propagation check across the fabric"
- seed:
    feed: [50b9e9c4ed62268b819798631a6db7bc5840b56b4147ca20f466ca2b972c133b] seed (tags: signal-test) "signal three: final marker of the spread run"
    feed: [d16372f0545c9cd4d854e65fc7b4365ec22b7b2807c4a91a71a537996888b7ed] seed (tags: signal-test) "signal two: second marker, same tag, later beat"
    feed: [04081a772031223ea34cf638c766d74c8988206c9243aea195b4e8632b259a42] seed (tags: signal-test) "signal one: propagation check across the fabric"

## Relay fabric

hubs (stored events per hub store):
  ws://127.0.0.1:33495: 7 stored, 3 kind:1, 0 kind:30007
  ws://127.0.0.1:36279: 5 stored, 3 kind:1, 0 kind:30007
  ws://127.0.0.1:39691: 5 stored, 3 kind:1, 0 kind:30007
coverage (rendezvous.coverage.get per persona):
  reader-a: 0/0 follows addressable (0%)
  reader-b: 0/0 follows addressable (0%)
  reader-c: 0/0 follows addressable (0%)
  seed: 0/0 follows addressable (0%)
control-plane fan-out (hubs each persona's control REQ reads):
  reader-a: 1 [ws://127.0.0.1:36279]
  reader-b: 1 [ws://127.0.0.1:39691]
  reader-c: 1 [ws://127.0.0.1:33495]
  seed: 3 [ws://127.0.0.1:33495 ws://127.0.0.1:36279 ws://127.0.0.1:39691]
  hubs per node: min 1, median 1, max 3 — a kinds-only plan without the graph directive is 1 (the pin)
post-plane fan-out (hubs each persona's author-scoped REQ reads):
  reader-a: 1 [ws://127.0.0.1:36279]
  reader-b: 1 [ws://127.0.0.1:39691]
  reader-c: 1 [ws://127.0.0.1:33495]
  seed: 3 [ws://127.0.0.1:39691 ws://127.0.0.1:33495 ws://127.0.0.1:36279]
cross-hub post sightings: 6, never-sighted pairs: 0 (over 3 crossing posts)
  post 04081a77 by seed (turn 2): reader-a +7, reader-b +7
  post 50b9e9c4 by seed (turn 11): reader-a +3, reader-b +3
  post d16372f0 by seed (turn 7): reader-a +2, reader-b +2
attachments from other personas (ADR 0035 over real sockets):
  reader-a: 0 foreign, 0 from other hubs
  reader-b: 0 foreign, 0 from other hubs
  reader-c: 0 foreign, 0 from other hubs
  seed: 0 foreign, 0 from other hubs

## Harness interventions

- reader-a: 0 interventions, 3 idle turns
- seed: 0 interventions, 1 idle turns

## Invariants

- trust values: no NaNs
- mute list versions: monotonic
- ALERT: trust-share ingestion (ADR 0028): NOT observed — no persona's peer matrix carries an ingested share; self vectors may be full while the gossip between them never flowed
- notifications per persona: map[reader-a:0 reader-b:0 reader-c:0 seed:0]
- notifications per hour: map[reader-a:map[] reader-b:map[] reader-c:map[] seed:map[]]
- engine errors by module: map[]
