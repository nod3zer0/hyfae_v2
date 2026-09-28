# 05 — follow timeout, follow button on profile, and three wire-shape reports

## User reports (live test, 2026-09-29)

1. "when I copy anyones npub e.g. npub17wpn... and try to click follow it
   just timeouts."
2. "Also there should be button directly at user profile for following
   users."
3. (mid-ticket) "it seems that it follows me, or the button leads to me?
   Not sure what exactly happens but after restart there is some long
   string as my follows and when I click it its me"
4. (mid-ticket) "view raw event is also broken"
5. (mid-ticket) "and when I click comment on something it does not load
   name and profile picture and original text."

## Diagnosis

Five distinct root causes, three of them compounding into report 3.

### 1. follow.add timeout — the listener fan-out ran on the request goroutine

`handleAdd` had already moved the kind-3 publish off the request path
(ui-crash-fixes 01, publishEditionAsync). But `fireFollowsChanged` ran
its listeners **synchronously** on the request goroutine, and the
composition root registers three listeners: `replanNetPump` (drains the
old pump then `conn.Subscribe`, which **dials every endpoint serially** —
10s WSS timeouts x 3 bootstrap seeds x 3 subs on this host),
`runRetentionPass` (a full retention op), and `clearDiscoveryFor` (a
store walk). Tens of seconds on a relay-restricted host, vs the
frontend's 4s EngineHelper timeout: the local commit landed in
milliseconds, the UI still reported failure.

### 2. follow-self — the profile screen copied the LOCAL identity's key onto other users' profiles

The pubkey card in `_PostsTab` read `identityState` (the local
identity's nostrNpub) **unconditionally** — on someone else's profile
too. The user's actual flow: open someone's profile, copy "their" npub
from that card, paste it into the follow modal — following *yourself*.
The commit landed (see 1), the UI said timeout, and after restart the
follows list rendered the user's own hex pubkey as a "long string"
whose tap opened... the same wrong-key profile. One card, three
reports' worth of confusion.

### 3. "view raw event is also broken"

`post.get` returns `{"post": {<PostWithEngagement>}}` — the note is at
`payload['post']['note']`. `PostDebugScreen` read `payload['note']`,
unwrapped nothing, and rendered "(no raw event stored for this note)"
for every post in the app.

### 4. comment view missing name/picture/original text — the same wire-shape bug plus no kind-0 enrichment

`PostSerializer.noteFromWire` also unwrapped only `'note'`, so the post
screen's **root post** (the post.get shape) deserialized from an empty
object — no content, no author, nothing. And `comment.list` returned
bare notes with no kind-0 fill (the post module's attachEngagement
enrichment has no comment-side twin).

## Fixes

### Backend

- `follow.fireFollowsChanged` now runs its listeners on their own
  goroutine — the enqueue-not-send rule applied to the listener
  fan-out, with the reasoning recorded on the function. The graph is
  committed before the fire (a listener reads post-commit state
  whichever goroutine wins), and the composition root's own locks
  serialize the replans.
- `follow.handleAdd` refuses `target == f.self` with "cannot follow
  yourself" — the backend backstop for any client that still sends it
  (the frontend half of the bug is fixed separately; the guard's
  doc comment cites the report).
- `relay.handleAdd` fires `firePinsChanged` asynchronously too — the
  same synchronous-replan timeout shape on relay.add, and set_enabled
  already documented the async-fire precedent (remove stays
  synchronous: its SubCount disconnect decision depends on the replan
  having completed).
- `comment.handleList` enriches each comment's author
  Name/AvatarURL from the nodes table — the post module's own
  per-author memo idiom (one nodes.Get per distinct commenter,
  missing row = bare pubkey, never a failed thread).

### Frontend

- `PostSerializer.noteFromWire`/`fromJson` unwrap every wire spelling:
  `post.note` (post.get), `note` (post.feed rows), bare (comment.list) —
  and the engagement fields read from the post.get wrapper's level.
- `PostDebugScreen` reads `payload['post']`.
- The profile screen's pubkey card renders the **viewed author's** key
  (npub-encoded from authorPubkey) when viewing someone else; the
  local identity's stored npub for self.
- `_FollowAuthorButton` on the profile screen when `viewingOther`:
  Follow/Unfollow from the current follows state, wired to
  follow.add/remove, invalidating followsProvider.
- The follows list rows render the stored kind-0 name (or short npub)
  and avatar instead of raw hex monospace.
- The post screen backfills kind-0s for the thread's authors (the feed
  provider's own idiom) and re-fetches the thread afterwards.

## Tests

- Backend: `TestFollow_AddRefusesSelf` (refusal + no state behind it),
  `TestFollow_AddReturnsBeforeSlowListener` (add returns while a
  blocking listener has not started; commit already visible — the
  engine gets a pre-made module instance so the test can register on
  it), `TestComment_ListCarriesAuthorNameAndAvatar` (named commenter
  vs anonymous in one thread; carol joins before the root is published
  so her store ingests it over the FakeNetwork).
- Frontend: `profile_serializer_test.dart` gains the post.get
  double-wrap shape and the bare comment.list note;
  `profile_follow_button_test.dart` (new) pumps the real
  ProfileScreen over a MockHyfaeEngine and pins Follow -> follow.add /
  already-followed -> Unfollow -> follow.remove.

Full backend suite green (including swarm this run), 148 frontend
tests green, analyze clean (10 pre-existing infos), API docs
regenerated (no diff — the enrichment rides existing wire fields),
libhyfae.so rebuilt.

## Open question (not blocking)

The old `relay.handleAdd` synchronous fire meant the pump replan was
already complete when the ack returned. Now a relay pinned mid-session
joins the pump asynchronously — `TestPinnedRelayJoinsPumpWithoutRestart`
already polls for the dial rather than assuming it, so it still pins
the behavior, but the window between "relay added" and "relay carrying
subscriptions" is now visible to a user who posts to a pinned relay
within milliseconds of pinning it. The same window already existed for
set_enabled's async fire; noted here so the asymmetry (add async,
remove synchronous) is a known, documented choice rather than an
accident.
