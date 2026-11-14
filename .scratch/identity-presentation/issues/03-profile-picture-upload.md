# 03: Profile picture upload

Type: task

Status: open

Blocked by: none

Owner note (2026-11-14): "you cannot currently upload your profile
picture."

## Problem

The profile editor sets name/description (kind-0), but there is no
avatar upload: no picker, no media.put fan-out, no `picture` field
written into the kind-0 event.

## Scope

- The composer's attachment picker flow, pointed at the avatar: pick
  → `media.put` (which already fans out local + Blossom when
  configured) → write the returned URL into the kind-0 profile event's
  `picture` field → publish.
- The avatar renders through the existing kind-0 ingest path
  (`nodes.avatar_url`), so the feed, profiles, and people rows pick it
  up with no new plumbing.
- Circle-crop or any fancy editing is out of scope; the platform image
  picker's output goes up as-is.

## Acceptance

1. A user can set an avatar from the profile editor on mobile and
   browser tiers.
2. The kind-0 event carries the resulting URL in `picture`; other
   clients render it.
3. An upload failure leaves the old avatar standing and says so.
