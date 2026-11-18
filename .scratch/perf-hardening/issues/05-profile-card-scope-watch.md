# 05: Profile patches rebuild the card scope, not the screen

Type: task
Status: open

`twitter_feed_screen.dart:422` watches `authorProfilesVersionProvider`
at SCREEN scope: every profile patch rebuilds the whole feed screen.
The version watch moves into the card/avatar widget scope; the
screen-level watch is deleted. Care: the identity gate re-runs on the
same tick (identity-presentation tickets 01/02) — the gate's deferred-row
appearance must survive the scope move (verify against the
identity-presentation suites).

## Verification

- The identity-presentation and avatar fixtures stay green.
- A patch rebuilds the affected cards, not the screen scaffold.
