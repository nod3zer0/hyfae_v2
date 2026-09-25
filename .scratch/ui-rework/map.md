# UI rework — the Penpot sketch, rebuilt in Flutter

## Destination

The user sketched 11 surfaces in Penpot (plus one rated-comment threading
board that predates this effort) — the parts of the current Flutter app they
don't like. This effort lands the sketch in the existing app: ADRs for the
policy decisions the sketch implies, a decomposed ticket queue, and the
implemented Flutter surfaces — visual design authored by Claude (the user
explicitly delegates design; the Penpot library is UX inspiration only, not
a token source of truth). Twitter and wiki modules are core and may be more
deeply integrated with each other than the other modules.

## Notes

- **Backend is ahead of the frontend.** Moderation module registers
  `moderation.flag` / `moderation.friendFlags` / `moderation.postLabels`
  with zero frontend wiring; `topic.candidates` (relay-routing tag
  candidates) and `rating.resolveDispute` are likewise registered but
  unwired. The moderation sheet, tag rail, and dispute highlighting tickets
  are therefore frontend wiring against existing ops, not new backend work.
  Conversely, **block/mute has no op anywhere** — if the moderation sheet
  implies it, that ticket spans backend + frontend.
- **The sketch largely replaces deleted surfaces.** Stories, reddit, and
  market modules were removed in commit `2238fec` (2026-09-19); the old
  rating UI (TrustCompassSheet, WotRatingSheet) was deleted in `7dff8c9`
  (2026-08-17). What survives: the 5-destination shell (bazaar, wiki, trust,
  notifications, profile), wiki module deep and live (15/19 ops wired
  including fork/listRevisions/acceptVersion/dag/mergeInbox/respondMerge),
  `ContentRatingMixin` + `CompassGrid` as the one canonical rating path.
  `feed_card.dart` / `module_composer.dart` / `trust_evaluation_provider.dart`
  are dead code, safe to delete or ignore.
- **The two-axis compass is explicitly out of scope** — user is happy with
  `ContentRatingMixin` + `CompassGrid` as-is (not sketched, kept).
- **The four dials (Component 1) are a feed filter, not a rating.** The user
  corrected my compass reading: dials = axes along which the feed can be
  filtered/ranked, with saveable presets. Rating itself stays the untouched
  compass.
- **`agreedment 70%` is a wiki branch-comparison quantity** — shown when
  comparing branches of an article (mean stated Agreement over the viewer's
  WoT raters, with n), not a feed quantity. It lives in the fork-graph /
  branch-comparison ticket.
- **Penpot comments carry design intent** beyond the shapes: (1) inline
  highlight on article parts "disputed by multiple people"; (2) edits from
  WoT members are "optimistically automerged"; (3) context notes can anchor
  to a selected text span; (4) fork history normally auto-merged, with
  color-coded big-disagreement/removed revisions, per-revision diff view +
  fork + choose-my-version, articles public by default with a private switch.
- **Desktop adaptation is acknowledged fog** — the sketch is mobile-focused;
  desktop layout will need adapting later (out of scope for the ticket set
  but named in the map).
- Frontend stack facts: FFI-only transport (ADR 0020 contract), ~44
  hand-written Riverpod providers (`EngineHelper` + direct `engine.send` as
  two coexisting request styles), flat `HyfaeColors` dark-only theme with no
  typography/spacing scale, `graphview` available for the fork DAG.

## Decisions so far

