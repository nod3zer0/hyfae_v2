# 03: kind-0 profile metadata — usernames and avatars

## Status

done 2026-09-29

## Report

The user's report, verbatim:

> another issue is usernames and profilepictures. Not sure if most
> users just dont fill them but all of the users are just short of
> their npub

## Diagnosis

Not users failing to fill anything — three compounding gaps:

1. **No kind-0 ingestion.** NIP-01 profile metadata (kind 0) is the
   standard every Nostr client uses for name/picture/about. The
   backend had zero handling for it: no module subscription, no
   storage. Even a user who set a proper name and avatar in any
   other Nostr client never showed them here.

2. **The frontend fabricated names.** `post_serializer.dart:103`
   rendered every author as `pubkey.substring(0, 8)` — eight hex
   chars — so the feed was a wall of hex stubs regardless of what
   the network knew.

3. **No profile editor.** The settings screen's "Profile Details"
   tile answered with a "Profile editor coming soon" snackbar, so
   this node's own user could not set a name either.

The storage seam already existed but was dead: the `nodes` table
(pubkey + description only) had exactly one user — an engine store
test — so it was free to extend.

## Fix

### Storage

`nodes` gains `name`, `avatar_url`, `updated_at` (the kind-0 event's
created_at) via the house `ensureColumns` data-preserving migration;
`social.Node` carries `Name`/`AvatarURL`; `SaveNode` becomes a
timestamp-guarded upsert (a stale replayed kind-0 cannot roll a
newer profile back), with `Get`/`List` reading the new columns. The
existing `description` column is untouched (an unused legacy field,
not this ticket's concern).

### profile module (new)

`modules/profile` owns the whole kind-0 surface:

- **Ingest**: a module Subscription on kind 0, so
  `engine.SubscriptionFilters()` includes it and the FFI pump's
  global kinds-only sub carries it automatically (kind 0 is not
  post/repost/reaction, so it lands on `otherKinds` — strangers'
  profiles are exactly the point). The handler parses the NIP-01
  metadata JSON (`name`, `display_name`, `picture`), upserts into
  nodes. Self's own echoes are skipped (the same rule follow's
  ingestEdition established: self's row has exactly one writer, the
  commit path — a delayed echo must not race a newer local set).
- **`profile.get`**: one author's stored name/avatar, null-shape
  when absent (the caller falls back to npub).
- **`profile.set`** (self only): writes the local row first (the
  local-commit-before-publish ordering every writer here uses),
  then signs and publishes the kind-0 event on its own goroutine
  (the enqueue-not-send rule follow.publishEditionAsync and
  rendezvous's broadcast both established — a relay-restricted host
  must not blow the frontend's 4s timeout). The event carries the
  full metadata JSON as NIP-01 requires.
- **`profile.fetch`**: authors whose kind-0 we lack, fetched from
  the network (`ConnectionManager.Query`, `FallbackToBootstrap` — a
  cold node with no relay signals still asks the seeds, the user's
  own "benefit of the doubt" rule from ticket 01 applied to
  profiles). Results land through the same ingest parse. Also runs
  from the FFI root at boot for followed authors (the pump's live
  tail only sees kind-0s published after startup; everyone else's
  profile is history the backfill owns).

### Feed enrichment

`attachEngagement` fills each post's `Author.Node.Name/AvatarURL`
from the nodes table (per-author memo across the batch — the same
memo idiom the author-trust walk uses), so every feed carrying
`PostWithEngagement` renders real names with zero frontend protocol
work. The wire shape is `network.Note.Author.Node` itself — no new
field, the frontend serializer just reads two fields it already had.

### Frontend

- `post_serializer.dart` reads `Author.Node.Name`/`AvatarURL` with
  a bech32 npub fallback (`npub…6 hex`) when absent — never a
  fabricated 8-hex stub again.
- A tiny npub encoder (bech32, no dependency) for that fallback.
- Feed providers trigger `profile.fetch` for feed authors lacking
  profiles on first load (best-effort, off the critical path).
- The settings screen's Profile Details tile opens a real editor
  (nickname + avatar URL) that calls `profile.set`; the editor
  invalidates the identity/profile caches so the change shows
  immediately.

## Tests

Backend: profile module ingest (name/display_name fallback,
picture, stale-guard), feed enrichment carries name+avatar,
self-echo skip, fetch fallback path. Frontend: serializer
nickname/avatar from wire + npub fallback shape. Full suites green,
API docs regenerated both forms, libhyfae.so rebuilt.
