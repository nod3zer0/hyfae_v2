# Empty-tag relay-checking progress

Type: task

Status: implemented — empty tag slices expose a consented network ask
with the relay plan, failure state, and in-place re-read.

## Problem

Opening a tag this node holds no posts for lands on an empty-looking
surface. The reader cannot tell whether the node checked anything. The
owner expects visible progress naming what is being checked, for example
"checking 4 relays", then "this relay…".

## Required behavior

- Empty tag reads must never render as a silent empty state while a
  bounded network check is in flight or can still be started.
- Progress names concrete work: relay count and current relay or hop, not
  a generic spinner alone.
- If an ask needs explicit consent, the consent affordance is visible and
  the UI says what will be asked.
- A failed or timed-out relay is reported as checked/unreachable, not
  silently dropped from the progress trail.
- Completion explains the result honestly: no held posts, versus nothing
  new arrived from the network.

## Acceptance

- A tag fixture with no held posts shows an active progress state.
- The progress state names at least one relay leg.
- The empty state appears only after the local/asked work is accounted
  for.
- Widget test covers the fixture and state transitions.

## Comments

## Implementation

- `_TagAskCard` on the empty tag slice reads `topic.candidates` first,
  falling back to enabled relays from `relay.list`, and names the plan
  as "checking N relays via <first relay>".
- The ask is explicit: `NetworkAskAction.tag` rides the existing
  session-scoped consent dialog before any want-list publish.
- A successful ask broadcasts `tag-range`, marks the query in
  `backfillStatusProvider`, and shows the existing backfill bar plus
  "ask sent; waiting for peers".
- A refused ask reports `networkAskFailed`; the settled/timeout state
  reports "nothing new arrived" rather than spinning.
- `BackfillStatus.completed` for the active query invalidates the open
  tag feed provider, so arrivals re-read the slice in place (ticket 06's
  no-reopen rule for the same surface).

## Verification

- `flutter test test/empty_tag_ask_test.dart` — plan text, consented
  ask, in-flight bar, refused-ask failure copy, and arrival-triggered
  feed re-read all pass.

