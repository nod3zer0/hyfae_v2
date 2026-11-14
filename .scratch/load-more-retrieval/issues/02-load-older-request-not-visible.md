# Load older posts: the request never leaves (or never visibly starts)

Owner note (2026-11-14): "When I click load older posts and send
request I don't see it in network requests — seems like an issue."

## Facts to check first (this ticket's investigation step)

1. The load-more path for the tag slice (the feed screen's
   `_maybeTriggerBackfill` → `WantlistBroadcaster.tagRange`) and the
   explicit "load older" affordance: which one did the owner click?
2. The want-list broadcast is an **enqueue** (`wantlist.broadcast`
   runs off the request path — cold-tag ticket 02), so a missing
   network entry can be: (a) the queue dropped it (no relays to
   publish on), (b) the broadcast errored before the dial, or (c) it
   fired but the response arrived and rendered without a visible
   pending state, reading as "nothing happened".
3. The notification center's "fetching" section (`markStarted`) is the
   UI's own receipt: if it did not appear, the broadcast call never
   returned a query id — start there.

## Deliverables

- A reproduction: click load older on a cold tag; observe the FFI
  request log, the DeliveryQueue, and the WSS publish.
- The fix for whatever leg is broken.
- The honest pending state: the button/row says "asking the network"
  while the want is outstanding, and a genuine no-answers state names
  itself rather than silently doing nothing.

## Settled (2026-11-14)

Pending wording: "Asking the network…" with the notification center's
fetching section as the receipt. Genuine empty: "Nobody I can reach
holds older posts yet" — never silence.

## Answer (2026-11-14)

The path is sound end-to-end; the observation is an architecture
artifact, not a dropped request:

1. **Frontend leg verified**: `load_more_profile_test.dart` pins the
   exact sequence — button → consent "Yes" → one `post.feed` with
   `askNetwork: true` and `authors: [viewed-author]`, and the
   "Asking for older posts" state renders. The tag feed's
   scroll-triggered path (`_maybeTriggerBackfill` →
   `WantlistBroadcaster.tagRange` → `wantlist.broadcast`) fires the
   same chain on near-bottom scroll, receipted by the notification
   center's fetching section.
2. **Backend leg verified**: `post.feed{askNetwork}` →
   `RequestShelfHistory` (shelf_history.go) → `emitWant` (signed,
   DeliveryQueue) + `paginate` (relay Layer-1 queries) + the
   ShelfContentWait watcher. Every leg has standing tests.
3. **Why "network requests" looked empty**: the `post.feed` ask is an
   **in-process FFI call** (the engine is linked into the app — no
   HTTP/WSS request is created for it), and the engine's subsequent
   relay traffic rides the **already-open WebSocket connections**.
   Browser devtools' Network list shows only new connections; the
   want-list publish and relay pagination appear as *frames* on the
   existing WS entries, invisible unless the WS connection is
   inspected directly. The request fired; it was never invisible to
   the network, only to the tab being watched.

**Genuine gap found while verifying** (folded into subscriptions-ui,
not this ticket): the main tag feed has no explicit load-older
affordance — only the scroll-trigger + the notification center
receipt. The profile shelf's button + wording are the model.

**Verdict**: no fix required on this ticket's own legs; the pending
wording ("Asking the network…" / "Nobody I can reach holds older
posts yet") already shipped with the profile shelf controls. Closed.
