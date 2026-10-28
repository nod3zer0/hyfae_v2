# 04: Alarm, attestation, and the viewer-local quarantine they imply

Type: task
Status: not started
Blocked by: 03
ADR: 0041

## Scope

Engine-side, per whatever ticket 03 settled on:

- Publish the alarm from the account key (a control's op; the key is already in
  the running engine, which is the whole point — nothing to have saved).
- Publish and ingest attestations.
- **Derive** a per-viewer quarantine state from the events this viewer holds and
  this viewer's trust, rather than storing a flag. There is no global bit and none
  gets invented (ADR 0041).
- Freeze trust weight for a quarantined pubkey **as a vouching source**, not only
  as a posting source. This is the part that actually matters in a trust-ranked
  network: a stolen key with good history is a laundering machine, and suppressing
  its posts while leaving its endorsements live defends the wrong thing.

## Must be true when this closes

- The tally the UI will read is computed from received signatures. A
  self-reported count never enters the projection.
- An attestation from a quarantined key about its own successor contributes zero.
- A quarantined pubkey stays reachable — profile readable, DMs deliverable —
  because the conversation that clears the quarantine is delivered through those.
  Flagged out of feeds and recommendation, not deleted and not hidden wholesale.
- Feeds and `rank()` treat quarantine as *frozen weight*, distinguishable from
  zero weight, so an exonerated key resumes where it stopped instead of starting
  cold.

## Tests

- Derivation: alarm alone; claim alone; claim + attestations; claim attested by
  the quarantined key itself (contributes zero); attestation for an unknown key.
- Trust weighting is a pure function over (attestations held, viewer trust) so it
  can be tested without relays — follow the shape of the existing trust tests
  rather than standing up a network.
- Weight freeze actually blocks vouching: a rating or endorsement issued by a
  quarantined key does not move `rank()` for anyone.
- Reachability while flagged: a DM to a flagged key still lands.
- `jj status` before describing — `go test ./pkg/hyfsim` dirties `verification.json`.
