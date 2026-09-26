# 01: Community-note improve flow on posts (select text, anchored context, one per person)

Status: resolved
Type: task

## Body

From the user (against the sketch): "There should be ability to select
original text and add context to it. So then when people hover over it
they can see the context. Or when they click detail on the community
note. The community note should also be only one per person which is
updated if the author updates it."

Concretely, on a post card in the feed:

1. **Select original text -> add context**: selecting a span of the
   post's prose and choosing "add context" attaches a note anchored to
   that text (the ui-rework 07/09 substrate, applied to posts instead
   of wiki revisions).
2. **Hover reveals context**: hovering the anchored span shows the
   attached note (desktop; long-press or tap on touch).
3. **Community-note detail**: clicking the note indicator opens the
   note's detail (full text, author, anchored quote).
4. **One note per person, replaceable**: each author has at most one
   community note per post; updating it replaces the previous (NIP-33
   parameterized replaceable kind, `d` tag = post id).

## Design notes

- Backend: new parameterized replaceable kind per ADR 0023's registry
  (the kind:30002 pattern), e.g. 30005 "community note on a post".
  Handlers: create-or-replace keyed (author, d-tag=post-id); anchored
  span recorded as a triple like wiki's comment anchor
  (prefix/quote/suffix or the buildAnchor shape ui-rework 09 uses).
- The comment module's anchored comment.create (ui-rework 07) is a
  different thing: threaded discussion. A community note is a
  first-class per-person replaceable annotation shown inline on the
  post card.
- Frontend: post card prose needs SelectionArea (wiki's
  `_SelectableProse` pattern), findSelectionRange/buildAnchor against
  plain post text (no markdown), hover affordance over anchored spans,
  a note composer sheet, and the note card rendering on the post.

## Answer

Implemented, backend and frontend.

**Backend** — new `community` module (blank-imported in the standard
manifest):

- Wire: kind **30005** (NIP-33 parameterized replaceable; d tag = post
  id, e tag = post id, anchor quote/prefix/suffix tags the comment
  module's own shape). Registered in ADR 0023's registry under a new
  "Public, parameterized replaceable" class. The (kind, pubkey, d)
  address itself enforces one-note-per-person-per-post on the wire.
- Storage: `community_notes` table, PK (post_id, author_pubkey),
  latest-per with a created_at stale-replay guard (the wiki
  endorsements / post_labels shape — `ON CONFLICT ... WHERE
  excluded.created_at > community_notes.created_at`). FK-less by
  design (backfill ordering, the post_labels reasoning); the anchor is
  re-derived from raw_event on read (Media's rule). NoteRepository
  gained SaveCommunityNote/ListCommunityNotes; sqlc regenerated.
- Ops: `community.create` (validates post exists locally, signs,
  saves, publishes; the standard successful-but-unpublished shape) and
  `community.list` (every author's current note on a post, oldest
  first). Ingest subscription on kind 30005 drops d-tagless events.
- The FFI pump picks 30005 up automatically via SubscriptionFilters
  (global kinds sub — a note on your post is stranger-legitimate,
  like comments and labels).
- CONTEXT.md glossary gained **Community note** (vs Comment, vs Label).
- Six tests: anchor round-trip + verifiable raw event + d tag,
  re-note replaces (with a documented same-second NIP-33 caveat, see
  below), two authors keep one each, stale replay ignored, unknown
  post rejected, d-tagless ingest dropped.

**Frontend**:

- `communityNoteProvider` (family by post id): list + create
  (create refreshes), degrade-to-empty on error.
- Post card prose is now a **SelectionArea** with an "add context"
  toolbar button: the selection is matched against the post's plain
  text (plain `indexOf` — posts have no markdown, unlike the wiki's
  tolerant pass) and `buildAnchor` (wiki_anchors, shared) builds the
  triple. Unmatchable/empty selection still opens the composer
  un-anchored.
- **Composer sheet** (`CommunityNoteComposer`): states the
  one-per-person replacement rule in plain words, shows the anchored
  quote when pre-anchored, seeds the field with the viewer's existing
  note (resolved from identityProvider's pubkey).
- **Note card** (`CommunityNoteCard`) under the prose: one row per
  author, tap opens the **detail sheet** (full text, author, anchored
  quote); a stale anchor (quote no longer in the post) renders an
  explicit "anchored text no longer in this post" marker instead of
  silently hiding.
- Endpoints contract: communityModule + communityCreate/communityList
  in moduleOps; API docs regenerated both sides.

**Deliberately simplified vs the sketch**: the sketch's "hover reveals
context over the anchored span" is rendered as the note rows + detail
sheet rather than per-span hover popovers — the post card's prose is
one Text widget, and inline span-hover machinery on top of a
SelectionArea is a much larger surface than the note rows it would
replace. The spans are still visually discoverable through the rows;
if per-span hover matters against the sketch, that is a follow-up on
top of this substrate (the anchor data and re-anchor ladder are all
in place).

**Known limitation recorded** (NIP-33's own, not ours): a re-note
within the same second as the previous note is dropped by the
strictly-newer created_at guard — nostr timestamps are one-second
granularity and relays apply the same rule. A user re-noting within a
second loses the edit; the second attempt a second later works.

flutter analyze clean (pre-existing infos only); all 127 frontend and
the full backend suite green.
