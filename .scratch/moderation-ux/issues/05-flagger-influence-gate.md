# 05: Flagger influence gate — local, hard, per-tag

Type: task

Status: implemented (backend: flagger_exclusions storage, gate in tallyLabelsWith/labelContribution + community_tags + media automation + person/media splits + inbox Excluded field, setFlaggerExclusion op; tests flagger_gate_test.go); friendFlags surface gated too; inbox `excluded` rendered as a row caption in the notification center)

## Settled design (grilling 2026-11-17, spec § Settled)

A flagger-specific exclusion: when excluded, a flagger's labels
contribute **zero evidence** everywhere labels are weighed. Nothing
else about the person changes — their posts still rank, their content
is untouched, their flags still *render* (badges), they just stop
acting. Reverse is symmetric: re-enabling resumes normal computation
on the next read (the per-read rule), held labels and vote history are
untouched facts.

## Problem

Nothing in the tally paths consults any ignore set today
(scouted 2026-11-17). `rating.setTrust` on the flag axes is not a
disable: lean-0 writes are pruned absence, and `labelContribution`
takes the higher-belief of the overall leg and the `flag` leg, so
demoting one leaves the other; only strong *negative* evidence zeroes
the contribution, and that leaks into every other surface reading that
trust. The owner's "disable/enable" needs a hard gate.

## Storage

Local-only table beside the mute precedent's local table
(`blocked_people`), NOT the kind:10000 publication (owner: exclusions
are never published; ticket 08 takes mutes local too):

```
flagger_exclusions (
  labeler_pubkey TEXT NOT NULL,
  tag            TEXT NOT NULL,   -- '' = everywhere
  excluded_at    INTEGER NOT NULL,
  PRIMARY KEY (labeler_pubkey, tag)
)
```

Protected local state (curated choice + evidence preserving it), not
refetchable cache. Delete row = re-enable.

## Gate points (all of them, one rule)

- `labelContribution` (moderation.go:1014) — return zero evidence,
  weight 0, when the labeler is excluded globally or for the moderated
  post's primary tag. `tallyLabelsWith`/`FeedEffects` inherit it
  (single-pass rule holds).
- `handlePersonFlags` + `handlePersonFlagInbox` — excluded flagger's
  labels land on the untrusted side (and the inbox row shows the
  excluded state; person labels never act, but the *trusted* side is
  what the badge presents).
- Media trusted split (media_label.go) — same rule: excluded flagger's
  media flags go untrusted, so their per-attachment blur/feed
  exclusion stops.
- Benefit-of-doubt: exclusion zeroes it too (the gate is checked
  before the BOD branch).

Edge cases to pin in tests: excluded flagger still votable (inbox
Agree/Disagree stay live — exclusion stops influence, not the
conversation); exclusion of self is meaningless (self labels are
trusted outright before any gate — keep that precedence); tag-scoped
exclusion uses the same primary-tag resolution as the domain leg
(`postPrimaryTag`), and the empty-tag post gets only the global gate.

## Ops

- `moderation.setFlaggerExclusion {labeler, tag, excluded}` — tag
  empty = everywhere. Response echoes the resulting exclusion state
  for the labeler (the full set), so the UI can reconcile in one call.
- Exclusion state rides the reads: `flaggerRoster` /
  `flaggerDetail` (ticket 06) carry per-flagger excluded tags; the
  inbox row carries `excluded` for its flagger.

## Verification

- Engine tests: excluded flagger contributes zero evidence at every
  gate point; per-tag scope respects the domain leg's tag resolution;
  re-enable restores the pre-exclusion tally on next read.
- Existing tallies for other flaggers unchanged by one exclusion.
