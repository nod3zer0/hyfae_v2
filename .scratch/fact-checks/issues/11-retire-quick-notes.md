# 11: retire quick notes, keep only article-backed checks

Type: task
Status: done

## Decision

Quick notes (kind 30005, free text with no wiki backing) go away.
Every fact-check becomes an attached wiki article. The two verbs a
reader has on an attached check stay split by intent, not merged into
one button:

- **Agree / disagree** (`AttachmentVoteRow`, `community.vote` kind
  8823) — the fit verdict: does this belong on this post. Unchanged;
  this is what drives the tier ladder (ADR 0034) and must keep doing
  so.
- **Improve** — renamed from "Fork" (`improveFork` label,
  `ImproveSheet._fork`, `frontend/lib/shared/widgets/improve_sheet.dart:215`),
  same behavior: opens `WikiEditScreen` on the pinned revision of that
  article for active participation instead of a silent downvote.
  Rename only — `_fork`/`forkable` internals can keep their names,
  this is a label/l10n change (`improveFork` → `improveImprove` or
  similar), not new plumbing.

This was ADR 0034 Context's own target state for attached articles; it
already has both actions. The change is deleting the parallel
free-text path, not building a new one.

## Why

Quick notes compete with comments for the same "quick reaction" use
case, and the tier gate's effect on them is weak: a hidden-tier note
dims to 55% opacity but still renders as a row and is never dropped
from the wire (`community_note_card.dart` `_NoteRow`), unlike
hidden-tier attachments which the backend filters out entirely
(`post.go:1337`). Nothing caps how many distinct notes a post can
accumulate (one per author via 30005's replaceable-kind rule, but
unlimited across authors), so the feature degrades toward comment-spam
under flooding instead of toward silence. Folding everything into the
article path gets the hard filter for free and point the reader at
"go fix the article" instead of "leave a drive-by opinion."

## Known loss: per-quote anchoring

Quick notes anchor to an exact selected span of the post's text
(`twitter_post_card.dart:386` `_handleAddCommunityNote`, the
"add context" selection-toolbar action, `buildAnchor`/
`wiki_anchors.dart`). Attached articles are post-level only — no
anchor concept. Removing notes means losing "this specific sentence is
wrong," not just "this post is wrong." Confirmed acceptable; not
re-litigating in this ticket. If it's missed later, re-anchoring would
need to target the *article* to a span, which is new plumbing, not a
revival of 30005.

## Scope

Frontend:
- Delete `frontend/lib/modules/community/widgets/community_note_composer.dart`
  and `community_note_card.dart`.
- `twitter_post_card.dart`: remove `_handleAddCommunityNote`, the
  selection-toolbar "add context" entry point (line ~386), the
  `CommunityNoteCard` render call, and the `communityNotesProvider`
  watch. Keep the existing `postActionImprove` button as the sole
  escalation entry point (already wired to `ImproveSheet`).
- `community_note_provider.dart`: drop `CommunityNotesController`/
  `CommunityNoteView` and the `communityNotesProvider` family, or trim
  to whatever `ImproveSheet` still needs (it doesn't use notes today —
  check before deleting the file outright).
- `backend_endpoints.dart`: drop the note create/list operation
  constants once nothing references them.
- Rename `improveFork` → an "Improve" label in l10n (both locales,
  per `.scratch/i18n` convention) and swap the `call_split` icon for
  something that reads as "edit" rather than "fork" (design doctrine:
  token icon, no raw colors).

Backend (`backend/pkg/v3/modules/community/community.go`):
- Remove `KindCommunityNote`/30005, `checkTargetNote`, `noteFromEvent`,
  the note branches of `create`/`handleList`/`handleVote`/
  `checkExists` (lines ~305, 362, 388-389, 449, 823, 916 — grep
  `checkTargetNote`/`KindCommunityNote` for the full set), and the
  note subscription filter in the kind-30005 branch.
- `repository.go`/`sql/notes.go`/`schema.sql`: drop note storage once
  nothing writes/reads it. Check `ListCheckVotes` doesn't assume notes
  exist as a target type elsewhere.
- `network/bootstrap.go`, `watermark.go`, `graphscope_test.go`: drop
  the kind-30005 subscription/watermark wiring.
