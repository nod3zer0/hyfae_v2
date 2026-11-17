# 07: Profile Moderation tab

Type: task

Status: done (profile screen Moderation tab embedding the shared detail body, viewer-only, tested)

## Settled (owner, grilling round 2)

"This should also be shown in the profile detail in new moderation
tab" — the flagger detail view (ticket 06: their cast flags, per-flag
effect on this viewer, master + per-tag switches) is embedded in the
Shelf profile screen as a new Moderation tab, for the viewed person.

## Shape

The profile screen already tabits its surfaces (Reputation tab
precedent, profile_screen.dart). New tab = ticket 06's detail body
keyed on the profile's pubkey, so the relationship "this person's
flags on me" is inspectable at the place you meet the person — same
widgets, same provider family, no second implementation.

## Notes

- The tab is the *viewer-relative* view (their flags acting on me, my
  votes, my exclusion state) — consistent with the trust-surfacing
  decision that viewer-relative presentations are the default on
  other profiles.
- Empty state when this person has never flagged anything this node
  holds: honest, one line, no skeleton.
- Reuse detail provider (`FutureProvider.autoDispose.family` keyed on
  labeler) — profile embed and roster detail push share it; exclusion
  toggles invalidate both (same family key).
