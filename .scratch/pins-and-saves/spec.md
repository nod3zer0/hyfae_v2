# Pins and saves - grilling record (settled 2026-11-19)

Source: the sweep-fixes grilling session, rounds 2-4. Owner decisions
below are final unless a later session contradicts them.

## The pinned_notes table (ticket 01)

`pinned_notes(note_id, pinned_at, scope, owner, value)` - the
label_suppressions shape, NOT a column on the hot notes table.

- scope `save`: the user saved the post (owner = self, value empty)
- scope `evidence`: a person-flag fan-out item (owner + value record
  WHICH flag owns the pin - the retraction lookup keys on this)

Pinning a note pins its imeta media attachments too
(`MediaBlob.SetPinned`) - an evidence post whose image was LRU-evicted
is evidence with a hole in it.

## The deletion ask (ticket 01)

A kind:5 from a note's author arrives for a PINNED note:

- the deletion is HELD, not applied: the row stays held and served
  until the user answers;
- one notification-centre entry: "the author deleted this post - keep
  it pinned or delete?" with two actions;
- keep: the row stays held and served; the pin records the author's
  deletion attempt (kept-despite-delete stamp);
- delete: the row is deleted; the pin row converts to a tombstone stamp
  (deleted-by-author at T);
- unanswered default: KEEP - the pin stands until the user says
  otherwise ("what you send to internet is on internet"; the node does
  not pretend deletion is guaranteed);
- dedupe per (note id, deletion event id); a re-delivered same event
  never re-asks; a NEW deletion event re-asks only if the earlier ask
  was answered "delete" (nothing left to ask about).

Unpinned notes: the kind:5 honors deletion exactly as today.

## The save feature (ticket 02)

- Card affordance: Save/Unsave; the Saved screen lists saved posts
  newest first, reusing the standard card.
- The Saved screen lives in the new drawer (see ui-redesign/spec.md).
- Saves are LOCAL (this node's store, this user) - no wire kind.
- Saved posts are pins: no auto-purge, and the same deletion ask.
- Owner stance: "we may as well add saving to posts... similar to
  facebook you can return to them later and they also won't get auto
  purged."

## Evidence selection (ticket 03 = moderation-ux 04)

- Picker: a second step in the report sheet - after choosing "author"
  as target, "select what it concerns" opens a full-height sheet
  listing the author's held posts and comments as multi-select rows.
- List source: this node's store, the held rows, newest first.
- Empty selection allowed: the person flag fires alone.
- Fan-out: person flag + one post flag per selected item, same value,
  same reason prose (the sheet's existing per-target fan-out carries
  one prose to every target).
- Cap: 10 - counts ONLY the selected evidence items; the person flag
  itself is outside the cap.
- Required reason: when the report sheet's target is an AUTHOR, submit
  stays disabled until the reason has non-whitespace text. Post and
  media flags keep the optional reason (UI-only; no backend check yet).
- Pins: every selected item is pinned (scope evidence, owner = the
  flagger); retraction unpins - a person-flag retraction unpins all of
  that flagger's evidence pins for it; a per-post flag retraction
  unpins that one item.
- The evidence is servable: other peers discover the ids through the
  fan-out (same labeler + value post flags) and want-list them; the
  pins keep the flagger's node able to answer. Discoverability needs a
  read op over existing rows (labeler+value), no new wire kind.
