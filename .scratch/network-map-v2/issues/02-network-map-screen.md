# 02: Network map screen — the profile-screen graph, real data

Status: done

Blocked by: 01

## Problem

The user wants to *see* the people they know and where they live on
the network: "We need some way to visualize all the people we know
... also to which relays are those users conected (have them as
inbox/outbox) and which are we. We could use the existing graph
that was disabled for moment ... Simmilar to obsidian network view
I imagine." Mid-session clarification: "the graph was originally
in profile screen."

The old graph (removed in ui-rework ticket 25) rendered fake nodes;
the restore is real data over ticket 01's `rendezvous.graph` op.

## What exists (verified 2026-10-11)

- `graphview` 1.5.1 already a dependency;
  `FruchtermanReingoldAlgorithm` (+Configuration) is the
  force-directed layout; the wiki local graph screen
  (`wiki_graph_screen.dart`) is the established GraphView +
  InteractiveViewer + node-builder pattern to copy.
- Profile screen own-view: the follows section (the old graph's
  former neighbour, `profile_screen.dart` around line 385) is the
  entry point; an entry affordance belongs beside/above it.
- `followsProvider`, `identityState` — already on the profile
  screen; the graph provider wraps the new op instead.
- HyfaeColors theme tokens; `pumpLocalizedApp` test harness with
  canned engine responses (the wiki graph screen's test pattern,
  if it has one, plus the twitter compose translations test's
  responses+onSend shape).

## Approach

1. **Provider**: `networkGraphProvider` (AsyncNotifier or
   FutureProvider, the followsProvider shape) — one
   `rendezvous.graph` call, parsed into a `NetworkGraph` model
   (people, relay edges, selfRelays, self). No client-side
   aggregation: what the op returns is what renders.
2. **Model**: `NetworkGraphPerson` (pubkey, name, followed,
   follower, friend status, trust, trustTags, agreement) and
   `NetworkGraphRelay` (url, kind, users). Plain Dart classes with
   equality (filter ticket 03 mutates views, not the graph).
3. **Screen** (`lib/modules/profile/network_map_screen.dart`):
   - `NetworkMapScreen` — pushed route from the profile screen's
     own view; AppBar title (localized); pull-to-refresh
     invalidates the provider.
   - GraphView with `FruchtermanReingoldAlgorithm`, wrapped in
     InteractiveViewer (constrained: false, boundaryMargin, the
     wiki graph's pan/zoom contract). A "re-layout" isn't needed —
     Fruchterman-Reingold settles deterministically per build.
   - **Nodes**:
     - self: accent-filled circle chip, "You" label (localized),
       pinned visual prominence.
     - person: circle chip, label = name or `npub…`-shortened key
       (the old graph's short-key fallback was right; the profile
       screen's `follow.substring` pattern for initials is NOT — a
       pubkey hex initial is noise). Trust shown as node color
       intensity or a ring (map trust [0,1] to opacity/saturation —
       decide at implementation, keep it in HyfaeColors).
     - relay: square/diamond node, label = host part of the URL
       (the scheme noise stays off the label); inbox vs outbox vs
       both distinguished by color or shape. Relays are
       first-class nodes per the user's ask, not edge labels.
   - **Edges**:
     - person -> relay: thin line, the "connected to" fact. Edge
       color follows the relay kind (inbox/outbox).
     - self -> selfRelays: same edge shape, self's own
       connections rendered identically to peers' ("which are we"
       is the same question answered for self).
     - person -> person (follow edges): NOT in v1 of this screen —
       the op returns self's perspective only (followed/follower
       flags), not the social graph between third parties. Render
       the follower/followed fact as a small badge on the person
       node instead. Record this as a deliberate scope line.
   - **Empty state**: zero people — honest empty copy (localized),
     same register as `profileNoConnections`.
   - **Error state**: red inline copy (the followsAsync.when
     pattern).
   - **Tap a person node**: push ProfileScreen(pubkey) (the
     existing route). Tap a relay node: nothing in this ticket (a
     relay detail sheet is follow-up material).
4. **Entry point**: own profile screen, above the follows section
   — a compact preview tile (small graph glyph + count of people)
   or a simple list-tile row; decide at implementation, but it
   must sit where the old graph lived (the user's clarification).
   Other profiles: no entry (the op is self-perspective only).
5. **Strings** (EN+CS, `@` metadata, ICU rules — no apostrophes
   with placeholders): networkMapTitle, networkMapEmpty,
   networkMapYou, networkMapRelayInbox/Outbox/Both, networkMapYou,
   networkMapLoadFailed, networkMapPeopleCount (ICU plural),
   profileNetworkMapEntry (the tile's title/subtitle).
6. **Tests** (the pumpLocalizedApp harness, canned
   `rendezvous.graph` response):
   - the provider parses the canned response into the model
     (people, relays, selfRelays);
   - the screen renders self + people + relay nodes with labels
     (find by node label text);
   - tapping a person node opens the profile screen
     (mock navigator or route assertion, the established pattern);
   - empty state renders honest copy;
   - the entry tile on the own profile opens the map; absent on
     other profiles.
   - l10n guard: all new copy behind AppLocalizations (the
     leftover-literal guard test enforces this anyway).

## Acceptance

- Own profile -> entry -> force-directed network map: self,
  followed/trusted people (labeled, trust-tinted), their
  inbox/outbox relays, own relays; pan/zoom works.
- Tap-through to profiles works; empty and error states honest.
- Full frontend suite green; analyze at the 10-info baseline.

## Comments

- Implementation deviations from the approach, all discovered while
  testing:
  - **Radial layout, not Fruchterman-Reingold.** Two deal-breakers
    with graphview 1.5.1's force-directed algorithm: (a) it seeds
    node positions from an unseeded `Random`, so the same graph
    jumbled differently on every open; (b) with the default force
    constants, its equilibrium distance is smaller than the node
    chips — connected nodes collapse onto each other and steal each
    other's taps (hit the tap-through test as an overlap between
    self and a person). Seeding `rand` fixed (a) but not (b), and
    retuning the constants is fighting the library. The map now
    uses a custom `_RadialLayoutAlgorithm` (implements graphview's
    `Algorithm`): self at center, people evenly on a ring, each
    relay on an outer ring at the angular mid-point of its users —
    a person sits visually next to their relays, a shared relay
    between its users, the same graph always renders the same
    picture. Deterministic, no overlap, no tuning.
  - **Self-to-person edges.** Every person in the people set gets a
    self edge (the set's definition is "known by follow or trust").
    Also required for correctness: graphview's
    `getVisibleGraphOnly()` builds the layout graph from edges
    only — an edge-less node is never positioned, and an
    all-isolated graph crashes `positionCluster` on an empty
    cluster list. A relay-less person stays on the map through
    their self edge.
  - Person label fallback is the pubkey's first 8 hex chars, not
    `npub`-shortened (the op returns hex pubkeys; the parse keeps
    what the op gives).
