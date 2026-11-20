# 02: Avatar-aware feed render — wait briefly, then refresh live

Type: task

Status: landed

Blocked by: 01

## Problem

Feed cards render before profile pictures/names are fetched; opening a
profile loads them, but the feed keeps stale placeholders until it is
closed and reopened. The owner's sequence: first open → npub wall;
open profile → picture+name load; back to feed → still npubs.

## Desired behavior

1. **Brief wait at render time**: the feed request kicks off (or
   joins) profile fetches for the page's authors and waits a bounded
   moment (sub-second, like the 4s-dialog/short-timeout precedents)
   for them before rendering — most land, the rest render the
   name-only form.
2. **Pictures only after failing to fetch are shown without them**:
   a card never renders a picture it does not have; the fallback mark
   stays until the fetch resolves or fails.
3. **Realtime refresh without reopening**: when a profile fetch
   lands (engine event or provider notification), the visible feed
   rows for that author update in place — the engine already emits
   profile events on the standing subscription; the feed provider
   needs to listen and patch rows by author, not rebuild the page.
4. No per-row spinner churn: one refresh pass per author per page,
   deduped.

## Notes

- The engine's `profile.fetch` op and the boot-time followed-author
  kind-0 backfill exist; the missing half is the feed-side render
  contract + the live patch path.
- Feeds are lists of `PostWithEngagement`; the patch key is author
  pubkey, matching rows and updating `name`/`avatarUrl` in place.

Status: landed - the 600ms bounded wait + the failure stamps + the live patch via the profile.updated channel (grilling 2026-11-20).
