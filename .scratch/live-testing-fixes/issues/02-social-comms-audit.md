# 02 - Social/comms module audit: comment-notification dead tap, DM day-zero entry, dead controls

Status: done (2026-10-11)

The social/comms leg of the standing audit ask ("try testing other
defined aspects of app if they actually work and then fix it").
An audit agent traced every module screen -> provider -> backend op
-> FFI registration; every file/line claim it made was re-verified
before acting on it.

## Fixed

### 1. Comment-notification tap-through was dead (BROKEN)

Tapping a "comment on your post" row did nothing: the notification
center's `_targetPostId` read `payload['postId']`, but the comment
module emits `commentId`/`rootId` — the commented-on post is the
*rootId*. The InkWell rendered with a null onTap: a tappable-looking
row that silently does nothing. (Mentions and ratings do use
`postId`, so only comments were affected.)

Fix: `post.commented` now reads `rootId`; the other two keep
`postId` (each emitter's own key, documented at the reader).
Pinned by `notification_center_tap_test.dart` — the tap opens
TwitterPostScreen with the ROOT id; verified failing against the
old reader before restoring the fix.

### 2. `merge.handled` was unreachable, and the live type rendered under its label (DEAD + wrong copy)

`merge.handled` had no emitter anywhere in the backend; the wiki's
real notification is `merge.request.received` (wiki.go:1462), which
shared the dead branch's label "wiki merge handled". Fix: the dead
branch removed; `merge.request.received` gets its own string,
`notificationsWikiMergeRequest` ("wiki merge request" / "wiki
žádost o sloučení"), EN+CS with @ metadata.

### 3. Bazaar Follow button was an inert control (DEAD)

The bazaar is a documented demo (modularity showcase, fixed
two-item catalogue — bazaar.go's own header), but its listing cards
carried a Follow button with `onPressed: () {}` — an unmarked dead
control. Fix: the button removed (the owner line stays). The FAB's
honest "listing tool unavailable" snackbar remains the demo's one
explicit affordance.

### 4. DM had no day-zero entry point (BROKEN — feature unreachable)

DmChatScreen was reachable only from the conversation list, which
only ever shows threads that already exist — a user with no
conversations could never start one, and the empty state's own
copy said "Start one from a profile or a friend request": a
promise nothing kept. Fix: a chat action (chat_bubble_outline,
tooltip "Message") in the AppBar of another user's profile opens
DmChatScreen for that author. Pinned by
`profile_dm_entry_test.dart` (entry opens the thread; own profile
has no entry — the op is peer-scoped).

## Verified OK (no action)

- Friendship request/accept/reject — wire keys match, errors
  surface, 8 tests.
- DM send/history/conversations once a thread exists — 4 tests.
- Notification list/markRead/raise — 4 tests.
- Community notes — ops and keys match; the list's catch-to-empty
  is the author's-own-card degrade rule, deliberate.

## Not fixed (recorded, judged below the bar)

- Community-note list errors degrade to empty with no signal
  (deliberate degrade rule; notes are an annotation layer).
- relayListProvider can show stale connected-dots until a relay
  mutation or restart (self-heals; no invalidation hook exists).
- `friendship.get` exists on the backend but not the frontend
  manifest — dead backend op, no user impact.

## Comments
