# moderation-standing

Owner direction (2026-12-03, VRChat moderation study): keep fast removal
scoped to personal WoT, add the structural sybil-cost floor, add a role
vocabulary (vouch / listen / excluded), and never let any of it touch
feed ordering. The decision record is
`docs/adr/0055-moderation-standing-structural-axis-and-roles.md` — read it
first; this spec only slices the work.

## What already exists (do not rebuild)

- Person flags act on feeds: `person_block.go` (`FeedAuthorsFlagBlocked`,
  `personTallyApplies`, `personContribution`), reached from the feed via
  `authorQuarantine` (`post.go`), plus the sender-standing ingest gate
  (`post.go`, `blocked_sender_test.go`).
- Acting values are enumerated (`PersonBlockValues`); unknown values stay
  badges.
- Cross-camp gate (`moderation.go` `crossCampGate`) already keeps a
  co-voting ring from acting alone on applied-tier labels.
- Lone-carrier fusion exists (`labelApplyP`): one strongly trusted
  flagger applies outright. Ticket 03 changes this for established
  targets only.
- Flagger exclusions (`flagger_gate.go` `loadFlaggerExclusions`) are the
  one-member role map ticket 04 generalizes.
- Effect prefs (`effect_prefs.go`) are the storage pattern for both new
  settings keys.

## Tickets

01 — first-seen record (ingest side, new local storage)
02 — structural axis in the WoT engine (r-only, slow decay)
03 — structure-scaled carrier rule (person tallies + ingest gate)
04 — role layer in the moderation gate (excluded/vouch, settings kv)
05 — kind 11005 vouch list (wire) + registry row
06 — frontend: role picker, vouch list editor, standing settings
07 — real-person badge (ADR 0041 machinery, new values)
08 — walls: purity pins + hyfsim guided-ring scenario extension

Order: 01 → 02 → 03; 04/05 parallel after 03 (04 consumes the vouch
source 05 publishes); 06/07 after their backends; 08 last.

Blocked-by lines are on each ticket.
