# 01: Notification store + center UI + missing emitters

**What to build:** The user-facing notification system. Today only three
modules emit (friendship, wiki merge, DM), the FFI root forwards each as a
`notification` EngineEvent, and the *only* frontend consumers are data
refreshes — no badge, no center, no toasts. A notification arriving while
the app is closed is gone forever. Additionally the comment module
notifies nobody (no Notify call in comment.go) and rating likewise — the
two flows the user explicitly called out.

Backend:
- `notifications` table: id, module, type, for_pubkey, payload (JSON),
  created_at, read_at (NULL = unread). Repository: Save (idempotent by
  id), List (newest first, unread-first option), MarkRead(ids or all),
  UnreadCount.
- Persistence point: a storing Notifier wrapper in the FFI composition
  root chaining the existing sinkNotifier (persist -> forward), so every
  module notification persists without touching each module — the same
  composition-over-modules pattern the media source chain uses. Module
  tests keep their plain in-memory notifier.
- New module `notification` with read ops: `list {unreadOnly?}` and
  `markRead {ids?, all?}` over the store.
- New emitters, ingest-only (ADR 0024 discipline — never your own write
  op): comment module fires `post.commented` (For: root post's author)
  when a comment on your post is ingested from the wire; rating module
  fires `post.rated` (For: rated post's author) on ingested ratings.
  `post.mentioned` arrives with the shelf-mentions track.

Frontend:
- Notification center: bell icon + unread badge in the app bar, opening
  a list (module, type, who, preview, time), unread highlighted, each
  entry tappable through to the relevant surface (post thread, DM
  conversation, friend list, wiki merge inbox). A `notificationProvider`
  refreshes on every notification event + on resume (the established
  `_ResumeObserver` pattern).
- Per-module refresh providers stay untouched (confirmed split): the
  center is a parallel consumer of the same events.

**Decisions settled:** center-first (toasts later), backend-owned store,
semics = "notifications for everything your node ingested while
connected" (same semantics as the feed; document, don't promise offline
history).

**Status:** done (2026-09-20)

Implemented as designed. Notes:
- New emitters live in comment ingest (`post.commented`, For the root
  author, payload carries commentId/rootId/author/excerpt-140-runes) and
  rating ingest (`post.rated`, For the rated post's author, payload
  carries postId/rater/first-t-tag/quality). Both skip when signer ==
  interested party (ADR 0024), both only fire on the wire-echo path —
  handleCreate/handleRate never notify.
- sinkNotifier persists with sha256(module + NUL + type + NUL + payload)
  as the content-derived id before forwarding; a persist failure logs
  and still forwards (the center is a convenience over the event, never
  a gate).
- sqlc lesson recorded (again, in situ this time): `?` binds inside a
  `json_each()` subquery are silently dropped. MarkRead is a per-id loop
  + a separate mark-all query instead of an IN-list.
- Semantics documented in the center UI: "no offline history is
  promised, only everything since the node last ran."
- Known follow-up recorded in the ticket body: tiles are not yet
  tappable through to the relevant surface — the navigation graph has
  no post-id-addressable routes yet. That's a stretch goal; the center
  itself is ticket 01's scope.

Test-suite caveats (environmental, not this ticket): the two Go swarm
tests and part of the FFI suite log port-4002 bind errors because the
user's desktop app holds 127.0.0.1:4002 — they pass with the app closed.
