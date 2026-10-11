# 08: Note origins — persisting relay provenance for the edition fetch

Type: task
Status: in progress
Blocked by: 05

## Question

The user's ask: *"That should not be much issue no? Just add that
property to code, we store whole originals of posts no?"* — make
ticket 05's recorded deviation real: `post.editions`' network pass
should prefer the relays where the original was actually observed,
per that ticket's own scope-3 clause ("prefer where the *original*
was seen, `Note.SeenOn` — reuse `RelayHints` rather than inventing a
second mechanism").

The user's framing is half right, and the wrong half is the point:
the note's **content** is stored whole (`raw_event`), but **which
relay served it** is local observation metadata that today dies at
the pump. The fix is small, but it is plumbing, not a column.

## Why this needs a ticket of its own

`Note.SeenOn` is transient (populated on receipt, never a wire field —
`note.go:38-46`). The event pump (`startEventPump`) unmarshals `Raw`
and calls `e.DeliverEvent(&evt)` with the bare event: the note the
module persists is reconstructed from `evt`, a shape that never
carried `SeenOn`. Making provenance survive that hop is a change to
where storage happens, which is exactly what a ticket is for.

## Scope

1. **The table.** `note_origins(note_id TEXT, relay_id TEXT, PRIMARY
   KEY(note_id, relay_id))` — one row per (note, relay) this node
   observed serving that note. Both directions matter for the
   no-cascade choice, recorded here because the reasoning is the
   ticket's: `relay_id` references `relays(url)` with NO cascade
   delete (a relay row leaving must not erase the observation —
   `GetHistoricalRelays` already reconstructs unknown-hint relays
   from the bare ID); `note_id` gets NO FK at all, mirroring
   `post_editions.edition_id`'s own no-FK rule (relay backfill pruning
   must not erase the record of where a pruned note was seen — a
   later re-fetch can still ask there). Rows are append-only and
   idempotent (`ON CONFLICT DO NOTHING`): seen is seen.
2. **The repository surface.** `NoteRepository` gains
   `SaveOrigins(ctx, noteID string, relayIDs []string)` (idempotent
   upsert, one statement with `json_each` or an executemany-style
   loop, whichever sqlc's analyzer takes) and `OriginsFor(ctx, noteID)
   ([]string, error)`. One method pair, on the notes repo because
   origins are a note attribute; nothing else in `Store` changes.
3. **The write point.** The pump's delivery loop
   (`cmd/hyfae_ffi/engine.go`, the `for n := range sub.Notes` body):
   after the dedup check and before `e.DeliverEvent(&evt)`, record
   `n.SeenOn` through the store (`discoverySink` already carries it —
   widen that struct or pass the store alongside). Best-effort and
   logged, never a failed delivery: provenance is a hint, and the
   edition fetch's bootstrap fallback still stands behind it. Only
   notes that reach `DeliverEvent` (self + followed authors + other
   kinds) — discovery-ring notes never reach the engine, and their
   origins are not asked for.
4. **The read point.** `fetchEditionSiblings` seeds the per-member
   query's `RelayHints` from `p.notes.OriginsFor(ctx, member.ID)` —
   the refinement ticket 05 recorded: "Seeding RelayHints from SeenOn
   is the refinement once the pump carries provenance." RelayHints is
   already consulted first by `GetHistoricalRelays` (thread-home hints
   first, outboxes, then tag archives), so the hint needs no new
   routing code, only a caller. Empty origins (a locally-created
   original, pre-08 storage) degrade to the existing plan: the
   recorded-bootstrap fallback, unchanged.
5. **Tests.** Repository: upsert idempotence, list-back, note deletion
   leaves rows (the no-FK promise), relay deletion leaves rows. The
   FFI pump test: a note arriving over a real localrelay lands its
   relay ID in `note_origins`. The module test: `fetchEditionSiblings`
   with recorded origins issues its REQ to the hinted relay (the
   scriptedDialer records the plan); with no origins, the plan is the
   pre-ticket shape.
6. **Docs.** No API change — origins are a storage seam, no op or wire
   field changes. `docs regenerated` n/a.

## Acceptance

- A note observed on relay X by the pump has an `note_origins` row
  (note, X) that survives the note's own deletion and the relay row's
  removal.
- `post.editions` on a held original whose origins name relay X asks X
  first for siblings; a never-observed original keeps the
  fallback-to-bootstrap plan of ticket 05.
- Backend suites green, wasm cross-compile clean, vet clean.

## Out of scope

- Querying provenance from the UI (a "seen on" debug surface): not a
  reader-facing fact.
- Origins for backfilled notes (Backfill's `netNotes` cache already
  tracks them in memory; merging that into the table is a later pass
  if the module's own fetches ever need it — they don't today, their
  results go through `Save` and the pump records nothing for them).
- Throttling or bounding the table's growth: rows are bounded by
  (notes held) x (relays used), both small, and `Delete` cascades on
  neither side by design; a retention pass is a separate concern if
  it ever matters.

## Comments
