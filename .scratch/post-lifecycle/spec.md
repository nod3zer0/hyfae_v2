# Post lifecycle: edit-as-new-edition and NIP-09 delete

Status: **spec drafted, awaiting nothing — decided with the user (2026-11-28
session): backlog items 2+3 were greenlit for autonomous implementation.**

Backlog item 2 from the feature-gap discussion
(`.scratch/feature-gap-analysis/discussion.md`, posting table: "Edit post /
delete post"). The gap analysis's own verdict frame: immutability is what
makes rating/compass data trustworthy (a rating always refers to the same
bytes), **but** language editions are the sanctioned versioning mechanism,
and Nostr itself has kind:5 deletions — "a delete-that-asks-relays could
exist without breaking the model; worth discussing". This spec is that
discussion's resolution.

## Problem

1. **A typo or a changed mind has no sanctioned repair.** Posts are
   immutable by design — but the author CAN already publish a second
   language edition of their own post ("Translate this" in the options
   sheet, `TwitterComposeScreen(translateOf:)`). The same mechanism is a
   correction: publish an edited copy, linked into the same edition
   group. What is missing is the UX entry point and the semantics of
   "the corrected one wins".
2. **A post cannot be withdrawn at all.** No module op publishes a
   NIP-09 kind:5 deletion request; no ingest path applies one to held
   notes (the rating module retracts its own *derived* rows on kind:5
   — `endorsements.go` `ingestDeletion` — but nothing deletes the note
   itself). The repository layer can already delete a note row
   (`Notes().Delete`, `DeleteNote` SQL), and `retention` evicts with it
   — but there is no author-initiated delete op.

## Ground truth (verified in tree, this session)

- Editions: an ordinary `kind:1` note carrying
  `["e", "<original-id>", "", "i18n"]` (`network.IsEditionTag`,
  `lang.go:121`; marker at index 2 or 3). `post.create` accepts
  `translateOf` (`post.go:629` `resolveEdition`), links both directions
  on held notes; `post.editions` reads the group with a bounded network
  widening pass; feeds stamp `editionRoot` per row
  (`attachEngagement`'s rootMemo). The card renders the group with the
  language-chip switcher (`twitter_post_card.dart`), the composer
  authors multi-edition groups in one sitting (i18n ticket 10).
- Deletion wire: `nostr.KindDeletion = 5` (go-nostr v0.52.3 `kinds.go:9`).
  A kind:5 event carries `["e", target-id]` tags (and optionally `["a",
  address]`); relays and peers are *asked* to forget. The rating module
  already subscribes to kind:5 (`endorsements.go:79`) — an op that
  publishes a kind:5 reuses an established subscription shape.
- Storage: `sqlNoteRepo.Delete` (`sql/notes.go:126`) removes the note
  row; `note_tags`/`post_mentions`/`post_editions.original_id` cascade
  in SQL, but `post_editions.edition_id` has NO FK by design
  (schema.sql:135-146 — "an edge whose source note this node no longer
  holds must survive") — so `DeletePostEditionsFor` (editions.sql:34,
  generated, **currently never called**) exists precisely for "the
  edition note itself is being deleted" and needs wiring into the
  delete path.
- The lvp ticket 18 note "`DeleteRepost` SQL seam exists and is
  implemented" is **stale**: no `DeleteRepost` exists anywhere in the
  tree (verified by grep this session). Unrepost remains unbuilt; it is
  out of scope here too (a kind:5 naming a kind:6 id is already handled
  by rating's `ingestDeletion` for derived rows; deleting the
  `post_reposts` row would be a separate small ticket if ever asked).
- Frontend contract: every op string lives in
  `frontend/lib/src/core/contracts/backend_endpoints.dart`
  (`moduleOps` is checked against `frontend/BACKEND_API.json` by
  `backend_contract_conformance_test.dart`; the manifest is generated
  by `go run ./cmd/apidocgen -ops-out frontend/BACKEND_API.json` from
  `backend/`).
- UI entry: the post options sheet (`_showPostOptionsSheet`,
  twitter_post_card.dart:1044) already branches on `isOwn` (translate is
  own-only today); delete joins that sheet, own-only, with a confirm
  dialog (the block-tag destructive-action precedent).

## Design decisions

### D1 — "Edit" IS "publish an edition", no new wire shape

An edit is a new `kind:1` note linked into the target's edition group.
Reuse `post.create` with `translateOf` unchanged — no new op, no new
kind, no ADR 0023 row. What changes is entry-point UX and one
honesty-critical rendering rule:

- **Entry point:** the options sheet gains "Edit" (own posts only).
  It opens the composer prefilled with the displayed edition's text,
  tags, and media, **same language** as the source (unlike
  "Translate", which forces the other language — `nextComposerLanguage`).
  A same-language edition is today deliberately suppressed as "noise"
  (composer doc-comment); an edit is the one sanctioned same-language
  sibling, so the edit path must bypass the translate-prefill's
  language flip while the translate path keeps it.
- **Which edition the reader sees (the correction rule):** the group's
  display pick (`pickDisplayEdition`, edition_display.dart) currently
  prefers the viewer's locale, else the **earliest** member. With
  same-language correction editions in play, earliest-wins would show
  the original typo forever. The rule becomes: among members matching
  the viewer's locale rung (or the whole group when no locale rung
  hits), the **newest** member wins — the author's latest correction of
  the language the reader reads. The engagement counters stay
  group-summed (already the case), so an edit does not reset the
  post's ratings/reposts/replies: the thought's history stays attached,
  which is the whole point of edit-as-edition vs delete-and-repost.
- **Traceability:** the editor prefill includes nothing special on the
  wire (an edit is indistinguishable from a same-language translation to
  a stock client — acceptable; a future "edit summary" marker can ride
  in content front-matter if ever asked). The card shows no "edited"
  badge in v1 — the switcher already exposes the group; an "edited"
  marker would require a new tag and is deliberately not invented.

### D2 — Delete is a NIP-09 kind:5 request, applied locally on ingest

`post.delete` op (name mirrors the wire ask):

1. Signs and publishes a `kind:5` event whose e-tags name the target
   post id (NIP-09 shape; no `a`-tag needed — posts are not
   addressable kinds).
2. Applies it to this node immediately: delete the note row (and its
   cascades), plus `DeletePostEditionsFor(noteID)` for the
   edition-direction edges (the query exists for exactly this), plus
   the comment-tree question below (D3).
3. Ingest: a new `deletions` subscription (kind:5, mirroring rating's
   `endorsements.go` shape) applies a deletion only when the event's
   **author matches the target note's author** (a NIP-09 deletion is
   signed by the deleter; honoring cross-author deletions would let
   anyone delete anyone's posts locally — the rating module's
   `ingestDeletion` checks `derived.RaterPubkey != evt.PubKey` for
   exactly this reason). Ingest of a deletion for an unheld note is a
   no-op (it may arrive before the note during backfill — standing
   deletions would require a tombstone table; v1 records this as a
   known limitation, same as NIP-09's own best-effort nature).
4. **Ratings cascade with the delete** (amended from the first draft,
   which said "ratings survive"): `ratings.post_id REFERENCES notes(id)
   ON DELETE CASCADE` (schema.sql:97) is standing, documented design —
   the retention module's never-evict set exists partly BECAUSE this
   cascade would silently drop rating rows on eviction
   (retention.go `protected`). Changing the FK (SQLite table rebuild
   on live databases) to preserve rating history for deleted posts is
   not worth it: a rating of a post this node no longer holds is an
   audit row about absent bytes, and every other note-deletion path
   (block-tag purge, retention eviction) already cascades it. The
   delete op follows the schema; no FK changes. Same for
   `note_tags`, `note_embeddings`, `tag_disputes`,
   `post_mentions`, and `post_editions.original_id` — all cascade.
5. **Edition groups:** deleting one member of an edition group deletes
   only that member (the group read re-derives over held notes;
   `DeletePostEditionsFor` keeps the reverse edges coherent). Deleting
   the original leaves the translations as ordinary unlinked posts —
   honest per NIP-09's best-effort nature; v1 does not cascade-delete
   the group.

### D3 — The comment tree under a deleted post

Deleting a post deletes its **held comment tree** (the same totality
rule `BlockTag` uses: comments hang off the note; an orphaned tree is
noise). The `ListNoteTree` recursive walk (`blocked_tags.go` purge)
is the pattern. Exception (mirror `BlockTag`): comments authored by
this device's own identity survive — the user's own words are theirs
even under someone else's deleted root (and the thread reads skip
orphans anyway).

