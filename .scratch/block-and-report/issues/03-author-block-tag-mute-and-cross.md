# 03: Author block, tag mute, and the (author, tag) cross — the full block/mute sheet

Type: task
Status: resolved

## Question

The post options sheet offered exactly two verdicts: the tag block
(wayfinder ticket 03, store tier) and the person mute (ticket 01,
reading tier). The user's spec asks for the full cross product from the
post's "..." menu: block {person, tag, tag-from-person}, mute {person,
tag, tag-from-person}, and a placeholder card with Undo/Report where
the hidden post used to render.

## Answer

Implemented across both tiers and both scopes, backend first
(`block-and-report` ticket 03 in code comments):

**Backend (Go engine)**

- Four new tables in `schema.sql`: `blocked_authors` (store tier for a
  person), `muted_tags` (reading tier for a topic),
  `author_tag_verdicts` (both tiers, one row per (author, tag,
  verdict)), `note_verdict_tombstones` (the author / author-tag
  tombstones; the plain tag verdict keeps `note_tombstones` — a note is
  tombstoned in exactly one of the two, the gate's first firing verdict
  wins).
- New queries file `queries/verdicts.sql` + sqlc regen
  (`db/verdicts.sql.go`).
- `repository/sql/verdicts.go`: the `VerdictRepository` on
  `sqlNoteRepo` — `BlockAuthor` (purge + tombstones, own content
  excepted), `MuteTag`, `BlockTagFrom`/`MuteTagFrom` and their
  reversals, with the block/mute tier split kept honest: a block purges
  and gates; a mute refuses arrivals, read-excludes held rows, deletes
  nothing, and an unmute is not lossy.
- Save gates (`notes.go`): tag block → author-tag block → author block
  → person mute → tag mute → author-tag mute, each tier in its own
  order (store tier wins the tombstone; mutes refuse without one).
  `SaveIgnoringBlock` skips topic verdicts, keeps person verdicts.
- Read pass: `excludeMutedObserved` excludes muted tags and the cross
  and names each removed row's verdict (`ObservedNotes.MutedReasons`).
- Wire: `post.blockAuthor/unblockAuthor/blockedAuthors/
  blockedAuthorVerdicts/muteTag/unmuteTag/mutedTags/blockTagFrom/
  unblockTagFrom/muteTagFrom/unmuteTagFrom/authorTagVerdicts`; the
  tombstone read spans both tables (`post.tombstone` carries
  `kind`/`author`); `post.feed` grows `hasMore`/`nextCursor` on the tag
  and All branches (the pagination fix) and `hidden.entries` (each
  removed row's id, reason, tag, author).
- `BACKEND_API.md`/`BACKEND_API.json` regenerated via apidocgen.
- Tests: `verdict_ops_test.go` — block-author purge/gate/tombstone
  round trip, mute-tag keeps-held/refuses-arrivals/not-lossy, the cross
  scopes of both tiers, self-target refusals. Full post module suite
  green.

**Frontend (Flutter)**

- `shared/providers/verdicts_provider.dart`: `blockedAuthorsProvider`,
  `mutedTagsProvider`, `authorTagVerdictsProvider` — optimistic
  mutate/revert, generation-superseded loads, the
  `BlockedTagsController` shape.
- `modules/twitter/widgets/block_mute_sheet.dart`: the scope sheet
  (person / one row per tag / one row per cross), the store-tier
  confirm dialog, `PostVerdictAction` descriptors, and
  `undoPostVerdict` mapping a descriptor back to the right provider.
- Post options sheet gains Block…/Mute… rows (absent on own posts);
  the report tile now opens `ReportIssueSheet.show` instead of pushing
  the sheet-shaped widget as a page (the report screen's crash — "No
  Material widget found" on every chip; pinned by
  `test/report_entry_test.dart`).
- Placeholder cards: a just-verdicted post swaps to a compact
  "Post blocked"/"Post muted" card with Undo + Report in the same
  frame (`_VerdictPlaceholderCard`, feed screen); pre-existing hidden
  rows render as a hidden section from the wire's `hidden.entries`
  (`_HiddenEntryRow`), so a count is no longer the only trace content
  left.
- The hidden-content log's "Show anyway" now suppresses and opens the
  post directly (the post id rides the wire row).
- l10n: `postOptionsBlock/Mute`, sheet + confirm + placeholder keys in
  en and cs.

## Comments

- Session 2026-11-21: implemented from the user's verbatim spec in one
  pass; the six-scope sheet, the placeholder contract, and the
  pagination fix (`post.feed` cursor on tag/All branches +
  `loadMore()` in the tag and All controllers, pinned by
  `test/tag_feed_pagination_test.dart`) landed together because they
  touch the same feed response.
