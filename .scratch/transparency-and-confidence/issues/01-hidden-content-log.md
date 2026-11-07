# 01: Hidden-content transparency — the log and the affordances

Type: task
Status: resolved 2026-11-07
Blocked by: (none — but the media-flags-02 section and the M1
flood rows have follow-in wiring; see Acceptance)

Implements `.scratch/transparency-and-confidence/spec.md`
ticket 1: everything hidden by the user's own verdicts is
visible, explained, and reversible.

## Backend

- New read op (moderation or a small transparency section on the
  module that owns each verdict's data — recommendation:
  `moderation.hiddenLog`): one response listing, per verdict kind,
  what the user's verdicts currently exclude:
  - muted authors (from blocked_people, with muted_at)
  - blocked tags (from blocked_tags, with each tag's blocked_at
    and, where the tombstones table names notes kept out by it,
    the count — post.tombstone's own data)
  - (follow-in) media-flag-excluded hashes once media-flags 02
    lands: each excluded hash, the flag (namespace/value), and
    the flagger — the label store already carries all of it; the
    op's job is joining it to the exclusion decision
  - (follow-in) collapsed notification floods once M1 lands: one
    row per source that hit the budget
- Each row carries its undo action name (unmute / unblockTag /
  unflag) so the frontend wires one-tap reversal; no new write ops
  — the existing undo ops are the whole point (one surface, one
  source of truth).
- The feed responses gain a hidden-count companion: wherever a
  read filters (tag feeds' excludeMuted, blocked-tag SQL filter,
  the mute gate's read half), the response reports how many held
  rows the verdicts removed and at what granularity the surface can
  expand ("3 by mutes, 2 by blocked tag #x"). Shape decision for
  implementation: a `hidden` summary object on FeedResponse vs a
  separate query — prefer the summary object, one read, the count
  rides the same snapshot.

## Frontend

- The hidden-content log screen: sections per verdict kind, each
  row = what was hidden, why, whose verdict, one-tap undo.
  Reachable from settings (a "what am I hiding" row) and from
  every inline affordance.
- The inline affordance: a minimal "N posts hidden" row at the
  end of each filtered feed section (the blocked-tag tombstone's
  visual language), tappable → expands to the summary → links
  into the log screen for the undo.
- Tombstones (blocked tags) link into the log screen's tag
  section; mutes stay tombstone-less per the recorded ticket-01
  decision — their surface IS the log.

## Acceptance

- Muting two authors, blocking one tag, then loading a tag feed:
  the hidden summary reports the right counts, the log lists all
  three verdicts with reasons, unmute/unblock from the log
  reflects immediately in the next feed read.
- The blocked-tag tombstone flow still works unchanged and now
  deep-links the log.
- No new write path: every undo is the existing op.

## Tests

- Go: hiddenLog reads back every verdict kind present (mutes,
  blocked tags + tombstone counts; the follow-in kinds assert
  inert until their features land); the feed hidden-summary count
  matches excludeMuted/SQL-filter removals; undo from the log is
  the existing op (no drift).
- Dart: the log screen renders sections with working undos; the
  inline row appears on a filtered feed and links to the log;
  tombstone deep-link.

## Out of scope

- Media-flags 02 exclusions and M1 collapsed floods: the op's
  follow-in wiring is specced but those features' own tickets own
  their half of the join.
- Community tags (ticket 02), the confidence pack (ticket 03).

## Resolution — 2026-11-07

- Added read-only `moderation.hiddenLog`: SQL-backed mute timestamps,
  blocked-tag timestamps and tombstone counts, with the existing
  `unmute`/`unblockTag` names on each row. Lightweight repositories retain a
  timestamp-less fallback; no write operation was added.
- Added `FeedResponse.hidden` to All, author, tag, multi-tag and discovery
  reads. Mute evidence counts distinct held rows removed by the current read;
  multi-tag match-all and exclusion predicates apply to those rows too.
  Blocked-tag rows count surviving tombstones only, never unobserved remote
  content. Disabled media-flag automation and M1 floods remain follow-in work.
- Added the settings-linked hidden-content screen and its existing-provider
  undo actions, expandable end-of-feed summaries for every feed provider, and
  blocked-tag-section navigation from both the inline row and the retained
  tombstone rescue flow. English/Czech resources and generated API artifacts
  are included.

Verification:

- `go test -tags sqlite_fts5 ./pkg/v3/...` — all v3 packages passed.
- `flutter test` — 739 tests passed.
- Focused Dart analysis — no issues.
- `backend_contract_conformance_test.dart`, `design_doctrine_guard_test.dart`,
  `theme_contrast_test.dart`, and `relative_time_localization_test.dart` also
  passed within the full suite.
- Browser/desktop rendered appearance, responsive layout, canvas accessibility
  and target geometry were not measured here; widget interaction tests alone
  are not visual approval.
