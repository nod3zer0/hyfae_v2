# 03: Person-flag inbox — "all flags about people we received"

Type: task

Status: open — needs the grilling round's answers.

## Problem

The moderation module holds person flags (the acting set
harassment/spam/bot/impersonation now blocks at the applied tier), but
there is no surface where the viewer SEES the flags they have
received and makes decisions on them. The owner's scenario: "this guy
was flagged for harassment → block/unblock, agree/disagree" — the
flag arrives as a quiet feed exclusion; the judgement moment is
missing.

## Direction

- A screen or center section listing person flags this node has
  ingested, per flagged person: the values, the flaggers as this
  viewer trusts them (the personFlags split's trusted/untrusted read
  already exists), and the person-block verdict's current standing
  state (blocked-for-you / not).
- Per flag, the decision actions: **agree/disagree** (the existing
  kind:8825 vote — agreeing raises the flagger's flagging-trust and
  applies the label for this viewer; disagreeing lowers both) and
  **block/unblock** (the personal mute — the local-authoritative
  decision that does not wait for any tally).
- Order: unresolved-first (no vote from this viewer yet), then most
  trusted flagger. Cap the list; it is an inbox, not an archive.

## Finding from backend review (2026-11-15)

The settled design's assumption that `moderation.vote` already votes
a person flag does not hold in the current implementation. Its request
requires `postId`; the vote event anchors `e=<postId>`; `applyVote`
loads a post label and stores an `e` target. The person label storage
rows key `(subject_pubkey,labeler_pubkey,namespace,value)` and carry no
event ID. There is also no cross-subject inbox read yet: `personFlags`
requires one known pubkey.

Choose the person-targeted vote identity and storage shape before
building the Agree/Disagree buttons. Reusing an empty `postId` would key
collisions across different subjects and must not be silently shipped.
Mute/Unmute needs no vote protocol work, but is not a complete inbox
without a query across ingested person labels.

## Notes

- `moderation.personFlags` (the read) and `moderation.vote` (the
  action) exist on the wire already; the ticket is the UI plus
  whatever read-shape it needs (likely personFlags extended with the
  viewer's own vote state per flag).
