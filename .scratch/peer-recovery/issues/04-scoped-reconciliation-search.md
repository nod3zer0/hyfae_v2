# 04: Add selective reconciliation and bounded historical search to recovery

Type: task
Status: open
Blocked by: 03

## Change

Extend ticket-03 recovery sessions with two scoped operations: exact set
reconciliation for large known collections and bounded local-index queries for
historical text discovery. Keep them distinct.

### Selective negentropy

Reuse the existing author-scoped NIP-77 algorithm and session bounds rather than
introducing a second reconciliation convention. Run it only after relay-room
discovery selects one or a few suitable holders. Do not broadcast reconciliation
to the room.

For a large author archive or other explicitly supported scope:

1. Establish the target scope and completeness denominator where available. An
   archive checkpoint can define an author's intended event-ID/media coverage;
   watermarks and follow-observed reports remain candidate evidence, not proof.
2. Materialize both sides' permitted set under identical scope and sharing rules.
3. Reconcile fingerprints within existing frame, round, set-size, concurrency,
   and time budgets.
4. Return only the requester's missing IDs for ticket-03 direct fulfillment.
5. Preserve one-way semantics; a holder that also wants recovery opens its own
   request under its own policy.

Specific IDs and small threads skip negentropy. Fallback remains the existing
relay reconciliation or plain author want, never a permanent equality/absence
claim. Replaceable-event canonicalization remains an ingest concern, not a
negentropy decision.

### Bounded historical index queries

Negentropy does not search text. For historical text/search recovery, prefer the
existing relay-room query so every present holder can contribute matching IDs.
When a selected direct peer offers index service, allow a separately advertised,
bounded operation against its local index:

- selective author/tag/thread/time/text scope required;
- query complexity, result count, response bytes, execution time, and concurrent
  sessions capped by the sharing rule;
- results are matching event IDs and attribution evidence, not trusted content;
  original signed events still arrive through ticket 03 and verify locally;
- query and result ranking are deterministic enough to resume or merge multiple
  holders without declaring global completeness;
- query interests and inventory fingerprints are treated as metadata disclosure,
  not free public broadcasting.

Generic public recovery never reconciles or searches circle, DM, family-sync,
or membership records. Their specialized delivery paths remain the only option.

## Acceptance

- Two mostly overlapping 10,000-ID author sets with a small symmetric difference
  exchange bounded reconciliation frames and only the missing IDs, not a full
  inventory dump; existing set-cap fallback remains deterministic.
- Reconciliation starts only after holder selection. A room of capable holders
  never receives one direct session request per holder.
- Specific-ID and small-thread recovery skips reconciliation entirely.
- Empty sets, complementary holders, same-count differing sets, stale frames,
  oversized scopes, malformed fingerprints, and peer silence all produce
  bounded fallback rather than false completeness.
- A checkpoint-scoped archive can be completed across complementary peers while
  the UI/protocol distinguishes checkpoint-complete from merely peer-exhausted.
- Direct text queries require selective scope and enforce time/result/byte/
  concurrency limits. Results from multiple holders merge by event ID and only
  verified events satisfy the search.
- Fingerprints and index queries reveal no protected inventory, and no protected
  record is returned even when its ID or text matches.
