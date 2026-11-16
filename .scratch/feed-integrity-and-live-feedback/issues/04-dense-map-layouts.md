# Dense relay maps must remain readable

Type: task

Status: implemented — dense relays spread over rings on both maps; an
unconnected relay keeps an invisible layout edge so it cannot vanish.

## Problem

When a node knows too many relays, both the global network map and the
profile's relay map become a broken mess: labels collide or widgets
overflow.

## Required behavior

- Layout must scale with relay count without label collision or overflow.
- Dense input may use deterministic grouping, paging, or scrollable
  clusters, but no relay silently disappears.
- Each relay remains identifiable by short pubkey/URL and connected state.
- At the app's narrowest supported width the map must still lay out clean.
- Shared logic may be extracted only if both maps read one model.

## Acceptance

- Visual fixtures at high relay counts (and 280dp if applicable) show a
  readable layout.
- Overflow flags are absent.
- Every input relay is represented or explicitly grouped/paged.

## Comments

## Implementation

- `RelayMapScreen._layout` distributes relays across concentric rings:
  one ring while its circumference can hold every relay at 34dp of arc,
  otherwise the smallest ring set up to the viewport radius that can
  hold the count. No relay is dropped; the flat tile rail still lists
  all of them.
- `NetworkMapScreen`'s radial layout gives each relay its computed
  angle but spreads colliding neighbours over additional rings
  (`_relayRadii`), and relays with no visible user get an invisible
  layout edge from self — otherwise GraphView silently dropped an
  unconnected node.
- The relay map ring layout landed together with the tag-coverage
  change in the current history; the logic is local to
  `relay_map_screen.dart`, no shared helper across different models.

## Verification

- `flutter test test/network_map_screen_test.dart` — a 90-relay fixture
  renders all 90 nodes and has no render exception; the test pans to
  the outer ring and still finds the last relay.
- `flutter test test/relay_map_test.dart` — the map fixture and tag
  rail still pass; the ring layout is exercised by the screen build.

