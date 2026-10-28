# 01 - Drain the app's fetched-note cache into the engine; stop the traceless comment drop

Type: task
Status: resolved

## Purpose

The backfill's whole contract is "a node that missed content heals its
modules". On the real relay fabric the engine keeps that promise — proven
by the scripted gates and the 100×10 run — but **in the FFI app the last
hop is missing**, so none of that healing reaches a user's feed:

- `cmd/hyfae_ffi/engine.go:1679` passes `netNotes` itself as the
  backfill's sink. Fetched notes land in the cache, inform serving and
  dedup, and **nothing ever drains them into the engine** — no module
  ever sees a fetched note (finding RL-S 6).
- `pkg/v3/modules/comment/comment.go:347`: a comment whose root this node
  doesn't hold is **dropped, not stored** — and because `NoteFromEvent`
  never derives `ReplyTo` (modules set it only on persist), the dropped
  comment leaves no held note with a reference either. Gap detection's
  dangling-ref layer is therefore structurally blind to the exact hole the
  pump just displayed: the shape never self-heals (finding RL-S 5).

Together: in the shipped app, a comment (or a rating, kind 8801 FK-dropped
against the missing post row) arriving under a missing parent is lost
forever. The sim already carries the working shape and its gates prove the
engine side — this ticket is app-side correctness, not engine behavior.

## Approach

Mirror what `backend/pkg/hyfsim/relaybackfill.go` stands for the sim, in
the app:

1. Replace the bare-cache sink with a sink that puts to `netNotes` AND
   hands the note to `engine.DeliverEvent` (same entry point the pump
   uses; module ingest is idempotent by content-derived id, so a
   pump/sink double-arrival costs one no-op insert).
2. Make the rootless-comment drop visible to gap detection. Cheapest
   faithful option: keep a wire-shaped note (with derived `ReplyTo`) in
   the delivery cache when ingest drops the comment — the app's pump cache
   is the analogue of the sim's `withThreadRefs` retention. Alternative:
   store unresolved comments and resolve on parent arrival; bigger, only
   if the owner prefers module-level retention.
3. The pump's re-read from persisted since-marks re-feeds refused events
   once the parent exists on re-query; verify the sink path replays (or
   that the pump re-read does) for the rating FK class too — the sim's
   `referencesNote` replay is the reference behavior.

## Definition of done

- A scripted scenario at the **app composition** (FFI root's wiring, not
  the sim's) heals the radek shape end to end: comment + rating under an
  unreachable root → FK/drop → root fetched → both halves in the modules.
- The relay gates keep passing unchanged (they pin the engine, not the
  wiring).
- Findings RL-S 5 and 6 marked fixed in `~/hyfsim_runs/relay-scale-status.md`.

## Comments

Implemented. Landed as one change:

- `network.DispatchSink` (`pkg/v3/network/dispatchsink.go`) with `Keep`
  (keep-and-dispatch) / `Put` (Keep + replay of referencing cached notes),
  plus `ReferencesNote` and `WithThreadRefs` pulled up from the sim.
- The app pump (`startEventPump`) now retains every engine-bound delivery
  into `netNotes` through `WithThreadRefs`; `startBackfill`'s sink is a
  `DispatchSink` delivering via `engine.DeliverEvent`.
- `simSink`/`simIngest` run the shared `DispatchSink`, so the green relay
  gates now exercise the app's own last hop. The heal gate + control + the
  `DispatchSink` unit tests (`dispatchsink_test.go`) all pass.

Caveat kept honest: a cross-node backfill heal cannot be a Go test at the
literal FFI composition — `startBackfill`/`startEventPump` read the
`InitEngine` globals (`netConn`/`netQueue`/`netNotes`/`eng`) and two
`InitEngine` instances cannot coexist in one process. The sim relay gate
remains the project's proxy for that path; the point of this change is that
the proxy now runs the same `DispatchSink` the app runs.
