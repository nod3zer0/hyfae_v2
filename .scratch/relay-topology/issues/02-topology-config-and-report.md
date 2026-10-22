# 02 — Topology config knobs and the relay report section

Status: done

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

## Done notes

- Knobs: `relays` + `relayPins` (persona → hub index, validated against
  the cast and the fabric size); default topology shipped as
  `cmd/hyfsim/relaydefault.yaml` — factcheck cast, hubs 0/1 split the
  cast, the seed graph's cross-cluster connectors (petr, zuzka, onka)
  ride bridge hub 2 so their follow edges cross hubs by construction.
  A test parses that template through the real loader and asserts at
  least one seed edge crosses hubs.
- Section: `Metrics.Relay` (nil on the fake wire) — per-hub stored
  ledgers via a new `localrelay.Count` (a hub holding zero of some kind
  is store-side evidence, not just client-side absence), per-persona
  `rendezvous.coverage.get`, per-post cross-hub lag from the run's own
  events and snapshot sightings (-1 = never sighted, honest absence),
  and per-viewer foreign/cross-hub attachment counts via each persona's
  own `getContext` (ADR 0035 over real sockets).
- Wantlist/backfill volume is **not rendered**: the sim event log
  records engine ops, not network-layer wantlist exchanges, so there is
  nothing honest to print. If ticket 03 needs it, the measurement point
  is the network package's own counters, not the report.
- Cross-hub lag is snapshot-granular (`SnapshotEvery`), not per-turn —
  the -1/≥0 discipline matters more than false precision.

