# 14: Per-value effect preferences (M5 + Low prefs)

Type: task
Status: landed
Design: grilling 2026-11-18 rounds 1–2, spec § Moderation hardening.
Audit: [.scratch/audits/2026-11-18-moderation.md](../../audits/2026-11-18-moderation.md) M5, Low.

## Problem

Two owner calls converge on one mechanism. (1) The nsfw self-label
wrinkle: an author's own nsfw warning applies at weight 1 and nsfw HIDES
(ADR 0030 re-pin) — warning your own post hides it from every effects-on
feed instead of blurring. (2) Effects today are one kill-switch; the owner
wants per-effect control ("never hide / blur only / ask") and, for nsfw
specifically, a tri-state (owner verbatim: "we should add option to
settings nsfw -> blur, hide, do nothing. Maybe it should also be per feed
so you can create nsfw only feeds").

## Settled design

- A per-value effect preference table in settings: for each acting value
  (nsfw, spam, off-topic/<tag>, cw-*) the viewer chooses hide / blur /
  none. The existing `moderation.cw` blur selection folds in as the cw-*
  rows of this table (one mechanism, not two).
- Global scope in v1. Per-feed overrides — "nsfw only feeds" — are a
  follow-up ticket (deliberately deferred, owner's "maybe").
- The kill-switch (`moderation.effects`) remains the master off; the table
  refines what happens when effects are on.
- `effectFor`'s hardcoded value→effect map becomes the DEFAULT column of
  the table; a viewer preference overrides per value. Self-carried
  warnings need no special carrier-kind rule: the viewer who wants
  self-warnings to blur sets nsfw → blur (owner chose prefs over a
  carrier-kind split).

## Changes

- Backend: settings storage for the table; `FeedEffects` consults it
  after the tally (the blur arm's cw consultation generalizes to all
  values); wire read/write ops.
- Frontend: settings section (moderation), one row per acting value with
  the tri-state; l10n en+cs.

## Edge cases to pin

- Unknown values (badge-only today) stay badge-only — the table lists
  ACTING values; new cw-* values keep their blur default via the cw-*
  prefix rule.
- off-topic/<tag> detach: tri-state maps to detach/none (detach is
  hide-class in the table's terms; "blur" for off-topic = badge-only —
  spell the mapping in the UI copy).
- Empty table = today's behavior exactly (the defaults column).
- Suppressions (ticket 12) and cw unblurred settings migrate into the
  table's semantics without losing their undo affordances.

## Verification

- nsfw → blur setting: an author's self-labeled nsfw post blurs instead
  of hiding in that viewer's feeds; spam → none: applied spam tallies stop
  hiding; kill-switch still overrides everything.
- Existing cw settings tests migrated onto the table; settings UI widget
  tests via `pumpLocalizedApp`.

Status: landed - effect_prefs.go + the settings screen tile (tickets 09-16 batch, 2026-11-19).
