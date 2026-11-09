# 12: Implement shared tag aliasing

Type: task
Status: implemented
Blocked by: (none)

## Prerequisite

The owner resolved and confirmed
[main-functions-readiness ticket 08](08-aliasing-and-alias-sharing.md) on
2026-11-08. Its eighteen decisions and final Answer are the complete contract;
this ticket implements them, not a reduced local-alias approximation.

## Why

The existing alias work only covers declarations made by the local identity.
`rating.declareAlias` publishes kind 8804, `rating.aliasesFor` lists locally
stored declarations with their declarers, and `TagAliasSheet` exposes that
surface. Foreign kind-8804 ingestion is absent. Only related-post discovery
expands direct raw edges using overall author trust greater than zero; there is
no persistent accepted graph, suggestion flow, transitive grouping, explicit
withdrawal, merged trust/tab UI or accepted-group want expansion.

## Deliverable

### Declaration, acceptance and withdrawal model

- Retain every authenticated raw declaration with its original event ID,
  normalized unordered pair, declarer and withdrawal state. Preserve lexical
  pair ordering as storage normalization only, never as a preferred display tag.
- Ingest foreign kind-8804 declarations and new regular kind-8805 withdrawals
  through Rating's existing authenticated graph/topic-scoped subscription and
  backfill paths. A withdrawal must identify the original event by ID, repeat
  its pair and be signed by the original declarer. Handle replay, duplicate and
  out-of-order arrival idempotently without deleting raw history.
- Persist viewer-local acceptance and dismissal per signed declaration. A new
  own declaration is accepted locally. No foreign declaration auto-accepts at
  any trust level. Redelivery cannot silently undo local removal/dismissal.
- Recompute groups as the symmetric/transitive closure of currently accepted,
  unwithdrawn declarations. One remaining accepted path preserves a group;
  removing an edge or processing a valid withdrawal removes only that contributor and
  recomputes the split. Local foreign removal publishes nothing. Own removal
  locally unmerges and best-effort publishes its signed kind-8805 withdrawal,
  with honest unpublished/failure state.
- Tag vocabulary only: do not extend this model to profiles, pubkeys/key
  migration, wiki d-tags, article forks/merges or canonical winners.

### Aliasing expertise and suggestions

- Add the `fn:aliasing` global and `fn:aliasing:<tag>` expertise axes to the
  visible explicit-rating path. Do not silently write expertise from alias
  acceptance, dismissal or removal.
- Score each foreign declaration with the existing global/per-tag expertise
  blend at both endpoint tags and use the lower score. A pair is suggestible
  when at least one declarer reaches 0.1; below/unscored declarations remain raw
  evidence without suggestions.
- Aggregate suggestions by unordered pair, retaining each contributing signed
  declaration and showing actual distinct-declarer counts. Rank primarily by
  strongest declarer, then count/recency. Never sum declarer trust into an
  acceptance threshold.
- Acceptance accepts only declarations presented in that suggestion, not future
  declarations. Dismissal suppresses the pair until explicitly undone; later
  declarations must not repeatedly resurrect it. Neither action publishes an
  alias or expertise event. Public self-declaration remains separate.
- Trust changes may expose/hide pending suggestions but never auto-merge an
  edge or unmerge an explicitly accepted one.

### Accepted-group consumers

- Apply accepted groups to tag tabs/feeds, tag search, related-post discovery,
  trust calculations and local tag-based moderation. Replace the old related-
  post overall-trust raw-edge expansion with this model.
- Deduplicate posts and signed rating/endorsement contributions that carry
  several group members. Recompute merged trust from retained per-tag raw
  evidence, pooling before the normal trust calculation and preserving direct
  versus peer-derived evidence. Merged rows are read-only aggregates: writes
  always select an exact literal member tag or retain a post's original tags.
- Expand EVERY tag-scoped outbound want to all accepted group members,
  including standing subscription/background retrieval and explicit search/
  shelf/load-more requests. Preserve the original kind, author, time,
  reference and other filters and their query identity/baseline. Deduplicate
  and bound/split oversized tag filters without silently dropping members.
  Do not broaden non-tag or unaliased requests.
- Apply a block on any accepted member to the whole group. Pause acceptance for
  block-versus-pin/subscription conflicts until explicitly resolved. Never
  silently erase controls or make blocked content reappear.
- Group Pin/Unpin and subscription controls act on all members only after
  explicit confirmation listing changes. Merging alone changes no controls;
  member-level editing remains available and a split preserves each member's
  latest setting.

### Presentation and public API

- Preserve original post tag spellings by default. Only an explicit local
  display replacement changes presentation everywhere; it never rewrites signed
  content. Otherwise shared rows/tabs use combined member labels, compacting to
  `+N` with an expandable full-member list.
- Before acceptance, preview the complete resulting transitive group, literal
  member set, moderation conflicts and public want expansion.
- Put Alias management in the tag browser and retain the long-press compose
  sheet as a shortcut. Show pending/dismissed suggestions, accepted groups and
  member trust, per-declaration provenance/expertise/withdrawal/publication
  state, accept/dismiss/undo, explicit declaration/removal/own withdrawal,
  display replacement/reset, moderation and pin conflicts and want expansion.
- Show one calm inline suggestion in the relevant tag feed plus its management
  entry. Do not emit per-declarer notifications, unsolicited modals or repeated
  global-feed interruptions. Localize English/Czech and follow the design
  doctrine and accessible semantics.
- Expose raw declarations/suggestions/groups and their provenance, local
  acceptance/dismissal/removal, own withdrawal, display choice, expertise and
  publication status through manifest-backed public operations and models.
  Keep unrelated existing consumers compatible where practical; no invented
  compatibility guarantee is required for the pre-release app.
- Register kind 8805 and clarify kind 8804/8805 semantics in the existing ADR
  0023 registry. Keep `CONTEXT.md` as a glossary, not a storage specification.

## Verification seams

Use public backend operations and Flutter engine/widget boundaries. Add real
multi-node loopback-relay integration for sharing; repository and widget tests
are not cross-node proof.

Cover at least:

- Foreign publication, authenticated ingestion, backfill and per-declarer
  provenance across nodes; no automatic merge even at high expertise.
- Both-endpoint scoring, the 0.1 suggestion cutoff, count-secondary ranking,
  aggregate acceptance and persistent dismissal across redelivery.
- Transitive acceptance, alternate paths, local foreign removal, same-signer
  own/foreign withdrawal, out-of-order/replayed events, rejection of forged
  withdrawals, and exact reconstruction after splits.
- Literal per-tag trust evidence versus aggregate reads, duplicate-event/rating
  prevention, exact-member rating writes and no silent expertise writes.
- Feed, search, related, trust and moderation consumers; block/pin conflicts,
  explicit group-control changes and retained member settings after a split.
- Exact expanded standing and explicit wants (including the `go` -> `golang`
  example), preserved non-tag filters, deduplication/bounded splitting and no
  expansion for unaccepted/withdrawn/dismissed edges.
- Original spelling versus local display replacement, transitive acceptance
  previews, calm suggestion deduplication, accessible narrow-screen rendering
  and complete English/Czech strings.
- Unchanged profile-name, key-migration and wiki identity/fork/merge behavior.

Run focused Go/Flutter tests, affected race tests and analysis, the full
Flutter suite, and the broader affected backend suite. Format only edited Dart
files and write Go test output directly to files. Do not claim live internet,
browser or platform accessibility acceptance from local tests alone.