### D4 — Own-post delete vs blocked-tag purge

The blocked-tag purge's own-content exception ("never delete the
user's own posts") exists so a *tag verdict* cannot destroy the user's
words. `post.delete` is the user explicitly asking to destroy their
own post — the exception must not block it. No reuse of `PurgeBlockedTag`;
the delete op walks only the one note's tree, not every tagged note.

## Tickets

- `issues/01-edit-as-new-edition.md` — the "Edit" entry point, composer
  same-language prefill, and the newest-wins correction rule in
  `pickDisplayEdition` (+ its tests).
- `issues/02-post-delete.md` — `post.delete` op, the deletions
  subscription with author-match ingest, `DeletePostEditionsFor`
  wiring, comment-tree totality, frontend sheet entry + confirm,
  `BackendEndpoints` constant + manifest regen, tests both sides.

## Out of scope

- Unrepost (no `DeleteRepost` seam exists despite ticket 18's stale
  claim; a kind:5 naming a repost event id already retracts the
  derived rating row via rating's ingest).
- "Edited" badges, edit summaries, front-matter markers.
- Standing deletions for never-held notes (a tombstone table — the
  kind:5 arrives, the note is not held, the deletion is forgotten;
  re-fetching the note via `post.fetchById` would resurrect it, which
  is NIP-09-honest).
- Group-cascade delete (delete original ⇒ delete translations).
- Wiki revision deletion (immutable by ADR 0016 — not a gap).
- Backlog item 3 (block tiers + report-profile) — separate spec.

## Open questions recorded, decided by default

- **Edit prefill reuses the composer's multi-tab machinery?** No — a
  single-tab prefill (like translate) is v1; editing into a new
  language simultaneously is "edit then translate", two taps.
- **Does an edit notify the original's engagers?** No — no wire
  surface distinguishes an edition publish from any other; adding one
  invents a marker (rejected in D1).