- **Grilling converged 2026-09-23 (charting session; user answered all 11
  round-1 questions directly).** The plan is ADRs + tickets first, then
  implementation as its own tickets (Q1). The sketch is the authority for
  the surfaces it covers; the surviving 5-destination shell stays
  underneath and twitter+wiki may integrate more deeply than other modules
  (Q2). The compass (`ContentRatingMixin` + `CompassGrid`) is out of scope,
  kept as-is; the four sketched dials are a feed filter/preset widget, not
  a rating (Q4). `agreedment 70%` is a wiki branch-comparison quantity
  (mean stated Agreement over viewer's WoT raters, with n), living in the
  fork-graph ticket (Q5). Penpot is sketch-only for UX; visual design is
  delegated to Claude (Q6). Profile expertise is viewer-relative and local
  (Q7). Cut: two foundation tickets (token layer + provider/request
  plumbing cleanup) then vertical slices per surface (Q8). Mobile
  single-column is the design of record; desktop adaptation is later fog
  (Q9). Text-anchored context notes get a design-decision ticket for the
  anchor model (Q10 = b). Optimistic WoT automerge is recorded as ADR 0026
  (Q11 = agree).

- **Issue 07 resolved: the text-anchored context-note anchor model.**
  `post.attachContext` carries no span today (post.go:569, post_wiki_context
  schema — article-level, revision-pinned, local-only), so the model is new.
  Quote-based anchors (quote + prefix/suffix + birth revisionId, W3C Web
  Annotation style) — ADR 0016 revisions are whole-string immutable
  markdown, so offsets cannot survive edits. Drift: re-anchor by search on
  the rendered revision, park as stale-unanchored when no match. Wire:
  anchor as tags (quote/prefix/suffix) on a kind:1111 comment rooted at the
  revision (ADR 0019 pattern), v3 local table as read model, re-anchoring
  computed per read. `.scratch/ui-rework/issues/07-text-anchored-context-notes.md`

- **Issue 01 resolved: token layer and visual design language.**
  Inter-only (bundled RSMS v4.1 statics, 5 weights), palette evolved not
  redesigned, `HyfaeTokens`/`HyfaeText` in
  `frontend/lib/shared/theme/hyfae_tokens.dart` as the token source of
  truth (surface/outline/text/accent/semantic tiers, 4pt spacing scale,
  radius scale, role-named text styles), and `HyfaeColors` kept as a pure
  alias layer so untouched screens render unchanged. New surface
  tickets use the tokens only. `.scratch/ui-rework/issues/01-token-layer-and-visual-design.md`

- **Issue 02 resolved: provider and request plumbing cleanup.**
  `EngineHelper.sendQuery`/`sendCommand` is the one request style (no
  direct `engine.send` in new code); wiki module is the reference
  implementation, pattern codified in
  `frontend/lib/shared/engine/README.md`. Provider shape: plain
  `Notifier` under `NotifierProvider.autoDispose.family`, unawaited
  `refresh()` from `build()`, errors into state (never swallowed). Six
  dead files deleted (old feed cluster, trust dummies, orphaned rating
  widgets) — analyzer clean. `.scratch/ui-rework/issues/02-provider-and-request-plumbing.md`

- **Issue 03 resolved: post card feed rework.** Tab strip replaced by
  search row + tag rail (All/Friends/pinned chips); `TwitterPostCard`
  restyled onto tokens (compass behavior untouched); new
  `WikiArticleTeaserCard` + `wikiTeaserProvider` interleave wiki-article
  teasers above posts on the All slice. `wiki.feed` settled as
  `ListByTag`, not a unified feed op — the twitter feed controller stays
  the feed's engine. Filter-FAB hook left for the dials ticket. Analyzer
  clean, debug APK builds.
  `.scratch/ui-rework/issues/03-post-card-feed-rework.md`

- **Issue 05 resolved: feed filter dials (Component 1).** Client-side
  ranking — `post.feed` has no sort parameter (tag/authors only, recency
  order), but `attachEngagement` already carries
  avgQuality/avgAgreement/numRaters per post, so the dials rank the
  fetched page on-device. Axes: quality (avgQuality), agreement
  (|avgAgreement| — consensus strength), trust (author wotScore —
  currently inert on feed wires, serializer doesn't walk authors; wired
  for when that lands), recency (7-day decay). `avgAgreement` added to
  the Post wire model. Presets persisted in SharedPreferences.
  `.scratch/ui-rework/issues/05-feed-filter-dials.md`

- **Issue 04 resolved: article detail and prose.** First the substrate
  fix: comment roots resolved only through the notes store, but wiki
  revisions live in `wiki_revisions` — 07's revision-rooted comments
  had no wire/storage path. `comment.create`/ingest now fall back to
  the wiki store for roots (revision inherits E/K/P tags → comment
  stays rating-creditable), and 07's anchor triple rides the wire as
  `quote`/`prefix`/`suffix` tags on the kind:1111 event, re-derived
  from raw_event on reads like Media. The ticket's "wiki dispute
  machinery" assumption was wrong — `rating.dispute` is post tag-repair,
  nothing span-level exists anywhere — so the article verdict row is
  `wiki.endorse` (endorse/debunk), not the post compass (`rating.rate`
  roots at notes only; a revision is not a note). Frontend: reworked
  article screen (token-styled, version picker, backlinks), re-anchoring
  ladder + span merge in `wiki_anchors.dart`, revision-thread provider,
  `==...==` merged into markdown → amber wavy-underline disputed spans
  (flutter_markdown_plus custom DelimiterSyntax), stale notes parked
  visibly per 07's rule b. Known gap: endorse/debunk counts hardcoded
  0 — `wiki.dag` carries them; wiring stats off the DAG is ticket 08
  territory. `.scratch/ui-rework/issues/04-article-detail-and-prose.md`

- **Issue 06 resolved: moderation sheet.** Report-only (block/mute has no
  op anywhere; deferred to its own decision under ADR 0022 if ever
  wanted). Moderation ops registered in `backend_endpoints.dart`
  (flag/postLabels/friendFlags, conformance-gated), token-styled
  `ModerationSheet` with namespace-grouped reason picker (starter
  vocabulary + custom value, open per ADR 0010), `postLabelsProvider`
  read, passive trusted-label badge row on the post card (severity-
  colored, never hides anything), "Report" in the post options sheet.
  friendFlags parked: it prompts a trust decision, which is rating-UI
  territory out of scope here.
  `.scratch/ui-rework/issues/06-moderation-sheet.md`

- **Issue 08 resolved: fork graph, revisions, and choose-my-version.**
  The DAG/diff/actions machinery already existed; this ticket added the
  ADR 0026 visibility half: high-disagreement color-coding (debunks >
  endorsements ring red — "removed" revisions have no analog, nothing is
  ever deleted), the `agreedment` branch-comparison quantity as the
  unweighted endorse/debunk share with n (WoT-weighting impossible from
  the wire — per-labeler endorsement rows don't exist, parked as backend
  fog), diff-against-any-revision via a revision picker, and my-version
  pinning persisted in SharedPreferences (per-reader current version,
  ADR 0026), consulted on refresh, stale-pin-degrades-to-latest. Ticket
  04's hardcoded endorse/debunk counts now read live from wiki.dag.
  Automerge = latest-by-default (already the behavior; ADR 0026: the
  safety valve is visibility, not gating). Public/private switch parked:
  no backend visibility concept exists.
  `.scratch/ui-rework/issues/08-fork-graph-and-my-version.md`

## Fog

- Backend sort/filter support for the feed filter, if ranking past one
  fetched page ever matters — client-side ranking is the landed answer.
- Desktop layout adaptation — not blocking mobile work; revisit after the
  mobile surfaces land.
- **Block/mute as a whole mechanism** — out of scope for this effort (no
  op exists; report-only is landed). If the user wants it later, it is a
  new decision spanning backend + storage + UI, ADR 0022's natural home.
- **WoT-weighted branch agreement** — the backend exposes endorsement
  counts only, not per-labeler rows, so Q5's "mean stated Agreement over
  the viewer's WoT raters" is not computable from the wire. The landed
  unweighted verdict share is the honest interim; the backend gap (a
  per-labeler endorsement listing op) is the upgrade path.
- **Article visibility (public/private switch)** — the sketch wanted it,
  but the wiki module has no visibility concept anywhere (no op, no
  field), and kind:8818-relay semantics make "private revision" a design
  question, not a wiring one. Backend work first if the user wants it.
- Rating UI is out of scope, but `rating.setTrust`, `rating.trust`,
  `rating.friendAgreements`, `rating.resolveDispute` are unwired — whether
  any in-scope surface picks them up is per-ticket. (`moderation.friendFlags`
  is likewise parked with them: it prompts a trust decision.)
- Teaser interleaving is currently teasers-first (above the post list);
  once ticket 05 defines a ranking, interleave posts and teasers by that
  rank instead.
- Anchored context notes ride comment.create rooted at the revision
  (07's substrate), not wiki.attachContext — the wiki op is
  article-level post context. The attach sheet (09) submits the 07
  triple; whole-content labels ride moderation.flag against the
  revision id, which the backend now resolves through a wiki-store
  bridge (the same resolveRoot shape comment has). Selection → anchor
  resolves the selected string back into markdown-source space, exact
  first then markup-tolerant (`==`/`*`/`_`/backtick); unmatchable
  selections anchor nothing (un-anchored revision-rooted comment
  instead). Highlights are tappable: span text = anchor quote = the
  note lookup key.
  `.scratch/ui-rework/issues/09-label-and-context-attach.md`
- The tag rail's counts + discovery come from a new post.tagCounts
  census op (GROUP BY over note_tags, kind-scoped to posts, prefix-
  filterable) — topic.candidates could not enumerate tags (it is a
  per-tag relay-routing read); it is now wired as what it is: the
  routing info under a searched tag in the browser. The browser's
  discovery is census-driven; recents ride alongside census-absent
  tags; a count is entry into the idea space, never moderation.
  `.scratch/ui-rework/issues/10-tag-rail.md`
- Profile expertise is viewer-relative by construction (Q7): the
  other-user reputation tab aggregates this node's own rating.history
  rows (person-filtered) per tag client-side; the header states the
  frame and an unrated author reads as empty, never zero — no global
  reputation anywhere. The menu sheet gives the notification center
  its first reachable shell entry (NotificationBell was orphaned),
  pushes screens rather than switching the bottom bar's tabs (Q2: the
  5-destination bar survives underneath). Bio/header-art surfaced as
  fog: no profile-publish op exists anywhere.
  `.scratch/ui-rework/issues/11-profile-and-menu-sheets.md`
