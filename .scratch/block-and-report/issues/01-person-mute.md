# 01: Person mute (local-first, NIP-51 kind:10000 on the wire)

Status: open

## What to build

`moderation.mute` / `moderation.unmute` / `moderation.mutes`: a
local-authoritative personal hide list. Wire shape is NIP-51
kind:10000 (replaceable mute list, `p` tags, complete-set editions —
the follow module's replaceable-list machinery is the pattern).

Spec: `.scratch/block-and-report/spec.md` (B1 mute tier, B2 surface).

## Scope

### Backend

1. **Storage** (`schema.sql` + a new `blocked_people` repo file):
   `blocked_people (pubkey TEXT PRIMARY KEY, blocked_at INTEGER NOT
   NULL DEFAULT (unixepoch()))` mirroring `blocked_tags`.
   Repository interface: `MuteRepository` with `Mute`, `Unmute`,
   `IsMuted`, `ListMuted` (ctx-bound, same shape as the blocked-tag
   repo).
2. **Ops** (`moderation.go`):
   - `mute {pubkey}`: refuse self-mute (client error, loudly); save
     locally FIRST, then publish the kind:10000 edition (complete
     set, one event); `published bool` on failure, never a failed
     mute (the create/local-first contract).
   - `unmute {pubkey}`: mirror.
   - `mutes {}`: list.
   - The kind:10000 edition builder lives in moderation.go modeled
     on follow.go's buildEdition (sign + publish complete set).
3. **The gates** (the mute's actual teeth, both repository-layer):
   - `notes.Save`'s existing first-line gate widens from
     blocked-tag to blocked-tag OR muted-author (own posts
     excepted — the author cannot be muted, the self-mute refusal
     makes the exception unreachable in practice, but the gate
     keeps it for symmetry with the blocked-tag gate's design).
     No tombstone for muted notes (a mute is a person verdict, not
     a topic verdict; the rescue-dialog flow does not apply).
   - `DMRepository.Save`: refuse to store a message from a muted
     peer (incoming). Outgoing send to a muted peer: allowed (the
     user may legitimately want to send one; the sheet asks for
     confirmation, not prevention — or refuse outright if the
     send path can know; decide when wiring, record the choice).
   - Feed queries (`post.feed`, discovery, author feeds, comments
     by root): exclude muted authors at SQL level (the
     blocked-tag exclusion join pattern).
4. **Ingest**: subscribe to OWN kind:10000 editions only (device
   restore / relay re-seed): replace the local table with the
   event's p-tag set. No one else's mute list is honored.
5. **Manifest regen** (with the `-out` temp-file workaround; the
   apidocgen early-return bug is its own future ticket).

### Frontend

6. `BackendEndpoints` constants + `moduleOps` entries.
7. Profile screen: "Mute" row (confirm dialog — reversible but
   feed-changing), unmute from the same place when already muted.
   Muted-author posts vanish from feeds on next refresh; no
   retroactive purge (spec's out-of-scope).
8. l10n strings EN+CS (mute/unmute/confirm/snackbars).

## Acceptance

- `moderation.mute` on a stranger: row in `blocked_people`, kind:10000
  published with the complete set (one p tag), the author's
  already-held notes still stored but excluded from `post.feed`,
  new notes from them never stored (ingest gate), their DMs not
  stored on arrival.
- Self-mute → error. Unmute reverses all of it (feed re-inclusion
  immediate on next query; held-then-muted-then-unmuted notes were
  never deleted, so nothing to restore).
- Publish failure → `published: false`, mute still applied.
- Own kind:10000 ingest replaces the local set (idempotent
  round trip).

## Tests

- Go: op contract (self-mute error, unmute unknown ok), wire shape
  (RecordingNet kind:10000 complete-set), notes gate (muted author
  not stored, own posts excepted — unreachable but pinned), DM gate,
  feed exclusion, ingest replace-round-trip, publish-failure
  local-applied.
- Dart: profile mute row + confirm + call; feed exclusion is
  repository-side (Dart tests only pin the UI call and state).
