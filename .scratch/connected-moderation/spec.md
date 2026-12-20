# Connected moderation: network context, curated lists, and custom-label effects

Status: implemented

## Product decision

Moderation evidence stays decentralized while curation becomes accountable. A report is the signed claim and owns its evidence; a curated list is a signed editorial view over reports; every viewer independently decides what either does on their device. Personal mutes and blocks stay private. No custom label or list can purge held content or refuse future ingest.

## Network context

Another person's profile and its moderation detail expose viewer-relative evidence rather than a global reputation score:

- trusted followers (interest, not endorsement), with their pubkeys;
- trusted vouchers for the person's flagging judgment;
- real-person attestations with both the observed and trusted counts;
- local first-observation time, with zero explicitly meaning unknown;
- trusted direct person reports and trusted agree/disagree votes;
- curated-list endorsements, shown separately from direct reports;
- label definitions and the viewer's effective response for each value.

The compact surface links to named evidence. Empty evidence reads as no trusted connections observed, never as distrust. Direct reports and curator endorsements are never added together as though both were independent reports.

## Curated moderation lists

A list has a curator, stable list id, name, scope, moderation policy, and signed revisions. Every revision preserves the complete entry snapshot and parent revision id. Entries reference a target account and an existing person-report event; evidence is never copied into a second reporting thread.

Public signed events:

- kind 30012, parameterized-replaceable by `d=<list-id>`: complete list revision;
- kind 8826: immutable add/remove proposal or subject response, referencing report and list coordinates where applicable;
- kind 8827: immutable curator accept/reject decision referencing one proposal.

A fork is a new list id under the forker's key with a `forkedFrom` coordinate. Accepting an addition or removal produces a decision and a new list revision. Rejection produces only the decision; the report remains independently visible. A proposal can be decided once by the current curator. The subject response remains public regardless of a curator's decision.

List index/detail screens expose revisions, entries, pending and decided proposals, responses, subscription policy, and forks. Add account opens the existing report composer with an optional list proposal preselected. The ordinary report composer can publish alone or propose the resulting report to selected lists.

Subscriptions and target exceptions are device-local settings. Policies are evidence-only, annotate, collapse, or hide. Personal verdicts retain precedence; a target exception prevents all list-driven effects for that account. List effects never enter feed ranking, trust evidence, block storage, or ingest gates.

## Custom label definitions and local effects

Kind 30013, parameterized-replaceable by `d=<value>`, stores one author's current definition for an open-vocabulary label value:

- display name and precise description;
- valid target types (`person`, `post`, `media`, `object`);
- evidence guidance;
- recommended typed effect and optional tag scopes.

Effects are data, not custom executable behavior: badge/none, blur, collapse, hide, hide-author, hide-author-in-tags, and detach. Target validation prevents meaningless combinations. Block/purge is not an available effect.

Resolution is per viewer:

1. unknown or ambiguous definitions fall back to badge;
2. a definition authored by the viewer or carried by the viewer's trust supplies a recommendation;
3. an explicit local effect preference and tag scope always win;
4. existing effect kill-switch, trust tally, disagreement, structural standing, and corroboration remain authoritative;
5. a local label override suppresses list-driven effects for the same value, and a target exception suppresses every list effect.

Multiple conflicting trusted definitions for the same value are ambiguous and therefore badge-only until the viewer chooses an override. A list recommendation is adopted explicitly, never composed silently with another list's recommendation.

The custom-label editor collects meaning, targets, evidence guidance, effect, scopes, and an honest preview. Moderation settings expose every held custom definition and the viewer's override. Label badges link to the same response editor.

## Feed presentation

Post and person effects remain read-time and reversible. Hide removes rows from ordinary feeds while leaving direct retrieval and the report thread available. Blur and collapse leave an explicit reveal affordance. Detach affects only the named tag feed. Tag-scoped author effects apply only to posts carrying those tags. Media and object labels use their existing feed-effect seams. No effect deletes a note or creates a tombstone.

## Acceptance

- Signed round trips and stale-revision handling for all four new event kinds.
- Non-curators cannot decide proposals; curators cannot decide one twice; rejected proposals leave reports intact.
- Accept/reject/remove/fork/subscription/exception flows survive restart.
- Report detail returns the original report, votes, held evidence, responses, and list citations without duplication.
- Network context distinguishes unknown first observation from zero and separates reports from endorsements.
- Unknown and conflicting custom definitions badge; trusted recommendations act; local overrides and tag scopes win.
- Custom effects never invoke block/purge repositories and never change feed-ordering arithmetic.
- Focused Go and Flutter tests cover the operations and visible states.
- Real Linux Flutter screenshots at desktop and narrow widths cover profile network context, report detail, list detail, custom-label editor, and moderation settings; the images are reviewed, not merely generated.

## Verification (2026-12-20)

Passed:

- `go test -tags sqlite_fts5 -p 1 ./pkg/v3/modules/moderation ./pkg/v3/repository/sql`
- `go test -tags sqlite_fts5 -p 1 ./pkg/v3/modules/post -skip '^TestPost_FeedBuilderRepostsReorderWithinPools$'`
- `go test ./pkg/v3 -run '^(TestAPIDoc_IsUpToDate|TestOpsManifest_IsUpToDate)$'`
- `go test ./pkg/erddoc -run '^(TestERD_IsUpToDate|TestERD_MermaidShape)$'`
- `flutter analyze lib test integration_test --no-fatal-infos`
- Focused Flutter tests for connected moderation, post cards, profiles, moderation evidence/settings, serialization, backend contracts, and the design/contrast guards.
- Real Linux renderer scenarios for connected moderation and the peer profile route, including 780px and 320px layouts. The generated images were inspected; fixes included dropdown wrapping, Material ancestors, responsive effect controls, full-width entries, and attestation count order.
- The two isolated post network tests `TestPost_FeedWithNoDiscoveredCandidatesIsLocalOnly` and `TestPost_AuthorsFeedEmptyWidensToNetwork` also passed when rerun independently.

Known unrelated failure: `TestPost_FeedBuilderRepostsReorderWithinPools` still fails after its 12-second debounce window. Its fixture boots post/comment/rating but not moderation, and this change does not alter its ranking code. It was not used to narrow or hide any feature test.
