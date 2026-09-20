# 01: Repository — ListByAuthorAndTag + mention-edge storage

**What to build:** The storage layer for Shelf and Mention, as two
additions to the note repository:

1. `NoteRepository.ListByAuthorAndTag(ctx, author, tag string, kind int)`
   — symmetric with the existing `ListByTag` (same kind scoping, same
   ordering), backed by a new sqlc query joining `notes` and `note_tags`
   on both `author_pubkey` and `tag`. This is the storage behind
   `post.shelf`'s tag-filtered path; the untagged shelf path reuses the
   existing `ListByAuthor` (module-level kind filter, as `handleFeed`'s
   author branch already does).
2. Mention edges: a new `post_mentions` table
   (`mentioning_id TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
   mentioned_id TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
   PRIMARY KEY (mentioning_id, mentioned_id)`) storing the post-to-post
   reference, with a reverse index (the `mentioned_id` side of the PK
   serves it; an explicit `idx_post_mentions_mentioned` on
   `mentioned_id` keeps the backlinks lookup off a full scan). Repository
   interface: `SaveMention(ctx, mentioningID, mentionedID)` (insert-or-
   ignore — the same mention ingested twice collapses, matching Save's
   idempotence discipline) and `ListMentionsOf(ctx, postID)` (every post
   that mentions postID, most recent first, tags included — join back to
   `notes` so the backlinks panel renders real posts).

**Spec reference:** Implementation Decisions — "Backed by a new
`repository.NoteRepository.ListByAuthorAndTag` method, symmetric with the
existing `ListByTag`" and "A new repository method persists the mention
edge (mentioning post ID → mentioned post ID) with a reverse index for
the `mentions` operation's backlinks lookup."

**Verification:** repository-level tests matching the existing
conventions for `ListByTag` (see sql/notes_test.go): author+tag
intersection correctness, kind scoping, empty-result shape; SaveMention
idempotence, cascade delete of mention edges when a note is deleted,
ListMentionsOf ordering. Remember: query comments in
`queries/*.sql` must stay ASCII-only (sqlc lexer quirk).

**Status:** DONE

Implementation notes:
- `NoteRepository.ListByAuthorAndTag(ctx, author, tag, kind)` - new sqlc
  query `ListNotesByAuthorAndTag` (notes join note_tags with the author
  conjunct added, kind-scoped, newest-first), implemented on
  `sqlNoteRepo` with the same deliberate tag-attach N+1 as `ListByTag`.
- `post_mentions` table: PK `(mentioning_id, mentioned_id)`; `mentioned_id`
  REFERENCES notes ON DELETE CASCADE, but `mentioning_id` is deliberately
  NOT a foreign key - backfill can deliver a mention before the
  mentioning post itself, and such a row must stay in the table rather
  than being cascaded away (schema.sql comment records the rationale).
  Deviation from the ticket sketch (which had both sides FK+cascade):
  done on purpose, mirror of post_reposts / wiki_merge_responses.
- `idx_post_mentions_mentioned` reverse index as specified.
- `SaveMention` = insert-or-ignore (idempotent); `ListMentionsOf` returns
  fully-loaded notes (tags attached) dropping LEFT-JOIN misses until the
  mentioning note is ingested - the backlinks surface renders held notes
  only.
- New queries/mentions.sql carries the ASCII-only comment banner.
- Tests (6, sql/notes_test.go): intersection correctness incl. kind
  scoping, empty-result shape, idempotence, ordering+tags, invisible-
  until-ingested backfill case, cascade on mentioned-note delete.
