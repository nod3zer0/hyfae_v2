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
