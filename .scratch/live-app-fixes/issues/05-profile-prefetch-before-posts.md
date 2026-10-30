# 05: Fetch author profile (picture + name) before rendering their posts

Status: open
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
