# 12: Applied-hide transparency + show-anyaway flow (H4)

Type: task

Status: implemented (backend: `label_suppressions` table + repository ops
(sqlc; the firehose comment-only absorption trap worked around), the
`setLabelSuppression` op, `FeedEffects` gating suppressed rows,
`AppliedLabel.suppressed` on both postLabels reads, `hiddenLog` applied-tier
sweep (one shared engine, bounded 100 posts/rows) + suppressions section
with the `unsetLabelSuppression` undo name, `FeedHidden.verdicts` counted
from every effect pass's drop list (moderateUntagged/detachOffTopic/
detachOffTopicSet return hidden ids; discovery wired, shelf intentionally
discard); frontend: `AppliedLabelView.suppressed`, `HiddenFeedSummary.verdicts`
+ the affordance line, hidden-log applied/suppression sections with
show-anyaway and restore actions, and the card's show-anyaway flow (reveal
→ acting rows ask agree/disagree; disagree records the vote AND the
suppression); tests: the end-to-end hide→log→suppress→log→undo backend
fixture, budget and wire decode suites; analyzer clean; a pre-existing
twitter_post_screen overflow flake reproduced on the unmodified main
workspace and left alone)
Design: grilling 2026-11-18 rounds 1–3, spec § Moderation hardening.
Audit: [.scratch/audits/2026-11-18-moderation.md](../../audits/2026-11-18-moderation.md) H4.

## Problem

The applied-tier hide is the strongest thing moderation does, and the only
hiding action with no trace: `FeedResponse.hidden` counts mutes + blocked
tags only (transparency ticket 01 resolution); `moderateUntagged`
(post/post.go:2759) drops hidden posts before the cap with no tombstone,
no count, no log entry. `hiddenLog` lists only the viewer's OWN verdicts.
The viewer cannot ask "why don't I see this post?" and cannot notice a
flagging campaign against an author they follow. The data exists —
`FeedEffects` computed the verdict before dropping the row.

## Settled design

**Transparency:**
- `hiddenLog` gains an applied-tier section: per (post, value) — the value,
  carrier count, their trust (the `postLabels` read already carries all of
  it), link to the post's label detail.
- The feed hidden summary counts moderation-hidden posts alongside mutes
  and blocked tags.

**Show-anyway flow (owner verbatim: "show anyway and then ask if you
agree/disagree with hide"):**
- The tombstone/log affordance reveals the post and prompts
  agree/disagree on the acting flags (kind:8825, one vote per acting
  (post, value) row — fan-out, the ticket-04 pattern).
- **Agree = keep effect**: the current effect stands — a hidden post
  re-hides after the prompt, a blurred one stays blurred. The vote's R
  mass feeds the row (ticket 09).
- **Disagree = suppress + vote**: the disagree publishes (W mass for
  everyone) AND the (post, value) label deterministically stops acting for
  this viewer regardless of the tally — exclusion-gate precedent, now
  per-label. New protected local state: `label_suppressions(post_id,
  namespace, value, suppressed_at)`, local-only, never published, undoable
  from the log. `FeedEffects` consults it before applying any effect.
- The suppression rides `hiddenLog` as its own verdict kind with the undo
  action.

## Changes

- Backend: `hiddenLog` applied-tier section; `FeedResponse.hidden` count
  leg for moderation hides; suppression storage + gate in `FeedEffects` /
  `appliesTally` reads; the show-anyway op fanning the votes.
- Frontend: hidden-content log section; feed summary; the reveal→prompt
  flow.

## Edge cases to pin

- Suppression survives tally changes (a later agree-flood re-applying the
  label must not un-suppress — the local verdict is deterministic).
- Kill-switch off: effects stop, suppression state persists untouched.
- A suppressed (post, value) that also carries a cw blur the viewer chose:
  the viewer's own cw preference still applies (suppression removes the
  COMMUNITY verdict, not the reader's sensitivity choice).
- Un-hiding reveals the post in the SAME read, not the next app start.

## Verification

- A post hidden by an applied spam tally produces a hidden-summary row and
  a log entry; show-anyway reveals it in-place; disagree suppresses
  deterministically and survives tally shifts; agree re-hides; undo from
  the log restores the tally's verdict.
- Existing hiddenLog/summary tests extended, not re-pinned.
