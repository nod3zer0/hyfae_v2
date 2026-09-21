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

## Fog

- The text-span anchor model for context notes (quote-based vs offsets,
  drift rules) — issue 07's research question, blocking the context-note
  surface tickets.
- Whether `wiki.attachContext` / `getContext` payloads already carry span
  data — to be answered by issue 07's backend inspection.
- How the feed filter's axes map onto backend sort/filter support (is there
  a sort parameter at all?) — issue 05's research question.
- The visual design language itself (typography, spacing, component
  styling) — authored by Claude during ticket 01 (token layer) and applied
  throughout; no separate design phase.
- Desktop layout adaptation — not blocking mobile work; revisit after the
  mobile surfaces land.
- Whether the moderation sheet includes block/mute (no backend op exists)
  or stays report-only — issue 06's first question.
- `` `wiki.feed` `` is declared but dead in the frontend; whether the
  sketched feed consolidates onto it or the twitter feed controller is
  extended — issue 05's second question.
- Rating UI is out of scope, but `rating.setTrust`, `rating.trust`,
  `rating.friendAgreements`, `rating.resolveDispute` are unwired — whether
  any in-scope surface picks them up is per-ticket.
