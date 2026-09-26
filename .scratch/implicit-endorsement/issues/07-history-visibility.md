# 07 - Derived-signal visibility in history surfaces

Status: resolved

Blocked by: 01, 02

## Problem

Spec Q5/Q11(b): implicit endorsement signals must be visible. Post cards
get count chips in ticket 02; this ticket covers the history surfaces:
rating history rows (profile history, wot history screen) should mark
derived rows with their source (repost/reaction icon vs compass icon) and
the rating.get read-back should expose source so the frontend can render
it.

## Work

- rating.get (and any history-listing op feeding profile/wot history)
  returns the source field for each row.
- Profile history rows: source icon (compass / repost arrow / reaction
  heart) alongside the existing agreement indicator.
- WoT history screen: same marking on rows.
- The per-person "supports X in tag T" aggregated view (Q5c) remains
  deferred - not this ticket.

## Acceptance

- A derived (repost) row renders with the repost icon in both history
  screens; a compass row renders with the compass icon.
- `flutter test` green.
