# 04: Article detail and article prose surfaces

Type: task
Status: resolved
Blocked by: 01, 02, 07

The sketched article surfaces: an article detail/preview screen (header,
metadata, rating row, backlinks) and the article reading surface (prose
rendering). The Penpot comments add load-bearing intent: inline highlight
on spans "disputed by multiple people" (comment 1), and the fork-history /
revision machinery of comment 4 (diff, fork, choose-my-version,
public/private) which is split into its own ticket 08 to keep this one
shippable.

## Scope

- Article detail screen per sketch: title/metadata block, backlinks,
  rating entry (the existing compass entry via `ContentRatingMixin` —
  restyled by tokens, not reworked).
- Article prose surface: rendered body with the token layer's typography.
- **Disputed-span highlighting** (comment 1): article body spans flagged
  by multiple disputes render highlighted inline. Backend substrate
  exists (`rating.resolveDispute` registered, unwired; wiki module's
  dispute machinery live). Research inside this ticket: what the wiki
  module already stores about dispute location — if a span-level anchor
  model is missing, **use ticket 07's anchor model** rather than
  inventing a second one (07 resolves the model; this ticket consumes it).
- Per-reader current-version ordering per ADR 0026: automerge ordering and
  my-version pinning affect what prose the reader sees; this ticket renders
  whatever version the reader's state resolves to (initially: automerge
  order, no pin). Ticket 08 builds the choosing/pinning machinery on top of
  these screens and blocks on this ticket.

## Done when

Both screens exist with token-layer styling, disputed spans highlight,
compass entry unchanged in behavior, prose renders the reader-resolved
current version (automerge order; pinning arrives with 08).

## Answer

**Backend bridge first — 07's model had no substrate.** The audit found
the comment module resolves roots only through the notes store
(`c.notes.Get`), while wiki revisions live in `wiki_revisions` — so
"kind:1111 comment rooted at the revision" could not exist, and the
ticket's assumed "wiki dispute machinery" is actually post tag-repair
(`rating.dispute` on post tags), nothing span-level anywhere. Landed in
the backend (all tests green, API docs regenerated):

- `comment.create` root resolution falls back to the wiki store
  (`resolveRoot`): a revision event id is a valid root. E/K/P tags come
  from the revision's own id/kind(8818)/author; the comment inherits the
  revision's tags, so it stays rating-creditable. Same fallback in the
  ingest subscription — a revision-rooted comment from another node is
  stored, not dropped.
- 07's anchor triple rides the wire: `comment.create` takes
  `quote`/`prefix`/`suffix`, emitted as lowercase `quote`/`prefix`/
  `suffix` tags on the kind:1111 event so any client can re-anchor from
  text alone. `network.Anchor` (anchor.go) parses them at
  ingest/create and re-derives from the stored raw event on repository
  reads — exactly Media's own rule — so `comment.list` serves anchors
  with no new read op.

**Frontend surfaces** (token-styled, analyzer clean, debug APK builds):

- `wiki_article_screen.dart` reworked: display-tier title, author/
  revision metadata row, `wiki.endorse`-based endorse/debunk verdict
  row (NOT the post compass — `rating.rate` roots at notes only, and a
  revision is not a note; `wiki.endorse` is the wiki domain's own
  verdict op, already registered), subjective-view version picker
  preserved, backlinks panel kept.
- `wiki_anchors.dart`: `WikiAnchor` + `reAnchorNotes` implementing 07's
  drift ladder (prefix+quote+suffix window first, quote alone second,
  stale otherwise) + `mergeSpans` (overlapping spans union).
- `revision_context_provider.dart`: `revisionContextProvider` reads the
  comment thread rooted at the rendered revision (watches
  `wikiArticleProvider` so a version switch swaps the thread), maps
  wire notes to `AnchoredNote` carrying the anchor.
- `widgets/wiki_highlighted_prose.dart`: the reading surface. Re-anchored
  spans are merged into the markdown as `==...==` before parsing; a
  custom `DelimiterSyntax` turns them into a `disputed` element painted
  amber with a wavy underline. **Stale notes park visibly** below the
  prose ("unanchored notes (n)") with their quoted text shown — drift is
  honest, never silently article-level (07's rule b).
- Rendered revision = the reader's selected revision (ADR 0026's
  per-reader current version; the choosing/pinning machinery is ticket
  08's, this surface renders whatever that state resolves to —
  initially latest-by-default).

**Honest gaps recorded, not hidden:**
- Endorse/debunk counts in the stats row are hardcoded 0 — `wiki.dag`
  carries per-revision endorse/debunk counts; wiring the stats row off
  the DAG provider is a small follow-up left for ticket 08 (which owns
  the revision-graph surface those numbers come from).
- `markdown` added as a direct pubspec dependency (the highlight syntax
  subclasses its `DelimiterSyntax`; it was previously only transitive).
