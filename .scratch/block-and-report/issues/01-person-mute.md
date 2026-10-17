# 01: Person mute (local-first, NIP-51 kind:10000 on the wire)

Status: resolved

## Comments (implementation log)

- Pre-existing flake noticed while running the full tree:
  rating's TestEndorsement_SameSecondTieIsArrivalOrderIndependent
  fails intermittently (~50% of runs), ALSO at this change's parent
  (verified in a throwaway jj workspace on @-) — two fresh identities
  per run, so the test's id-lexicographic tie-break can pick opposite
  winners between its two scenarios. Not caused by this ticket; worth
  its own tiny fix (make the test's two scenarios share identities or
  force the id ordering).

- Review round (spec axis + standards axis, both FIX-FIRST): fixed
  the created_at=0 bug (commit-time stamping through the whole
  publish path — an edition built after midnight carried the
  previous day's stamp and lost the version race), the echo race
  (this device's own op-published edition re-arriving by relay
  re-seed could beat a newer local commit — now guarded by a
  mute_list_versions anchor table, ReplaceAll refuses a stale
  version, the follow_lists pattern), and a newTxStore deadlock
  (a transaction's tx-store would try to open a nested transaction
  for ReplaceAll; pool:nil there makes it run inside the caller's
  transaction like every other repo).

- Deviations from the ticket text, with reasons:

  - Feed exclusion is Go-side (`excludeMuted` after the list reads in
    ListByKind/ListByTag/ListByAuthorAndTag/ListDiscoveryNotes), not
    a SQL join — the ticket sketched the blocked-tag exclusion-join
    pattern, but that join filters rows; here the notes stay stored
    (a mute never deletes), only reads skip them. Same observable
    behavior. (The interesting consequence: comment threads'
    ListByRoot doesn't need the filter at all — see below.)
  - `ListByAuthor` (the profile page's single-author read) is
    deliberately UNfiltered: the profile of a deliberately-opened
    author must render — the unmute button lives there. The friends
    feed's authors branch (post.feed{authors}) filters muted authors
    at the module layer instead (p.isMuted), since that read goes
    through ListByAuthor per author.
  - Discovery feed: gated at save (SaveDiscoveryNote refuses a
    muted author's sample, no tombstone) and filtered at read
    (ListDiscoveryNotes runs excludeMuted — a note sampled before
    the mute would otherwise keep surfacing; the ring is a feed
    like any other, the vanish-on-refresh promise applies). Q21's
    "no local-feed exclusion" comment on the op is about
    local-follow scoping, not person verdicts.
  - Comment threads (ListByRoot) are NOT filtered. Reasoning: a
    comment thread is opened deliberately under a root the reader
    chose — the same "deliberately opened" reasoning as
    ListByAuthor. A muted commenter's reply is still stored by
    the ingest Save (comment.go copies the root's tags, so the
    tag verdict already gates the thread; the mute gate on Save
    fires too — a muted commenter's reply is in fact refused by
    notes.Save and never stored), so the read path has nothing
    left to filter. Muted comments vanish from threads via the
    same save-gate as feeds.
  - `SaveIgnoringBlock` (the blocked-tag fetch-anyway exception)
    keeps the mute gate: the exception is about a topic verdict on
    one note; a person verdict is not about one note. Documented
    in both repos' doc comments.
  - `Published: true` means enqueued (async goroutine publish,
    follow's AddResponse precedent), not synchronously sent — the
    ticket acceptance said "published: false on failure" is
    observable, but with async publish the op can only ever answer
    true on enqueue; the publish-failure test pins local state
    standing anyway (failMutePublisher).
  - Outgoing DM to a muted peer is REFUSED loudly (the ticket left
    it open): ErrMutedAuthor through the send path, the same
    verdict as incoming. A confirmation-not-prevention flow would
    need UI state the send path doesn't have.
  - dm.go's handleIncoming returns nil for ErrMutedAuthor (no
    handler-error log per delivery, no notification for a muted
    sender) — same treatment the post/comment ingest gates got.

- Judgement-call fixes from the standards review: muteMu moved from
  package var to Moderation field (sibling modules keep their locks
  on the struct); dead CurrentMuteEdition and
  ListNotesByMutedAuthor dropped (never called); the
  MuteRepository interface doc corrected (said "by join", is
  Go-side); moderation_test.go's comment realignment is
  gofmt-required (the struct gained a field), kept.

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
