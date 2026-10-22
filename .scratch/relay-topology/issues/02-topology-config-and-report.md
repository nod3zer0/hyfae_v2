# 02 — Topology config knobs and the relay report section

Status: open

Blocked by: 01

Config: relay count, persona→relay pin map, one default topology (two
community relays + one bridge, seed follows crossing them, reusing the
factcheck cast). Report section (D5): per-persona
`rendezvous.coverage.get` (total/reachable/ratio, perRelay[]), per-relay
stored-event counts (localrelay exposes its store size), cross-relay
delivery lag from events.jsonl (authoring act turn vs reader's first
feed sighting for crossing posts), wantlist/backfill traffic if visible
in events, and a kind:30007 cross-relay count (attachments seen on
nodes other than the attacher's — ADR 0035 over real sockets).

## Tests

- Config parse defaults (no pins → round-robin over relays).
- Report renders the section on a scripted relay run; lag numbers
  non-negative and finite.
