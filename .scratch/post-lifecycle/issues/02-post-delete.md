# 02: Post delete (NIP-09 kind:5)

Status: open

## What to build

`post.delete`: sign + publish a NIP-09 kind:5 deletion request for one
of the author's own posts, apply it locally (note row, edition edges,
held comment tree minus own comments), and ingest kind:5 events from
the network with an author-match guard. Frontend: an own-post options
sheet row with a confirm dialog.

Spec: `.scratch/post-lifecycle/spec.md` (D2–D4).

## Scope

### Backend

1. **The op** (`post.go`, mirror `handleRepost`'s registration shape in
   `Operations()`):
   - Request `{id}`; the note must be held and its author must be
     `p.self` (an author cannot delete someone else's post; a
     held-but-not-own id is an error, not a silent no-op).
   - Sign `nostr.KindDeletion` (5) with one `["e", targetID]` tag and
     publish via `p.publish` (the successful-but-unpublished pattern:
     local deletion proceeds even if publish fails, response carries
     `published bool` — same contract as create).
   - Apply locally: the same deletion body the ingest path uses
     (factor one `applyDeletion(ctx, noteID, authorPubkey)` helper
     called by both, so local and ingested deletions cannot drift).
2. **The deletion body** (`applyDeletion`):
   - `DeleteNote` (notes row; `note_tags`/`post_mentions`/
     `post_editions.original_id` rows cascade in SQL).
   - `DeletePostEditionsFor(noteID)` — the reverse-direction edition
     edges (query exists, generated, never called; wire it here).
   - Comment tree: `ListNoteTree(noteID)` walk, delete each held
     descendant EXCEPT comments authored by `p.self` (D3: the user's
     own words survive under someone else's — here their own — deleted
     root; orphaned comments are skipped by reads anyway).
   - Ratings on the post cascade with the note (D2.4 amended: the FK
     `ratings.post_id ... ON DELETE CASCADE` is standing documented
     design — retention's never-evict set exists because of it; the
     delete follows the schema, no FK changes). `note_tags`,
     `note_embeddings`, `tag_disputes` cascade too — all by design.
   - The `post_reposts` rows for the deleted post: cascade-or-keep
     decided by what the schema already does (a repost of a gone post
     is a counter over nothing; if no cascade exists, leave them —
     count queries join over held posts anyway). Record the choice.
3. **Ingest** (`Subscriptions()`): a `deletions` subscription,
   `Filter{Kinds: []int{nostr.KindDeletion}}`, handler mirrors
   rating's `ingestDeletion` shape:
   - For each e-tag: look up the held note; if held AND
     `note.Author == evt.PubKey` → `applyDeletion`. Not held → no-op
     (standing deletions are out of scope, spec D2.3). Held but
     different author → no-op (a stranger's kind:5 must not delete
     anyone's content here).
4. **Manifest**: regen `frontend/BACKEND_API.json`
   (`go run ./cmd/apidocgen -ops-out frontend/BACKEND_API.json`).

### Frontend

5. `BackendEndpoints.postDelete = 'delete'` + `moduleOps` entry
   (conformance test then passes against the regen'd manifest).
6. Options sheet row "Delete post" (own posts only, below Translate/
   Edit), icon `Icons.delete_outline`, destructive styling; confirm
   dialog ("this asks relays to forget the post and removes it here;
   ratings history is kept" — exact copy in l10n) — the block-tag
   destructive precedent gets a dialog.
7. Provider call + feed refresh after deletion (the same refresh the
   repost/rate actions already trigger).

## Acceptance

- `post.delete` on own held post: kind:5 published (one e-tag), note
  gone from `post.get`, comment descendants gone (own comments
  excepted), edition-group reverse edges gone
  (`post.editions` of a sibling no longer lists the deleted member),
  ratings rows for the post cascaded away (follows the FK).
- Delete on someone else's id → error; on unheld id → error.
- Ingested kind:5 from the post's author removes the held note; from
  any other pubkey does nothing; for an unheld id does nothing.
- Local deletion happens even when publish fails (response
  `published: false`, note still gone).
- Frontend: row only on own posts; confirm dialog; card disappears
  from the feed after deletion.

## Tests

- Go: op contract (own/unheld/foreign author), publish-shape (kind 5,
  e-tag), apply-local-when-publish-fails, ingest author-match, ingest
  unheld no-op, comment-tree totality with own-comment exception,
  edition-edge cleanup, ratings cascade.
- Dart: options sheet shows Delete only on own posts; confirm-then-
  provider-call; conformance test green post-manifest-regen.
