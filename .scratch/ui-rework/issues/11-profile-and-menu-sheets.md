# 11: Profile rework and menu sheet

Type: task
Blocked by: 01, 02

The sketched profile (166×843, with sections for expertise/tags per the
sketch's tag-expertise block) and the sketched menu sheet (the "hamburger"
sheet with destinations and settings entries). Per the map's decision
(Q7), **profile expertise is viewer-relative and local** — the expertise
shown on a profile is computed from the viewer's own trust data, not
published by the profile owner.

## Scope

- Profile screen per sketch: header, expertise/tag sections computed
  viewer-relative (from the viewer's tag-scoped trust data for that
  author — ADR 0008's per-tag trust), content tabs.
- Menu sheet per sketch: destinations, settings entries. Per Q2, the
  sketch is authority for covered surfaces, but the 5-destination shell
  survives underneath — the sheet maps onto the existing destinations
  (bazaar, wiki, trust, notifications, profile), with room for
  twitter+wiki integration depth per the map's twitter/wiki-are-core note.
- Viewer-relative expertise must never be presented as objective: the
  principle (ui-ux-principles) that trust is viewer-relative carries —
  no global reputation score rendering anywhere.

## Done when

Profile renders with viewer-relative expertise sections and content tabs;
menu sheet opens with the mapped destinations; tokens from 01.
