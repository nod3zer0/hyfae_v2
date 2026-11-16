# Network map shows every tag

Type: task

Status: implemented — the relay map's tag rail is the union of the
relay atlas and every held, non-blocked census tag.

## Problem

The network map does not show every tag. Some tags known to the node are
missing from the map.

## Required behavior

- Every held, non-blocked, displayable tag with local activity is
  represented in the network map.
- The map's data source and filtering are explicit; no hidden top-N cap
  silently removes tags.
- If density requires virtualization or grouping, every tag remains
  reachable (visible, scrollable, grouped, or behind an explicit
  "more"), never dropped by accident.
- A missing tag must be diagnosable from its upstream op response.

## Acceptance

- Fixture with tags beyond the current render cap exposes them all in the
  rendered/grouped map state.
- No regression test asserts a fixed tag count as the full map.
- Visual check confirms no silent truncation.

## Comments

## Implementation

- `relayMapTagChips(map, census)` in `relay_map_provider.dart` is the
  one chip source: the `relay.map` atlas rows first, then held census
  tags the atlas does not name. Blocked rows and zero-activity rows stay
  out; there is no top-N slice.
- `RelayMapScreen` watches `tagCountsProvider('')` and renders that
  union. Selecting a held tag with no atlas relay is an honest empty
  slice, not a missing tag.
- The horizontal rail keeps every chip reachable by scrolling; the widget
  test scrolls to the last held tag.

## Verification

- `flutter test test/relay_map_test.dart` — the unit test proves 12 held
  census tags all join the atlas chips and the blocked row does not; the
  widget test scrolls the rail to `#held-11`.

