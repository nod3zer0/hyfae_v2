# 03: Profile picture upload

Type: task

Status: done - the second pass (2026-11-14) landed the full avatar identity ladder: cid/sha256 through the kind-0 plane, AvatarWidget resolution, the camera-badge editor door.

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

## Done (2026-11-14, second pass — the owner's parity correction)

> Uploading profile images did not work ("upload returned no mirror
> url") and the URL field was confusing.

The avatar now rides **the same ladder post attachments ride** — the
identity is the attachment (cid/sha256 always; the Blossom mirror URL
only when a server took the upload):

- **Backend**: `Metadata` (the kind-0 JSON), `SetRequest`,
  `GetResponse`, `social.Node`, the nodes table (+ensureColumns
  migration), and the profile.updated live-patch payload all carry
  `avatar_cid`/`avatar_sha256` alongside `picture`. Ingest parses
  them, Get returns them, standard clients still read `picture` alone.
- **Frontend**: `AvatarWidget` gains `avatarSha256`/`avatarCid` — when
  the URL is empty but the identity is set, the bytes resolve through
  the media plane (`resolveRenderable`: local → P2P → HTTP), tier-split
  Image.file/Image.memory, unreachable settles on the person glyph.
  The editor's picker stores the full identity (never errors on a
  missing URL); the URL TextField is REMOVED (the owner: confusing) —
  the camera badge on the ring is the one door.
