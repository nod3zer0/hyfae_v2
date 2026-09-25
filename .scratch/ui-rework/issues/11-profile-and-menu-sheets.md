# 11: Profile rework and menu sheet

Type: task
Status: resolved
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

## Answer

Status: resolved

**Viewer-relative expertise (the profile half).** The ticket's Q7 rule —
expertise is computed from the viewer's own trust data, never published
by the owner — maps onto an existing wire read: `rating.history` with
the `person` filter (this node's own ratings of that author's posts,
each row carrying agreement/quality/tags). New
`expertise_provider.dart` aggregates those rows per tag in Dart (mean
quality, count, count-ordered) — the aggregation is deliberately
client-side, the viewer's own computation over the viewer's own
ratings. The other-user reputation tab's honest-empty-state is replaced
by `_ExpertiseSection`: tag rows with `x/5 · n rated`, a header that
states the frame in plain words ("Your own view... Never an objective
reputation"), an unrated author reads as empty-not-zero, and no global
reputation score is rendered anywhere. The own profile's tab is
unchanged (own history, ticket 03's surface).

**Menu sheet (the hamburger half).** New `shared/widgets/
menu_sheet.dart`, mounted in the feed's top chrome next to search.
Two groups, token-styled:

- destinations: feed (closes the sheet — the bottom bar's own tab),
  wiki, bazaar, chat, **notifications** (the notification center had no
  shell entry point before this — `NotificationBell` was unreachable
  from the nav shell), profile, trust history.
- settings: settings, node status, swarm.

Per Q2 the 5-destination bottom bar survives underneath: the sheet
pushes screens onto the stack (a router, not a second navigation
system), it does not switch the bar's tabs.

**Tests:** `expertise_provider_test.dart` (per-tag aggregation with
count ordering and mean quality; unrated = empty). 126 frontend tests
pass, analyzer at the 10 pre-existing infos, debug APK builds.

**Noted, not blocking:** the profile header/posts tabs are untouched
beyond the reputation tab's copy — they were reworked by earlier
tickets' token passes and the sketch's remaining profile surface
(bio, header art) has no backing data on the wire (no profile-publish
op exists anywhere; a nickname/description event kind would be new
backend work, out of this effort's scope).
