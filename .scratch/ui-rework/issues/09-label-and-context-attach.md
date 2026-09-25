# 09: Label and context attach sheet

Type: task
Status: resolved
Blocked by: 01, 02, 07, 08

The sketched label/context sheet: attach a label or context note to a
post/article, opened from content chrome. Penpot comment 3 makes the
context half text-span-anchored ("select text and add context to the part
of the text"), so this ticket consumes 07's anchor model. The labels half
connects to the moderation module's label machinery
(`moderation.postLabels`).

## Scope

- Sheet per sketch: label picker + context note composer.
- Text-span anchoring: selection flow (select text in article prose →
  `+ attach context` appears → sheet opens pre-anchored to the span),
  encoding 07's anchor model, submitted via `wiki.attachContext` (already
  wired in the frontend — extend if the anchor payload requires it).
- Label half: labels attached at whole-content level via the moderation
  module's op (`moderation.postLabels` / label events), distinct from
  moderation's report flow (ticket 06).
- Render anchored context notes in the article prose (ticket 04 renders
  highlights; this ticket renders the notes themselves — underline/mark
  styling and a way to open the note).

## Done when

Selecting text and attaching context creates a note that re-anchors
across revisions per 07's rules; labels attach at content level; notes
render inline; tokens from 01.

## Answer

Status: resolved

Two substrate gaps surfaced and closed, then the sheet itself.

**Carrier correction confirmed.** The ticket's `wiki.attachContext`
mention is the article-level post context op (`post.attachContext`,
ticket 02's surface) — not the span-anchored note carrier. Ticket 04's
finding holds: an anchored context note rides `comment.create` rooted
at the revision event with quote/prefix/suffix fields (backend already
accepts all three; ticket 07 built this substrate). The sheet submits
exactly that.

**Backend: moderation.flag now accepts wiki revisions.** The whole-
content label half needs `moderation.flag` pointed at a revision id,
but the op's root lookup was notes-store-only — a revision id failed
"post not found". Added the same bridge `comment.resolveRoot` has
(note first, then wiki store, `rootExists` in moderation.go) plus a
test (`TestModeration_FlagAcceptsWikiRevision`) proving flag +
postLabels both work against a revision. Labels attach at
whole-content level = the revision event id (ADR 0016: the only
immutable thing to point at).

**Frontend:**

- `wiki_anchors.dart` grew `buildAnchor(content, start, end)` (the 07
  triple: quote verbatim + ~32-char prefix/suffix window, built in
  markdown-source space so it round-trips) and
  `findSelectionRange(selection, source)` — the selection→markdown
  inverse. A SelectionArea reports only the selected *string*, not
  offsets, and the rendered text omits markup runs the parser eats, so
  the matcher is exact-first then tolerant of `==`/`*`/`_`/backtick
  runs; a selection it cannot match anchors nothing (the sheet still
  opens, un-anchored — the note rides as a revision-rooted comment
  rather than parking stale on arrival).
- `AttachContextSheet` (widgets/attach_context_sheet.dart): two
  halves. Context note composer submitting `comment.create` at the
  revision with the anchor triple when pre-anchored (quote shown in an
  amber anchor card); label picker submitting `moderation.flag`
  against the revision id with the starter vocabulary (annotation-
  first — this sheet annotates, ticket 06's report sheet warns; same
  wire op) + custom value. Invalidation: revision-context provider
  (article-keyed) for notes, postLabels for labels.
- Selection flow in `wiki_article_screen.dart`: the prose sits in a
  `_SelectableProse` SelectionArea whose context menu carries an
  "attach context" button next to copy — tap resolves the selection
  through `findSelectionRange` + `buildAnchor` and opens the sheet
  pre-anchored. An AppBar "attach" action opens the sheet un-anchored
  (whole-revision note or label without a span).
- Note rendering: `WikiHighlightedProse` now takes `anchoredNotes` +
  `onSpanTap`; `DisputedSpanBuilder` renders tappable spans whose
  exact text is the anchor quote — tap looks the note(s) up by quote
  match and opens `AnchoredNotesSheet` (widgets/
  anchored_notes_sheet.dart, read-only note list). Ticket 04's
  highlights are now the read surface for the notes themselves.
- `WikiLabelBadges` (widgets/wiki_label_badges.dart): the trusted
  labels on the rendered revision above the prose — same passive
  severity-colored badge rule as the post card (ADR 0022: never hides
  content).

**Tests:** backend `TestModeration_FlagAcceptsWikiRevision`;
frontend `wiki_anchors_test.dart` (buildAnchor window + clamping,
findSelectionRange exact/tolerant-markup/honest-null, full
build→reAnchor round-trip) and `attach_context_sheet_test.dart`
(comment.create carries rootId/content/quote/prefix/suffix;
moderation.flag carries postId/namespace/value). 121 frontend tests
pass, backend suite green, analyzer at the 10 pre-existing infos,
debug APK builds.

**Open questions recorded, not blocking:** the tolerant matcher skips
`==`/`*`/`_`/backtick runs but not link syntax — a selection crossing
a `[text](url)` span anchors nothing (honest failure, noted in the
sheet path comment). Selection-area plain text joins paragraph-span
fragments in document order; headings are excluded from selection by
MarkdownBody's own structure, which keeps the matcher's space aligned
with paragraph text in practice.
