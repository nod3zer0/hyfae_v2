# 13: Label retraction (NIP-09 kind:5) + 180-day evidence decay (H5)

Type: task

Status: implemented (backend: post/media label rows carry their source
`event_id` (sqlc regen; every post-label SELECT now selects the table's
full column set so sqlc reuses `db.PostLabel` as the row type), the
`retracted_labels` registry, the `moderation-retractions` kind:5
subscription with the own-author rule and the resurrect guard on all three
ingest routes, the `unflag` op (signed kind:5 naming the original event;
retracting nothing is the unmute no-op), and the 180-day whole-day decay
`labelAgeFactor` on `labelEvidenceFor` AND `voteRowEvidence` (vote ≡ flag
aged; zero timestamps read full strength); frontend: `retractModerationFlag`
helper + the review sheet's retract action on the viewer's own row with
l10n en/cs; tests: the retraction lifecycle fixture (own unflag, foreign
retraction honoring the deletion's e-tags, no-resurrect + re-assert with
the same-second-id subtlety documented, no-op rule) and the in-package
decay pins (400-day, one-day, same-day, undated, aged vote ≡ flag); suites
green)
Design: grilling 2026-11-18 round 1, spec § Moderation hardening.
Audit: [.scratch/audits/2026-11-18-moderation.md](../../audits/2026-11-18-moderation.md) H5.

## Problem

Flags can be neither retracted nor outlived. The op list has
flag/flagPerson/flagMedia but no withdrawal; latest-wins is per
(post, labeler, ns, value), so a flagger who changed their mind can relabel
to another value but never remove one. And label evidence never ages:
rating's author history has a 180-day half-life (rating/decay.go); label
evidence is eternal. A wrong or outdated flag is permanent force; a post
improved via the improve-flow keeps its old flags on the original forever
with no re-review path. The repo already has three retraction precedents
(rating's NIP-09 `ingestDeletion`, kind:8805 alias withdrawal, topic's
re-issue edition) — labels are the odd one out.

## Settled design

**Retraction — NIP-09 kind:5 naming the label event:**
- A flagger retracts their own label by signing a kind:5 deletion whose
  e-tags name the original kind:1985 event id(s); honored exactly like
  rating's `ingestDeletion`: own-author only (a deletion naming someone
  else's event retracts nothing), the row's evidence leaves the next read,
  history is not erased.
- Ingest routes kind:5 through the same subscription family; the
  stale-replay guard extends to retraction ordering (a late-arriving
  original must not resurrect a retracted row).
- Votes cast on a retracted flag PERSIST as facts (owner decision): their
  W/R mass still feeds the row, discounted by voter trust at read. A
  retraction removes the flagger's own contribution, not the conversation.

**Decay — 180-day half-life on label evidence:**
- Per-label evidence mass decays to the read's moment with rating's
  half-life convention (same constant family, re-cut per the codebase's
  "re-cut, don't share" rule). A year-old flag contributes ~1/4 of its
  original mass.
- Decay applies to the flag's evidence before discounting, not to the
  trust opinions themselves (those have their own decay in the engine).

## Changes

- `labels` / moderation ingest: kind:5 handling for label targets;
  `post_labels` / `person_labels` / media rows gain a retracted marker
  (or removal from the active set with history retained — follow the
  rating row pattern).
- The tally reads decayed mass; `Weight` displays the decayed value.
- An `unflag` op (own-label retraction) for the UI; hiddenLog's spec
  "unflag" undo name becomes real here (cleanup listed in the audit's
  mechanical section rides this ticket).

## Edge cases to pin

- Retraction of a label that anchored votes: votes stay, flag's evidence
  gone (ticket 09 interplay).
- Self-labels retract the same way (an author withdrawing their own CW).
- Latest-wins relabel AFTER a retraction: a new label event re-asserts —
  retraction does not poison the (post, labeler) pair forever.
- BoD rows decay too (pseudo-evidence ages with the label).
- Media and person labels: same retraction + decay rule, all three stores.

## Verification

- Retraction removes the flagger's evidence from the next read without
  erasing history; re-delivery of the original does not resurrect it;
  re-flagging after retraction works.
- Decay: an 180-day-old flag's contribution halves per period; fresh flags
  unchanged; the apply/prompt anchors hold for fresh evidence.
- Rating's `ingestDeletion` test pattern replicated for labels.
