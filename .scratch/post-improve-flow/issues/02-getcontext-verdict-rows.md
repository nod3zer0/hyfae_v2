# 02: getContext rows carry their verdict state

Type: task
Status: resolved 2026-10-30
Blocked by: 01
ADR: 0034 (tallies and tiers are per-viewer facts of the row, not of the
ordering)

## Why

Today tallies and tiers exist only transiently inside
`handleGetContext`: they sort the list and drop the viewer-hidden tier,
then vanish. The Improve sheet (01) must render each attached context
WITH its community verdict - the tally, the tier, and above all the
viewer's own vote, so a cast vote shows as cast and the buttons are
not re-offered blind - but nothing on the wire carries it. The card's
vote row works around this with local `_voted` state that is forgotten
on re-render, which the sheet cannot inherit.

## Scope

Backend (`backend/pkg/v3/modules/post`, `community`):

- `ContextEntry` gains `tally` (float64, 0 when nobody this viewer
  trusts voted either way), `tier` (omitted when unvoted), and
  `myVote` (`*bool`, omitted when the viewer never voted on this
  attachment; the viewer's latest verdict otherwise - 8823 is
  latest-per-voter).
- The post module's `checkTallier` seam gains one method for the
  self-vote map (attachment-target votes by the viewer, latest per
  (checkAuthor, dTag)); the community module implements it from
  `ListCheckVotes` + voter==self. Repository types on the seam, the
  labelDetacher rule stands.
- Rows the mute/tier filters drop stay dropped; the survivors carry
  their numbers.
- Tests: a voted row reports tally+tier+myVote; an unvoted row omits
  tier and myVote; a vote by someone the viewer does not trust leaves
  myVote present but stays out of the tally's arithmetic in the way
  the tally rules already define (assert the row, not the math).
  The batch `AttachmentVerdictsForPosts` feed-marker path is
  untouched.

Frontend parse (`post_wiki_context_provider.dart`, `WikiBlock`):

- `WikiBlock` gains `title` (from the pinned revision - the sheet's
  rows need it and the parse drops it today), `tier` (String?), and
  `myVote` (bool?). The card's existing consumers ignore them.
- A getContext fixture test on the Dart side decodes all three.

## Boundaries

- No new op, no new kind, no ingest change: the data already exists
  per-viewer; this only puts it on the read it belongs to.
- No UI in this ticket: the sheet is 03.

## Resolution

Done 2026-10-30.

- `community.AttachmentSelfVotes` (after `attachmentVerdictMaps` in
  community.go): the viewer's latest attachment verdicts per article
  coordinates from `ListCheckVotes` + voter==self. No created_at max -
  UpsertCheckVote's guard already keeps storage latest-per-voter.
- `post.checkTallier` gained that one method; the community module is
  the only implementer (no test fakes on the seam existed).
- `ContextEntry` gained `tally`, `tier` (omitempty), `myVote`
  (`*bool`, omitempty). `handleGetContext` now holds the verdict maps
  past its filter block and stamps each surviving entry; enrichment is
  fail-open on both seam reads, same as the mute filter. The verdict
  is per-article, so the same-article dedupe picks copies freely.
- Backend test `TestCommunity_GetContextRowsCarryVerdicts` (after
  DisagreeSinksAnAttachment): unvoted row = {tally 0, no tier, no
  myVote}; a trusted agree = {positive tally, "plain", no myVote}; a
  stranger's agree moves nothing (trustEndorseFloor); the viewer's own
  agree surfaces as `myVote: true`. The disagree case sinks the row
  under the viewer's own weight-1 vote - DisagreeSinksAnAttachment
  already owns that rule, noted in the test. One adjustment from the
  draft: the tally goes through the Def 14.6 discounting, so the test
  asserts the row's facts (tier present, tally positive, myVote), not
  the arithmetic.
- Dart: `WikiBlock` gained `title` (pinned revision's title, empty on
  reference-only rows), `tier` (String?), `myVote` (bool?); the
  provider parses all three. `tally` stays on the wire unparsed -
  nothing renders it yet (the sheet is 03 decides whether it wants
  the number). Fixture test
  `test/post_wiki_context_verdict_test.dart` decodes a voted row
  (tier+myVote present) and a reference-only unvoted row (both null).
  Plain-test + listen harness: `testWidgets` + autoDispose read leaves
  a pending dispose timer.
- Suites: `go test ./pkg/v3/modules/post ./pkg/v3/modules/community`
  green; full `flutter test` green (645); `flutter analyze` at the 4
  pre-existing infos.
- Note: the batch `AttachmentVerdictsForPosts` feed-marker path
  untouched, as scoped.
