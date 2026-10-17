# 02: Post delete (NIP-09 kind:5)

Status: resolved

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

## Comments (resolution)

Implemented on jj change synnsrox. Deviations and judgement calls,
with reasons:

- **No `applyDeletion` helper.** The ticket asked for one shared body
  called by both the op and the ingest handler. In practice the two
  call sites have different preconditions (the op looks the note up
  first to check authorship and errors loudly on foreign/unheld ids;
  the ingest handler must continue, not error, on exactly those same
  cases), so the shared body is the repository's
  `NoteRepository.DeleteForAuthor(ctx, id, ownPubkey)` — one SQL
  transaction (tree walk + per-note edition-edge cleanup + delete)
  both paths call. The drift the ticket guarded against is still
  guarded: there is exactly one deletion body, in the repository.
- **`post_reposts` choice: leave them.** No FK cascade exists on
  `post_reposts`; the rows stay (a counter over nothing, and count
  queries join over held posts anyway — the ticket's own fallback
  option).
- **Confirm-dialog copy drops the ticket's "ratings history is kept"
  clause.** The ticket's sketch predated the D2.4 amendment (ratings
  CASCADE with the delete, schema.sql:97); saying "kept" in the dialog
  would be false. The copy says what actually happens: the post and
  its held comments go, relays are asked to forget. Ratings are simply
  not mentioned.
- **Ingest tree-exception key: `p.self` (caught in review).** The first
  implementation passed `evt.PubKey` — the remote deleter — inverting
  spec D3 on the ingest side (the deleter's comments survived while
  the local user's died). The op path never sees the difference (there
  the deleter IS the local user), which is why only the review caught
  it; the ingest test now pins the local user's own comment surviving
  under a stranger's deleted root.
- **Frontend hosts wire `onDeleted`**: All feed refreshes its
  provider (the deletePost call already optimistically drops the post
  from the All feed's state), the thread screen pops when the ROOT is
  deleted and re-fetches when a REPLY is deleted, the profile shelf
  passes nothing (next natural re-fetch covers it — the card's
  doc-comment records this).
- **Standards-review judgement calls kept as-is (with reasons).**
  (1) No `applyDeletion` helper in post.go: the shared body is the
  repository's DeleteForAuthor; the author-match precondition lives at
  the two call sites because their failure modes differ (op errors,
  ingest continues) — a future third caller must know the rule, which
  this ticket records. (2) deletePost copies createPost's
  request-correlation shape rather than extracting a shared
  send-and-await helper — the copy is deliberate scope containment;
  extracting a helper shared with create would ripple create's 'ack'
  contract into a bool-returning call site (the exact premature-true
  hazard deletePost avoids by NOT matching ack). (3) The card's
  _confirmDeletePost reaches twitterFeedProvider directly instead of
  taking the delete call as a parameter like onDeleted: today the All
  feed's controller is the only engine-call path (the optimistic drop
  only applies there); making the card host-neutral would need the
  delete surfaced through every host's provider first — worth doing
  when a non-All host wants its own optimistic removal. (4) The feed
  screen's onDeleted refresh after deletePost's own _requestInitialFeed
  is one redundant round trip; kept because onDeleted is the host's
  generic hook (the thread screen pops, the reply path re-fetches) and
  special-casing the All feed host would couple the card to the
  provider families. (5) The large reformat churn in
  twitter_feed_screen/twitter_post_screen is dart format's doing on
  files the onDeleted wiring touched.
- **Manifest regen gotcha found**: `apidocgen` with only `-ops-out`
  silently writes nothing — `main.go` returns early when `-out` is
  empty, before the ops-out write. Worked around by passing
  `-out` to a temp file. The tool bug itself is out of scope here;
  worth its own tiny ticket later.

Tests: 4 Go (op contract incl. foreign/unheld rejection,
publish-shape via RecordingNet, tree totality + own-comment
exception + edition-edge cleanup in one scenario test,
apply-local-when-publish-fails, ingest author-match/unheld/stranger
no-ops) and 3 Dart (own-post-only row, confirm-then-send + onDeleted
+ payload id, engine-rejection snackbar). The ratings-cascade
acceptance point is covered by the FK itself (schema.sql:97) plus the
repository sql suite, not re-pinned in the post suite. The harness's
`newUser` widened from `*FakeNetwork` to a `testNet` interface so
`RecordingNet` fits without unwrapping (moderation_test.go's own
pattern). Full backend tree green, 367 frontend tests green (+3),
analyze at the 8-info baseline.

**Ticket close-out addendum (session of 2026-02-14)**: the
manifest-regen gotcha above is fixed — `apidocgen` no longer returns
early on a manifest-only invocation; `-ops-out` now writes whenever
its flag names a path, independent of `-out`. The temp-file
workaround recorded above is retired. Fix landed as its own review-
polish jj change on top of the block-and-report feature stack.
