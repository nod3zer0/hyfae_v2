# Discovery-held posts rejected by moderation/rating ops ("post does not exist")

Status: resolved
Type: task
Reported: 2026-12-05, live run (owner) — "this is a repeated issue through the whole codebase, research thoroughly"

## Report

Acting on a Discovery post (add content warning, possibly also rate/flag)
fails with "the post id does not exist".

## Root cause traced (2026-12-05)

Discovery ring rows live in the notes table with `discovered = 1`
(`SaveDiscoveryNote`, notes.sql:339 — an upsert that forces
`discovered = 1`). Two classes of reader then treat the row as absent:

1. **`rootExists` in moderation** (`moderation.go:856`) and
   **`handleRate` in rating** (`rating.go:1223`) both call
   `notes.Get(postID)`. Get does NOT filter on discovered, so a row the
   ring currently holds IS found here. But the ring trims aggressively:
   `TrimDiscoveryRing(keep = discoveryRingSize ~150)` runs after EVERY
   ingest (`engine.go:2087`), plus the per-author cap
   (`SaveDiscoveryNote` skips at `discoveryAuthorRingCap`). A discovery
   card the user scrolled past can be DELETED from notes between seeing
   it and acting on it — then Get returns ErrNotFound and the op fails
   "look up post ...: not found". The frontend shows this as "post does
   not exist".

2. **Post-pump transient cache.** The post screen already knows the
   deeper version of this bug (`post_screen.dart:415` — "a note the
   standing pump cached is visible in the feed but not durably held, so
   post.get misses it") and rescues via `fetchById` once. The moderation
   and rating modules have NO such rescue: they sign the label/rating
   against an id that is neither in notes nor in the retention
   controller's transient map — and unlike post.get, they have no
   `TransientNote` fallback (`handleFetchById` checks it;
   `rootExists`/`handleRate` do not).

So the durable fix is not per-op patches; it is one of:

- **(a) Pin-then-act:** before flagging/rating a discovery-sourced post,
  the frontend calls `post.fetchById` (which stores the note past the
  gate via SaveIgnoringBlock), then runs the op. The rescue already
  exists and is once-per-id; reuse it from the report sheet and rating
  paths whenever the subject post came from the discovery slice (or
  unconditionally — fetchById returns instantly when the note IS held).
- **(b) Stop trimming under active use:** a discovered row that has
  earned any engagement (rating, label, reply, pin) should be promoted
  out of the ring's trimmable set (or the trim skip engaged rows), so
  acting on a post you saw is stable.
- (a) is the small mechanical fix; (b) is the correctness fix that makes
  ANY viewer-side action on sampled content durable. Do (a) now; file (b)
  as follow-up if (a) leaves UX holes.

## Related history

- `post_screen.dart:415` comment — the discovery half of the dead-reference
  rescue (user report: commenting on a stranger's post failed the same way).
- `.scratch/implicit-endorsement/issues/05-discovery-feed.md` — the ring design.
- `SaveDiscoveryNote` per-author cap + per-ingest trim — the eviction sources.

## Affected surfaces

- moderation.flag / flagPerson (evidence), moderation.flag on discovery posts
- rating.rate (the compass on a discovery card)
- post.repost (boost on a discovery post — handleRepost also `notes.Get`s)
- post.fetchById rescue — exists, once-per-id, NOT wired into the above

## Comments

## Answer (2026-12-05)

Fix (a) implemented: `ensurePostHeld(engine, postId)`
(shared/services/post_pin_service.dart) — one fetchById preflight,
best-effort (a failed pin never gates the act), wired into the three
acting surfaces:
- rating.rate (RatingService.rate pins before the op — covers compass
  on any card),
- moderation.flag submits (the sheet pins when the post target is
  checked),
- post.repost (the mixin pins before the boost op).
The mock answers post.fetchById with `found:false` by default so tests
stay honest; tests that need a found note can their own can the key.
post_pin_service_test.dart pins order (pin → rate) and the
failed-pin-does-not-block contract.

Fix (b) — promoting engaged rows out of the trim set — stays open as
the correctness follow-up if the pin leaves UX holes: the ring's trim
still deletes rows the viewer rated long ago.

