# 07: codebase-review round 1 — frontend shared plumbing

Source: the frontend shared-plumbing reviewer report of the six-reviewer
codebase-wide round (the third codebase-wide batch, after 05 infra and 06
backend modules). Every finding below was re-verified against the code by
hand before fixing — the report itself contained one wrong claim
(finding 12, refuted below).

## Fixed

1. **engine_helper requestId same-ms collisions** — the id was a
   wall-clock millisecond timestamp; two requests to the same
   module.operation in one millisecond shared it, and each waiter's
   predicate matched the FIRST response to arrive (each got the other's
   data while the second response matched nobody). Burst screens make
   same-ms collisions routine. The id is now a monotonic counter
   (`_nextRequestId`).
   Pinned by `engine_helper_test` 'concurrent same-op requests each
   consume their own response'.

2. **.timeout() on firstWhere leaked a listener per timeout** — the
   wait was abandoned but the predicate listener stayed attached to the
   broadcast stream forever, inspecting every subsequent event. Now an
   explicit `StreamSubscription` + `Completer`, cancelled in a `finally`
   whichever way the wait ended.
   Pinned by 'a timed-out request detaches its listener from the event
   stream'. NOTE the cancel is deliberately NOT awaited: a broadcast
   controller that never closes (every long-lived engine, the test
   mock) resolves its cancel future only via the done signal — awaiting
   it parked the caller indefinitely. The awaiting version failed 39
   widget tests (pumpAndSettle timeouts: the response never reached its
   consumer, so loading spinners never settled); caught by the first
   full-suite run of this batch, fixed with `unawaited`.

3. **comment_thread_provider unguarded state=** — an autoDispose
   provider torn down mid-load threw UnmountedRefException on the bare
   `state=` after the await. Now the refresh-generation + `ref.mounted`
   guard (also supersedes an in-flight refresh with the latest one).
   Load errors degrade to empty (the composer surfaces
   commentPostFailed; an empty thread is the honest shape).

4. **blocked_tags_provider unguarded state=** — same class as 3; the
   guard added, and blockTag/unblockTag bump the generation so a
   follow-up reload supersedes the in-flight one.

5. **dead aggregated-context feature** — context_note.dart,
   aggregated_context_box.dart, Post.aggregatedContext, and the card's
   render block were a feature with no writer anywhere (the provider
   that fed it retired with v2's HTTP API; nothing emits the push).
   Deleted outright.

6. **wasm worker event race at startup** — the worker starts emitting
   as soon as its engine boots (subscriptions fan out before init()
   resolves, which is what assigns onEvent), and the bridge's
   onmessage silently dropped events while the sink was null
   (`if (eventSink) eventSink(...)`). Broadcast streams never buffer
   for late subscribers — the glue now owes the backstop: events
   buffer in `pendingEvents` until onEvent attaches, flush on attach
   (hyfae_bridge.js). Also: WasmHyfaeEngine.shutdown() never closed
   the Dart-side controller — subscribers' stream-done futures never
   resolved. shutdown now closes it after the worker confirms
   (wasm_hyfae_engine.dart); _deliver's isClosed guard covers events
   racing the close.

7. **Go EnqueueRequest dropped silently on queue-full** — the 100-slot
   buffer full (or engine torn down) dropped the request with a log
   line while hy_send_json still returned 0 (success); the caller
   waited out a full timeout for a response that could never arrive.
   EnqueueRequest now returns bool (false = refused), and BOTH exports
   (cgo main.go and wasm main_js.go) translate it to a non-zero
   hy_send_json status. EngineHelper.sendRequest checks the send
   status and fails fast (StateError) instead of parking the caller —
   the abandoned wait future is `.ignore()`d so a later stream close
   cannot surface as an unhandled async error.
   Pinned by Go TestEnqueueRequestReportsRefusal (both refusal shapes +
   the healthy path) and Dart 'a refused send fails fast instead of
   waiting out the timeout' (StateError, not TimeoutException, even
   with a 30s window).

8. **swarmCommunity swallowed errors into empty** — the push-listener
   branch returned `[]` on an error event while the screen renders an
   error branch (swarmLoadError); now throws, matching
   swarmCachedMediaProvider's rule (swarm_provider.dart).

9. **community_note_provider unguarded state=** — surfaced by this
   batch's own repro: CommunityNotesController.refresh threw
   UnmountedRefException after dispose (the post-card autoDispose
   provider, screen popped mid-load). Same guard class as 3/4. The
   exception also poisoned pumpAndSettle for every post-card-rendering
   test — the first full-suite run failed 50 tests through it.

10. **FollowsController unguarded state=** — the same class, surfaced
    by the same repro run (network_provider.dart, the profile's
    follow.list). Guard added, generation-checked both legs.

11. **media_downloader had no timeout** — a hung HTTP GET parked the
    caller forever; 30s timeout with a null (honest-degrade) return.

12. **negotiation_status.dart dead model** — zero references anywhere.
    Deleted.

13. **backfill_status_provider snake_case keys** — the provider read
    camelCase keys (queryId, newItemsCount, hasMore) but v2's wantlist
    emitter used snake_case (query_id, new_items_count, has_more), so
    a markStarted row never matched its own push. Now dual-spelling
    reads with a doc citing the v2 emitter's wire shape.

14. **misdocumented event-pointer ownership** —
    hyfae_event_bridge.dart's comment claimed the CGo runtime owns the
    pointer; the Go side's own contract (Do NOT free here — Dart will
    call hy_free_string) says Dart owns it after the callback.
    Comment corrected.

## Refuted

- **retention storedPosts dead key** (finding 12 in the report): the
  reviewer claimed the Dart read a key the backend never emits and
  pointed at a `config.retainedPostCount`. Verified against the code:
  retention.go's GetResponse DOES emit top-level `storedPosts`
  (retention.go:130), Dart reads exactly that, and no
  `config.retainedPostCount` exists anywhere. The read is correct;
  the finding was wrong on both counts.

## Verified clean

- The bridge's send/shutdown/writeModel promise plumbing (each
  resolves its own reply by id — the same-ms collision class, already
  handled on the JS side with sendSeq).
- mock_hyfae_engine's ack-fallback contract (sendQuery rejects empty
  acks — ticket 35's shape, pinned by existing tests).

## Suites

Frontend: 330 tests green (327 + 3 new: refused-send, and the two
engine_helper contract tests from this batch's earlier work), analyze
at 9 infos (one under the 10-info baseline — finding 5's deletion
carried a dangling-doc-comment info). Backend: full Go tree green
serially (build + vet + go test -p 1, exit 0), wasm tier builds with
the nop2p tag, gofmt clean on every touched file.
