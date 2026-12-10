# 06 — ring rows never promoted; the widen fetched from the wrong relays; silent subscribe failures

Date: 2026-12-10 evening, second report on the fresh build. "Awesome seems
to be working" — then: a standing-query card not clickable and shown
twice, the most active tag's feed empty, subscriptions silently
not-added/removed.

## What the live log showed

Fresh account boot (`no account on this device yet` → create — correct
for empty slots), hub backfill 1494 events, three
`active-interest pin failed: TimeoutException` lines, two `home feed
refresh failed` timeouts during the backfill window.

## Root causes

1. **Ring rows never promote.** The discovery ring samples strangers'
   posts with `discovered=1` — invisible to every tag feed
   (`ListNotesByTag` filters `discovered = 0`). `SaveNote`'s upsert arm
   never touched that flag, so the tag pin's own widen fetch re-saved the
   ring rows and they **stayed invisible forever**. The user's "most
   active tag is now empty": their subscribed tag's notes were all
   ring-flagged, and the pin's fetch could not promote them.
   Fix: `SaveNote`'s conflict arm clears `discovered` — the ordinary
   path's acceptance IS the promotion (mirror of `SaveDiscoveryNote`'s
   re-affirmation, whose `WHERE discovered = 1` keeps a later ring replay
   from demoting). Store tests pin both halves.

2. **The widen fetched from the wrong relays.** The pump's legs are raw
   `ConnectionManager` subscriptions whose notes never pass
   `Subscriber.ingest` — until this fix, the ONLY `RecordTagActivity`
   caller. The tag atlas therefore never learned where tags live from
   actual content traffic, and the widen's relay plan fell back to the
   bootstrap seeds: real internet relays, nondeterministic, slow.
   Fix: `pumpNote` records tag activity from `n.Tags × n.SeenOn` before
   the dedup return.

3. **The silent subscribe add/remove.** `interest.set` runs the retention
   snapshot per pin (`loadNotes`: 8 correlated `EXISTS` subqueries per
   note row). The `ratings` table had no `post_id`-leading index — every
   probe was a full ratings scan. At a backfilled account's scale that
   made the op seconds-long, the pin's 4s timeout fired, and the pin
   rolled back with only a `debugPrint`. Fix: `idx_ratings_post` added
   (schema re-run reaches restored stores), and the pin failure now
   surfaces the existing `tagsSubscribeFailed` snackbar.

4. **The standing-query card** (not clickable / shown twice) — located in
   `standing_search_query_row.dart`, shared by the search screen and the
   standing-requests screen; the duplicate is the same entry rendered by
   both surfaces. NOT yet fixed — carry-over item, needs the two
   surfaces' row-source audit.

## The e2e gap (owner instruction)

The hermetic hub serves no content, so a widen-with-results never ran —
the hole the ticket-04 self-deadlock shipped through. Fixes:

- `localrelay.Seed` + `relayhub -seed N`: N real signed `t:bench` kind-1
  notes through `AddEvent` (the WS path's signature check doesn't run,
  but the seeds sign honestly so ingesting nodes' id+sig gates pass).
- `widen_saves` flow: node A publishes bench-tagged notes; node B follows
  A (the follow leg's subscriber ingest is what records tag activity — a
  query's direct saves bypass it, which the flow's first draft tripped
  over), then fires `post.feed {tags:[bench], widen:true}` and asserts
  the hub's seeded content came back, `consultedRelays` names the hub,
  and a re-widen stays cheap. Gated on `E2E_HUB_SEED=3`, failing loudly
  at the door without it.
- **Negative proof**: with the ticket-04 self-deadlock re-inserted, the
  flow fails with `op post.feed timed out` — the hang the e2e previously
  could not see. Restored; all seven flows pass.

## Verification

`make wasmtest` exit 0; ring-promotion + notification store tests PASS
(sqlite_fts5); `flutter analyze` 0 errors; `flutter test` +891 all
passed; all seven e2e flows PASS on the rebuilt bundle;
`web/hyfae.wasm` byte-identical with `build/web-e2e`.

## Open

- Standing-query card: not clickable + duplicate rendering (both
  surfaces render the shared row; the search screen's section and the
  settings screen both feed the same provider) — next ticket.
- Account-gate picker (boot with existing accounts auto-creates instead
  of asking) — carried from the 16:29 log.
