# 06 - Frontend viewport-computed page size

Status: resolved

Blocked by: (none)

## Problem

Spec Q13/Q20 (user's freeze follow-up): the frontend should never ask for
more posts than fit the screen plus a buffer (e.g. 15 fit -> ask 20), and
when the user nears the scroll end, ask for the next page of the same
size. Today providers send a fixed 'limit': 50.

## Work

- Shared helper (e.g. in a feed/page-size utility or a provider): compute
  page size = ceil(viewportHeight / minCardHeight) + buffer(5), clamped
  sane minimum (10) - backend hard ceiling (100) already clamps the top.
- All feed providers (friends, tag, discovery) use it for initial load
  and backfill pages instead of the fixed 50.
- The existing scroll-listener + backfill-want machinery
  (twitter_feed_screen.dart _onScroll, 300ms debounce, 200px edge) stays;
  only the requested amount changes.
- Cards in the feed already have varying heights - use a conservative
  minCardHeight estimate; exactness is not needed, the buffer absorbs it.

## Acceptance

- Page size observed to scale with screen (small window asks fewer, large
  asks more) in a widget test or at least verified by manual run.
- `flutter test` green.