- `docs/adr/0023-custom-kinds-registry.md`: retire kind 30005 from the
  registry (mark retired, don't reuse the number).

hyfsim:
- `backend/pkg/hyfsim/report.go`, `relayverify_test.go`: debunker
  personas currently drive quick notes as part of the fact-check
  simulation (ticket 08's hyfsim-driving work) — repoint them at
  attaching/forking articles instead, or drop the persona behavior if
  no article-creation driver exists yet.

Out of scope: tier math, vote weighting, cross-camp gate — all
untouched, they already operate on attachments correctly.

## Open question

Does `community.go`'s `checkTargetAttachment`-only world still need
the `checkKey`/`target` discriminator at all, or does dropping notes
let `target` collapse to a constant and simplify the tally code? Worth
a look once the note branches are actually gone, not a blocker for
this ticket.

## Comments

Implemented. Backend: `community.go` lost `KindCommunityNote`,
`handleCreate`/`handleList`, `NoteVerdict`/`ListRequest`/`ListResponse`/
`CreateRequest`/`CreateResponse`, `noteFromEvent`, and the kind-30005
subscription; `handleVote`/`checkExists` collapsed to the
attachment-only path. `checkKey.target` and `CheckVote.Target` were
**kept rather than collapsed** (the open question above) — removing
the field would have meant a schema migration for the `check_votes`
table's `target` column for no behavioral gain, since nothing but a
defensive filter (newly added in `checkVerdictsWith`, guarding against
a lingering pre-ticket "note"-target row) reads it now. Storage:
dropped `community_notes` (schema.sql + sqlc queries, regenerated),
`CommunityNote` type and its two `NoteRepository` methods. Kind 30005
marked retired in ADR 0023's registry (row kept, not deleted).
`docs/ERD.mmd`/`ERD-notes.md`, `API.md`, `frontend/BACKEND_API.{md,json}`
regenerated via their documented generator commands.

Frontend: deleted `community_note_composer.dart`, `community_note_card.dart`,
`community_note_provider.dart` (nothing else depended on it).
`twitter_post_card.dart` lost `_handleAddCommunityNote`, the
`_selection` field, and the SelectionArea's custom "add context"
context-menu item entirely (not just the note call) — `SelectionArea`
itself stays, now just for copy, since nothing else needed the custom
menu. `backend_endpoints.dart` dropped `communityCreate`/`communityList`.
`improveFork`'s l10n *string* was renamed `"Fork"` → `"Improve"` (the
*key* was deliberately left as `improveFork`, cheaper than a key
rename across both ARB files + generated code for a label-only change);
its icon moved from `call_split` to `edit_outlined` (matching
`wiki_article_screen.dart`'s own edit icon). Deleted
`community_note_vote_test.dart` and `community_note_author_feedback_test.dart`
(both entirely note-scoped); updated `improve_sheet_test.dart` for the
renamed label/sentence.

**Found during the sweep, not in the ticket's original scope, all
fixed**:
- `backend/pkg/v3/demoseed/scenario.go` drove the demo account's seed
  content through `community.create`/`vote target:"note"` — the demo
  seed test (`TestDemoSeedCreatesBootableIdempotentSlot`) was failing
  before this ticket's backend changes even landed. Rewired: bee's
  pasteurization article (already attached by `demoName`) now carries
  the showcase-post votes directly; a second check (bee attaching
  dee's own foraging article to dee's post) replaces the old
  second "note" so the demo still shows two checked posts.
  `seed_community_test.go` rewritten against `post.getContext` instead
  of `community.list`; `seed_counters_test.go`'s `attachedChecks` pin
  moved 1 → 2.
- `backend/pkg/hyfsim/brain.go`'s `checkMarker` built a
  `"[community checks: ...]"` prompt marker from `community.list` for
  every LLM persona's observation, plus two action-menu lines taught
  personas the `community.create` / `vote target:"note"` verbs.
  Removed `checkMarker`; rewrote the vote action-menu line to the
  attachment shape only and dropped the `community.create` line.
- `backend/pkg/hyfsim/factcheck_test.go`'s `TestBrain_ObservationRendersCheckMarkers`
  and `TestFactChecks_Report` both drove notes and asserted the
  removed divergence metric and marker text — updated to the
  attachment-only flow, divergence assertions removed.
- `backend/pkg/hyfsim/forcing_test.go`'s
  `TestResolveCheckFieldsBackfillsArticleDTag` created an incidental,
  unused note — removed.
- `backend/pkg/hyfsim/relayverify_test.go`'s cross-hub asymmetry probe
  used a community note as its "non-post kind" example; repointed at
  a check vote (kind 8823) on an attachment, reading the no-fan-out
  assertion through `post.getContext`'s tally instead of
  `community.list`.
- `backend/pkg/hyfsim/report.go`'s `FactChecks.Divergence`/`CheckSplit`
  metric and its `## Fact checks` markdown section **only ever worked
  for community notes** — a federated check under one author identity,
  independently tallied per viewer. An attachment's tier is likewise
  computable per-viewer in principle (the tally math doesn't care
  whether the viewer personally attached anything), but the only wire
  read exposing a tier (`post.getContext`) filters to attachments the
  viewer has locally — so there's no drop-in replacement without new
  plumbing. Removed the metric rather than inventing one; `CheckReach`
  (which already had an attachment path) and `RevisedNotifications`/
  `WikiActivity` are untouched.

**Follow-ups left open, not done here**:
- Per-quote anchoring loss (noted in the ticket body above) — confirmed
  accepted, not revisited.
- The ticket-10 "dissenters approving" author-feedback line
  (`checkTally.dissentersApproving`, ADR 0034 deliverable 3) has no
  attachment-side read path — `NoteVerdict.DissentersApproving` was
  its only wire exposure, and `ContextEntry`/`AttachmentVerdicts` never
  carried it. The backend computation is left in place (dead code,
  zero behavioral risk) rather than deleted, in case a future ticket
  wants to wire it onto `ContextEntry` instead of removing the
  ticket-10 feature outright.
- The verdict-divergence report metric (see above) has no
  attachment-side equivalent; would need `post.getContext`-independent
  per-viewer tally reads if wanted back.
- `docs/ERD.excalidraw` (the hand-maintained diagram companion to
  ERD.mmd) still visually shows a `community_notes` table — not
  regenerated, no generator exists for it, and no test gates its
  freshness (only `ERD.mmd` is checked). Left stale.
- `backend/cmd/hyfgraph/extract.go`'s `community.create` graph-edge
  case was left in place deliberately: it is a log-analysis tool over
  past run artifacts that may still contain `community.create` acts
  from before this ticket, not a live code path.
