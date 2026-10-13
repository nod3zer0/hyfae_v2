# 06: backend uncovered modules — codebase-wide review round 1

Parent: map-codebase-review.md. Source: the uncovered backend modules
reviewer (moderation, retention, topic, media, swarm, identity, relay,
search, standard, notification + repository/SQL layer). Clean modules:
identity, search, standard, notification. Every finding re-verified by
hand before fixing.

## Fixed

1. **Media precache pinned every fetched attachment forever** —
   `media.go` Run() called `SetPinned(cid, true)` on every precached
   blob, and nothing anywhere auto-unpins (the pin flag's own doc says
   the downgrade is "the consumer's call" — but no consumption hook
   exists), so ordinary feed browsing grew the disk without bound.
   Also `SetCacheBudget` had zero production callers, so the LRU
   eviction never ran at all. Fixed both halves: precache now stores
   fetched blobs in the cache tier (unpinned, the same as a direct
   get's fetch — the module's own "share-what-you-have within the
   eviction budget" rule), and the FFI root wires a default budget
   (2 GiB, `defaultMediaCacheBudget`) plus a `mediaCacheBudgetMB`
   config override (0 = default, negative = unbounded, the disk-class
   tier's explicit choice). Pinned blobs (user puts, explicit
   media.pin) are never subject to the budget. The old behavior is
   pinned by the updated TestMedia_PrecacheFetchesFeedAttachments
   (cache-tier, not pinned).

2. **relay.add could create an invisible, unremovable pin** — handleAdd
   pins and persists BEFORE the dial and keeps the pin past a dial
   failure (deliberate: "a transient network blip shouldn't undo the
   user's decision"), but handleList built rows only from
   ConnectedRelayIDs + disabled store rows + bootstrap seeds — a
   pinned-but-unconnected relay appeared NOWHERE, and the UI's remove
   acts on list rows, so the pin was unremovable. Fixed: a third list
   leg surfaces every pinned relay the connected pass missed
   (connected=false, source=pinned), so the verdict on it stays
   visible and reversible. Pinned by
   TestListSurfacesPinnedButUnconnectedRelays (a failing dialer; the
   add errors, the pin survives, the list shows it).

3. **topic adoptFor re-dialed user-disabled relays** — adoptFor
   connected every adopted candidate ungated, and
   ConnectionManager.Connect does not filter disabled (only the
   convergence plan path does), so any trusted peer's kind:30002
   signal re-dialed a relay the user turned off, silently defeating
   the off-verdict. Fixed: the disabled check drops the candidate
   before registration and dialing (the convergence plan's own rule).
   Pinned by TestTopic_UserDisabledRelayNeverAdopts (candidate still
   counts, never adopts, never dials).

4. **PostLabelView wire-key drift** —
   `post_labels_provider.dart` read `FlaggerTrust`/`Weight` but the
   backend's TrustedLabel emits `flaggerTrust`/`weight` (camelCase
   json tags), so both decoded as 0 on every real row — the same
   wire-key class as the PostSerializer 'Lang' bug (ticket 04). Fixed
   with the same both-spellings fallback pattern; pinned by
   post_labels_wire_test (backend-shaped payload decodes; absent keys
   stay zero). The one wrong-key fixture in
   post_card_moderation_test corrected.

5. **topic publishEdition mutated the index before publishing** — the
   in-memory signal set was written before sign/publish, so a failure
   left memory claiming an edition that never went out (a failed
   retract still signalled the relay locally; a failed signal claimed
   an edition nobody saw). Two layers fixed: the index now commits
   only on a real publish (published=false leaves the previous
   edition authoritative; a nil publisher commits — no wire to fail),
   and a dedicated editionMu serializes concurrent self-editions
   (build-sign-publish-commit) so the second always builds on the
   first's committed set — mu itself cannot be held across Publish
   because the publish fan-out re-enters the module synchronously
   (ingestSignal takes mu; a mu-across-publish version deadlocked the
   test suite, caught before landing). Pinned by
   TestTopic_FailedPublishLeavesPreviousEditionAuthoritative — which
   FAILED against the first fix version, exposing that the
   published=false path still committed (the residual leak the
   reviewer's report did not fully spell out).

6. **topic.retract undeclared in BackendEndpoints** — the backend
   registered the op but the frontend contract file never declared
   it, so retraction was unreachable from Dart (and the
   contract-conformance gate had no opinion). Declared
   (topicRetract + moduleOps entry); the conformance test passes. No
   Dart call site yet — no UI surface signals today (only the
   candidates read is wired), same parked state as the media trio.

## Not fixed (recorded, deliberate or out of scope)

- **media.pin/unpin/stats + moderation.friendFlags have no Dart call
  sites** — media get/put ARE wired (media_provider); the pin trio
  and friendFlags stay declared-but-unwired (friendFlags is parked in
  the ui-rework map: it prompts a trust decision, rating-UI
  territory). The UI's cached-media surface reads swarm.media.cached
  (the legacy swarm store) while the v3 media module writes the
  content-addressed store — two caches, a design decision recorded
  here, not a bug this round fixes.
- **Retention never budgets non-followed content** — spec-conformant:
  the implicit-endorsement ticket 04 explicitly exempts
  discovery-flagged notes from retention budgets ("the discovery
  ring has its own trim", TrimDiscoveryRing, 150 rows), and Q15
  enumerates the evictable set. Strangers' comments on live roots are
  unbounded — a real gap, but a design decision (a stranger-comment
  budget needs a spec answer, not a drive-by fix).
- **retention handleGet StoredPosts excludes the discovery ring** —
  ListNotes is WHERE discovered = 0, and ListNotes' own doc comment
  records the exclusion as deliberate for the retention readout.
  Defensible both ways; recorded, unchanged.
- **The sqlc CountAllNotes attempt was reverted** — an experimental
  count query for the readout fix got mangled by sqlc's lexer (the
  comment block above DeleteFirehosePostsByOthers absorbed the new
  named query — the exact class the ASCII-only-comment memory warns
  about). Reverted cleanly; the readout stays as-is per the previous
  bullet.

## Verified clean (per the reviewer, spot-checked)

swarm.stats.community / swarm.media.cached raw-array payloads are
handled (EngineEvent.fromJson wraps a List under 'result');
notification markRead ids shape; search query/scopes/limit and all
response keys; identity whoami; moderation DetachedTags threshold
direction, blend math, vote clamping (ADR 0022); moderation
rootExists' wiki leg (my postAuthor fix mirrors it).
