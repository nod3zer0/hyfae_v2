# 03: Tag block-mute — the missing exit

Type: grilling
Status: resolved

## Question

A test user who hits an unwanted tag in their feed has no exit except
unsubscribing from everything: there is no tag block/mute op anywhere
(topic, post, relay modules), and the frontend's moderation sheet
self-documents as report-only by decision ("block/mute has no op").

Decide the way forward:

- **Backend**: a blocked-tags store (local-only verdict, like
  relay.set_enabled's disabled flag) with an op shape — where does it
  live (post module? topic module? a follow-module sibling?), and what
  does it affect: feed assembly (the pump's subscription plan and the
  client-side feed merge), the discovery ring, tagCounts' chip rail,
  retention scope?
- **Frontend**: where does a user block a tag — long-press on the tag
  chip, the moderation sheet gaining its documented missing half, the
  feed filter sheet? Where do they see and undo their blocked list?
- **Relation to moderation labels**: a blocked tag is a *personal*
  verdict; a flag is a *social* one. Keep them strictly separate (no
  signal event, no tally contribution) or wire the block into the
  moderation signal fabric?

Ship-blocking by the settled triage: no test user should be trapped in
a feed they cannot shape.

## Comments

## Answer

**Resolved 2026-10-04, two grilling rounds (user answered every
question):**

**1. One verb: "block", strong semantics.** Remove from everywhere:
feeds, discovery ring, chip rail, retention scope; unpins the tag if
pinned. Pinning and blocking are mutually exclusive (the user's
answer to round 1 Q5, restated flat in round 2: "pinning and blocking
is mutually exclusive"). No mute tier — a softer verb can graduate
later if a need shows; starting with two is speculative generality.

**2. Op lives in the post module.** `post.blockTag` /
`post.unblockTag`, local-only verdict (no signal event, like
relay.set_enabled's disabled flag), the blocked list riding on
tagCounts rows (a `blocked` field). Every consumer of the verdict is
a post-module read (feed, discoveryFeed, tagCounts), so the store
sits where the reads are — the topic module is social signal on
tags, which this personal verdict deliberately isn't.

**3. Storage-level, not read-time — the user's override of my
recommendation.** A post carrying a blocked tag is never stored, and
its other tags don't matter ("If it contains blocked tag its
blocked"). The gate sits at the single funnel every ingest path
passes through (note-save layer / shared ingest helper — exact spot
verified while building), so subscription delivery, wantlist
answers, relay queries, and discovery ingest all reject uniformly.
The search module's tag scope excludes blocked tags too (no
advertising a banned tag).

**4. Purge on block, with one exception.** Blocking a tag deletes
every held post carrying it, comment trees included (comments carry
their root's tags — coherent totality). EXCEPTION (the user's round-2
addition): **content created by this user survives the purge** —
one's own posts are not collateral of one's own verdict, the same
"the user's own acts survive the block" rule the one-off fetch
follows. A later re-block after unblock purges again (the fetch
exception does not outlive the verdict).

**5. Lossy unblock.** Nothing carrying a blocked tag is stored
during the block, so unblocking starts the tag cold — it refills
only through the normal wantlist/backfill machinery when visited,
exactly like a freshly pinned tag. No retroactive catch-up.

**6. Frontend: two entry points, one home for undo.** The moderation
sheet gains its documented missing half (a "Block this tag" section
listing the post's tags) AND long-press on a tag chip in the post
card and the rail (the fast path). The tag browser is the single
home for the blocked list: blocked tags as struck-through rows with
an unblock action, beside pin/unpin management. Settings stays out.

**7. Dead references get a rescue dialog, not a tombstone.** A
blocked-tag post can still be referenced (reply notification,
repost, pasted id). Clicking the reference opens a dialog naming
the tag ("This post is under the blocked tag #x") with "Fetch it
anyway" (one-off; the post and its comment tree are STORED — an
explicit user request outranks the standing verdict) and "Unblock
#x and fetch", plus dismiss. One dialog shape works identically
wherever the dead reference appears.

**Map impact**: no tickets newly surfaced; the search-module
exclusion (3) is a small rider on this ticket's implementation, not
a new decision. Ticket 08 (aliasing) is unaffected — blocked-tag
matching is by exact tag string, and vocabulary splits are already
that ticket's subject.

## Implementation notes

Landed 2026-10-05 (overnight autonomous pass), end to end:

**Backend — the storage-level gate.** Two new tables
(`blocked_tags`, `note_tombstones`). The gate sits in the single
repository funnel both ingest paths use — `sqlNoteRepo.Save` and
`SaveDiscoveryNote` call `blockedTagFor` before anything is written;
a note carrying a blocked tag is rejected with `repository.ErrBlockedTag`
and a tombstone row `(note_id, blocked_tag)` records the dead reference.
The own-content exception is threaded via a new `StoreOption`
`WithLocalPubkey` (engine wires it with the local identity's signer):
notes authored by the device's identity pass the gate. Every caller
that can receive a blocked note suppresses the error — post's
subscription Handle, `widenThinTagFeed`, comment's `ingestComment`,
and the FFI discovery sink.

**Purge.** `BlockTag` is transactional: every held note carrying the
tag plus its recursive comment tree (a `WITH RECURSIVE` walk — comments
carry the root's tags, but relay ordering can deliver a comment before
a tagged root, so the tree walk is the safety net) is deleted, each
deleted id tombstoned, own-authored notes excepted via `GetNoteAuthor`.
`UnblockTag` deletes the verdict AND the tag's tombstones wholesale
(lossy unblock — the tag starts cold).

**Rescue.** `post.fetchById` (conn.Query IDs-filter, bootstrap
fallback) → `SaveIgnoringBlock` (the save body extracted out from
under the gate) → `ClearTombstone`. Deliberate scope cut recorded
below: the comment tree is NOT fetched here.

**Ops.** `post.blockTag` (returns purged count), `post.unblockTag`,
`post.fetchById`, `post.tombstone` (reads `TombstonesFor` — the
tag and whether it is still blocked, for the rescue dialog's two
buttons). `post.tagCounts` rows carry `blocked`, and the blocked
list rides the response too. The search module's tags scope skips
blocked census rows (answer 3's rider).

**Frontend.** `blockedTagsProvider` (Notifier; loads off
`post.tagCounts`'s blocked list, optimistic block/unblock with
revert). Entry points: long-press on tag chips in the post card and
in the feed's tag rail (confirm dialog), and the moderation sheet's
"Block a tag" section — the documented missing half. The tag browser
is the home for the blocked list: a struck-through blocked section
with unblock, and blocking a pinned tag unpins it (mutual exclusion)
and resets the slice if it was active. Dead references: the post
screen routes a fetched-but-rejected note to the blocked state and
renders the rescue dialog ("Fetch it anyway" / "Unblock #x and fetch").

**Tests.** Backend module suite (`block_tags_test.go`): purge +
future-ingest gate, own-content survival, dead-reference tombstones,
census blocked flag. Frontend: provider suite (load, block wire
shape, unblock wire shape). Full backend suite green, 163 frontend
tests green, analyze at the 10 pre-existing infos, API docs
regenerated (both destinations), libhyfae.so rebuilt and synced.

### Deviations / open questions

- **Fetch-anyway does not fetch the comment tree** (a deliberate
  cut, not a bug): the wantlist/gap machinery owns comment threading
  and will pull the tree once the root is held; re-implementing a
  tree fetch in `fetchById` would duplicate it. If live testing
  shows a stuck bare root, the wantlist gap sweep is the fix-point.
- **Rescue dialog is wired on the post screen only** — the other
  dead-reference surfaces (reply notification tap, repost) route
  through the same post screen, so the one dialog shape covers them;
  if a surface opens notes without the post screen, it needs the
  same branch.
- **Blocked-tag matching is exact string** — already noted in the
  answer's map impact; aliasing stays ticket 08's subject.

## Code-review outcomes (2026-10-05)

One fix over the landed implementation (/code-review pass, spec
axis): search's blocked-list read swallowed a ListBlockedTags
error, silently re-advertising banned tags in the tags scope on a
transient read failure — the read now fails the query instead,
since a hit would offer the user a row the ingest gate would
refuse to store content for.

Kept (deliberate, reviewed): the response carrying both the
per-row `blocked` flag and the separate `Blocked` array — the
browser needs the full list including zero-count tags, which
per-row flags cannot express.

## Test-suite analysis (post round 3)

- **Census own-content exception unpinned**:
  TestPost_TagCountsOwnContentSurvivesTheBlock (this user's own
  post carrying a blocked tag keeps its nonzero census count and
  the blocked flag; the purge reports 0 for own content).
- Frontend: MockHyfaeEngine gained a `failures` map (before this
  it could only ever answer success, so every provider failure
  path was structurally untestable). Pinned with it: blockTag and
  unblockTag revert-on-failure (the provider's main correctness
  claim) and the entry guards (empty tag, already-blocked
  short-circuit).
- Deferred (widget-level work beyond the tickets' wire-shape
  scope): the UI entry points (post card's long-press dialog,
  ModerationSheet._blockTag, the tag browser, the post screen's
  rescue dialog), the blocking-unpins side-effect at the call
  sites, tag-feed provider loading/stale-result transitions, and
  filter-preset persistence round-trips.
