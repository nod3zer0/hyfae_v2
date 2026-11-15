# 06 — Network map UI (Flutter)

Status: resolved

## Target

`frontend/` — new surface + route; `docs/agents/design-doctrine.md` binding (tokens, contrast, semantics, screenshot harness).

## Change

New "Network map" destination in the existing navigation menu sheet, backed by the `network.map` op (ticket 05):

1. **Graph canvas**: force-directed layout (simple velocity-verlet, seeded deterministically per relay-ID set) on a `CustomPainter`. Own node fixed; relay nodes sized by observation mass; **state carried by token color + size** (alive `--success`, congested `--warning` + smaller, wiped/dead `--error`, unknown `--muted`) — two signals, never color alone.
2. **Edges**: own connections solid accent stroke; adopted-signal sources opacity-weighted by WoT trust.
3. **Filter rail**: existing tag-chip rail pattern — one tag selected shows only that tag's atlas relays with observation counts.
4. **Relay detail sheet**: tap relay → the scroll-controlled 0.8 bottom-sheet pattern: liveness, latency class, sub-count, NIP-11 facts, verdicts (with scope framing: "wiped this author's content" — never a global claim), own publish targets, contribution readout.
5. **Honesty**: header copy states the map is this node's local knowledge ("what this node knows about the Nostr network") — never a global view claim (ui-ux-principles #2, the tag census's own rule).
6. **Doctrine**: no raw `Color(0x...)` (guard test), token text tiers (labels `textPrimary`, counts decoration tier), `Semantics` labels on nodes and sheet, ≥48dp tap targets, ARB i18n for all copy (`en` + `cs`), no emoji.
7. **Artifact**: new `network_map` screenshot in `integration_test/screenshot_test.dart` (populated fixture: ≥6 relays spanning all four states, ≥2 tags, one adopted-vs-observed pair) — the judgment pass reads the PNG.

## Acceptance

- Screenshot harness produces `frontend/.screenshots/network_map.png`; populated with all state classes (empty map is unjudgable — the notification-center lesson).
- `design_doctrine_guard_test` and `theme_contrast_test` pass with the new surface included.
- Widget test: tapping a relay opens the sheet and renders the scope-honest verdict copy; tapping a tag chip filters the canvas node set.
- Deterministic layout: same fixture → same node positions (seeded), so the artifact is reviewable run-over-run.

## Non-goals

- No pan/zoom gestures in v1 (the fixture fits the viewport; the harness cannot scroll a fitting fixture — recorded lesson).
- No node dragging (layout is computed, not hand-arranged).

## Comments

Resolved in workspace change (2026-11-16), pending the PNG judgment pass (routed to kimi per the owner's instruction — the surface was implemented and its artifact captured with pre-capture state assertions; the visual review of `.screenshots/relay_map.png` is the one open step). Implementation: `modules/settings/relay_map_screen.dart` (renamed from network-map: a pre-existing social-graph map owns that name and its ARB keys), `shared/providers/relay_map_provider.dart`, menu destination `hub_outlined`. Doctrine: HyfaeText/HyfaeColors tokens only, zero fontSize literals, state by color AND size (two signals), flat 48dp tile rail alongside the canvas (the data never requires interpreting geometry), Semantics labels on canvas and tiles, ARB en+cs. Tests: `test/relay_map_test.dart` (5: scope note + tiles, tag filter, scope-honest verdict framing incl. the sheet scroll, honest empty state, payload decode) + `integration_test/screenshot_test.dart` `relay_map` capture. All green.
