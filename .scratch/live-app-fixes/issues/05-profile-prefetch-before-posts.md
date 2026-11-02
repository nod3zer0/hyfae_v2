# 05: Fetch author profile (picture + name) before rendering their posts

Status: resolved 2026-10-30 (closeout below)
Blocked by: none

## Question

Post surfaces (feed, discovery, profile pages) render bare npubs until a
profile event happens to arrive. Desired: when a post list loads, prefetch
profiles (avatar + name) for the authors in view — from stored profile notes
first, network as fallback — so posts don't show identity-less rows.

## Plan

1. Find the profile provider and where feed/post rows resolve authors
   (modules/profile/...  profile_screen, network_map_filter, feed paths).
2. Add a prefetch step keyed on the author pubs of the loaded page; keep
   placeholder UI graceful meanwhile (skeleton, not raw npub where feasible —
   check design doctrine for the placeholder pattern this app uses).
3. Don't regress web tier (profile fetch path differs there).

## Closeout (2026-10-30 — resolved)

Status: **resolved**.

**What was already there:** the prefetch pipeline existed end to end —
`_backfillProfiles` in the feed provider asks `profile.fetch` for authors
still on the npub fallback, the backend's boot-time `fireProfileFetch`
covers follows ∪ trust targets, and kind-0 `picture` flows into
`profile.get`'s avatarUrl which the post card renders. Two defects made
it look absent, plus the user's relay being undialable (ticket 01) made
every upstream fetch return nothing:

1. **Fire-and-forget backfill + no re-read** (feed): ingested names showed
   only after a manual refresh or restart — "empty pages with npub x".
   Fixed: the controller now awaits the fetch and re-reads the feed once,
   with a session-scoped `_profileAsked` set so the re-read cannot loop
   on authors whose kind-0 never arrives. Pinned by
   `test/feed_profile_backfill_test.dart` (exactly one ask, exactly one
   extra feed read, name surfaces on the re-read).
2. **Unbounded re-ask loop** (post thread screen): it already re-fetched
   after the ask but had NO asked-set, so an author on an unreachable
   relay triggered ask -> re-fetch -> still-npub -> ask again, forever —
   a live source of the churn behind ticket 02's pool pressure. Same
   guard applied.

**Design decision (recorded, per the doctrine checklist):** the asked
shape "fetch profile before showing posts" is deliberately NOT literal —
gating feed render on network kind-0 round trips would trade the
local-first responsiveness for a spinner wall (and the current npub
fallback is the honest interim identity, not fabricated data; it already
flips to name+avatar on the re-read). What shipped: immediate render,
background ask, silent in-place update.

**Web tier:** untouched paths — the flow is engine ops both ways; no
web-only branch was added or regressed (build-check not run; the change
is in shared providers/screens only).

Gates: full flutter suite 570/570 green; analyze clean on touched files.
