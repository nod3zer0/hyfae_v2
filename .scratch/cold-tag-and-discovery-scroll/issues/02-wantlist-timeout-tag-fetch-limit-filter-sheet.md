# 02: wantlist broadcast timeout; tag fetch loads everything; filter window inert

## Status

done 2026-09-28

## Report

Three follow-up issues from the user's live test, verbatim (the last
one mid-ticket):

> Unhandled Exception: TimeoutException after 0:00:04.000000 ...
> WantlistBroadcaster.tagRange ... _maybeTriggerBackfill
>
> if I open new tag it seems to have once again that issue where it
> loads everything not the smart way the discovery feed does it
>
> filter window also does nothing

## Diagnosis

**Issue 1 (wantlist timeout).** `rendezvous.wantlist.broadcast` called
`queue.Enqueue(note)` on the request's goroutine, and Enqueue's
immediate publish attempt blocks on the wire — on this host the
bootstrap relays are unreachable, so serial 10s WSS timeouts blew past
the frontend's 4s `sendCommand` timeout, and the unhandled
`TimeoutException` crashed out of the scroll handler's future. The
same root cause and the same fix shape as `follow` in
ui-crash-fixes 01: the local decision (queue the want-list) is
complete the moment the note is handed off; the wire round trip must
not block the ack.

**Issue 2 (tag fetch loads everything).** `widenThinTagFeed`'s Query
carried no `Limit` — the Nostr filter was tag+kind only, so the relay
returned its entire history for the tag and every note was ingested.
The Discovery feed's shape (one page, cursor on demand) is what the
user wanted here too.

**Issue 3 (filter window does nothing).** The Apply mechanism worked
(proven by the new regression test before any UI change), but the
interaction model hid it: the dials only took effect after tapping
Apply, the Apply row sat below the fold on a small viewport (the sheet
was a fixed Column), and dismissing the sheet without tapping Apply
discarded the draft. There was also no indication in the feed chrome
that a filter was active.

## Fix

### Issue 1 — async enqueue

`handleBroadcast` now runs `go r.queue.Enqueue(note)` and returns the
query id immediately — the enqueue-off-the-request-path rule
`follow.publishEditionAsync` established. `DeliveryQueue.Enqueue`'s doc
records the contract (the immediate attempt runs on the caller's
goroutine; ops answering a UI request wrap it). Tests that observed
the published note were updated for the asynchrony: the rendezvous
module tests poll with a baseline captured *before* the invoke (a
baseline read after the ack could already include the note and then
wait forever for a second one), the recording publisher gained a
mutex (publishes now arrive concurrently with reads), and the FFI
roundtrip polls for the kind-21000 note.

### Issue 2 — bounded tag fetch

`widenThinTagFeed`'s Filter sets `Limit: maxFeedLimit` (100) — the
Nostr limit returns the most recent N, one page now, with the scroll's
wantlist backfill asking for older ranges on demand. Fan-in across
seeds merges and dedupes, so the worst case is 3x the limit, still
bounded.

### Issue 3 — live-apply filter sheet

- The dials write straight through to `feedFilterProvider` on every
  move (`_update`): the feed screen already watches the provider and
  re-sorts, so the effect is visible immediately behind the sheet.
- Reset live-applies too; the button row becomes "save" (preset) +
  "Done" (close) — no separate commit step to miss.
- The sheet is wrapped in `SingleChildScrollView` so the presets and
  action rows are always reachable on a small viewport.
- The feed's filter FAB changes icon and colors while a non-neutral
  filter ranks the feed (tune -> filter_alt, surface -> accent), so
  "is the filter doing anything" is answerable from the chrome.

## Tests

- New `frontend/test/feed_filter_apply_test.dart`: dragging a dial
  live-applies to the provider (and Reset live-applies back to
  neutral); a quality-up filter scores rated above unrated and a
  recency-down filter scores stale above fresh (the two orderings the
  user would actually see).
- Rendezvous module tests (count=10, -race) and the FFI roundtrip
  green after the async-enqueue adjustments.

Full backend suite green, 137 frontend tests green, analyze clean
(10 pre-existing infos), libhyfae.so rebuilt.

## Post-review notes

Self-review pass, one correctness detail worth recording: the initial
`lastPublished` helper read its baseline inside the call, which is
wrong in both directions — if the publish goroutine lands before the
helper runs, the baseline includes the note and the poll waits forever
for a second; if it lands after, the poll works only by luck of
timing. The fix is structural: the caller captures the baseline before
invoking broadcast, the helper polls past that count. The recording
publisher's unsynchronized slice was a genuine data race the goroutine
exposed (found by -race, fixed with a mutex before commit).
