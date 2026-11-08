# 13: Cache visibility, storage budgets and purge controls

Type: grilling
Status: resolved
Blocked by: (none)

## Owner request (2026-11-08)

Add a page, or a small set of pages, that makes locally cached data visible and
manageable:

- On a person's Profile, show how much cached data this device holds for that
  person.
- Provide a global overview breaking local storage down by people, tags, and
  other meaningful content categories.
- Let the user set maximum data/storage limits.
- Provide purge controls at useful granularities.

## Required design care

The design must distinguish cache that can be fetched again from the user's
identity keys, drafts, and other device-owned information. A cache purge is
local-only: it must not delete published events from relays, impersonate a
moderation action, or silently remove the account itself.

The visible byte counts must have declared scope: content payloads, databases,
indexes, derived rows, and p2p/media chunks cannot be blended into an unexplained
number. Purge results and storage savings must be measured after the operation,
not promised as though a requested size were proof of deletion.

## Questions to grill

- Which content categories and storage artifacts belong in each profile and
  global bucket, and which local records are deliberately not user-purgeable
  cache?
- Are maximums global, per-person, per-tag, per-kind, or a small hierarchy? What
  automatic eviction happens at the cap, and what is protected?
- What are the exact purge granularities and confirmation flows? What happens to
  visible posts, attachments, aliases, ratings, and trust calculations afterward?
- When may purged data return through ordinary subscriptions or explicit pulls?
  How does the UI explain that without treating a purge as a network-wide block?
- Where do existing Cached Media, Node status, Settings, and Profile surfaces
  already provide capacity/use readouts or deletion actions that should be
  unified rather than duplicated?
- How do tag aliases affect per-tag accounting and purging once ticket 08 has
  settled their identity rules? Do not pre-decide that policy here.

## Owner decisions

1. 2026-11-08: generic cache purge/automatic eviction protects identity keys,
   recovery material, settings, drafts and local account/session state; the
   user's own authored public records; and curated follows, pins/subscriptions,
   blocks, trust choices and accepted/dismissed alias state including evidence
   needed to preserve those choices. Foreign posts, comments, wiki revisions,
   annotations, unused declarations, media and rebuildable derived artifacts
   are refetchable cache. Cache purge never means relay deletion; account reset
   is a separate action.
2. 2026-11-08: provide storage controls globally and optionally per person or
   tag/accepted group, with separate physical/protected usage reporting. The
   initial agreement contemplated byte caps throughout; decision 8 below is the
   owner's later confirmation of the simpler composite contract and supersedes
   that part for database content. Existing item-count controls and media cap
   defaults remain in force. Protected records do not consume cache limits but
   their separate disk usage remains visible.
3. 2026-11-08: purge removes currently held objects only; active subscriptions
   and explicit pulling can refetch them. Warn before deletion and link to
   relevant subscription controls, without silently blocking, unfollowing,
   unsubscribing, tombstoning or publishing deletion. OWNER REFINEMENT: when
   choosing purge/eviction candidates, check whether they are likely to be
   immediately refetched. For example, the newest posts in an actively
   subscribed tag are poor cleanup candidates while colder eligible cache
   exists. A purge preview should expose likely-refetching content without
   pretending that automatic return is impossible.
4. 2026-11-08: scoped purging deletes whole unique cached objects; a multi-tag
   post can consequently disappear from other local views. Preview unique
   affected objects and warn about shared content. Distinguish newly orphaned
   media from blobs still referenced outside scope; dedicated media purge may
   explicitly include shared blobs. Measure actual reclaimed bytes afterward,
   never present estimates or deletion counts as actual savings.
5. 2026-11-08: physical totals count unique stored objects. Per-person/tag
   figures are explicitly non-additive attribution views, because objects can
   belong to multiple scopes. Accepted alias groups have one combined accounting
   row plus exact-tag drill-down. Keep unique physical usage distinct from
   logical scoped attribution in the global overview.
6. 2026-11-08: eviction prefers orphaned/unreferenced/rebuildable data, then
   least-recently-used content outside active subscriptions, older inactive/
   rarely-used scopes, and finally active subscription content oldest/least
   viewed first. Never select the newest active-subscription window while
   colder eligible candidates exist. Before admitting new content, evict colder
   existing data. If no room can be made, skip retaining that object and expose
   an honest cache-limit diagnostic instead of endlessly deleting newly fetched
   data. Oversized media may be viewed without retention; visible content must
   not vanish merely to reconcile an estimate.
7. 2026-11-08: after cleanup distinguish logical cache-content bytes removed,
   database space now reusable, and actual before/after filesystem reduction
   across database/WAL/indexes/media. Do not compact after every purge. Offer a
   separate Compact database action with progress and temporary-working-space
   warning, then measure its actual result. Nominal payload deletion is not a
   claim of equal file-size reduction.
8. 2026-11-08: CONFIRMED COMPOSITE LIMITS. Media uses exact byte caps globally
   and optionally per person/tag group. Posts, comments, wiki data, annotations
   and other database content use maximum age, item count, or both, globally and
   optionally per person/tag group. Continue showing measured logical content,
   database/WAL/index and physical disk usage, but do not promise a database-
   byte ceiling. A database-byte cap can be a later compatible addition, not
   part of this delivery.
9. 2026-11-08: per-person storage attribution follows authorship. Alice's posts,
   comments, wiki work, reactions, ratings, declarations and attached media are
   her bucket; Bob's ratings/annotations about Alice are Bob's. Targeting/
   relationship views stay separate from primary per-person purge scope. Own
   protected records remain visible for usage without becoming purgeable.
10. 2026-11-08: tightening a byte cap, maximum age or item count below current
    usage requires an initial cleanup preview with unique eligible objects,
    excess amount/count, active-subscription likely-refetching content and
    out-of-cap usage. One confirmation performs initial cleanup; later arrivals
    follow automatic enforcement. Cancelling restores neither a new limit nor
    deletion: both old limit and existing content remain unchanged.
11. 2026-11-08: database-content maximum age uses the signed/authored timestamp,
    including newly backfilled old content, so the setting means how far into
    the past to cache. Last-fetched/viewed timestamps remain separate diagnostics
    and LRU signals. Media retains its byte-cap/LRU behavior rather than simply
    inheriting a referenced post's age.
12. 2026-11-08: item limits count unique logical cached objects, not SQL rows:
    one post/comment/wiki revision/rating/label/declaration or comparable signed
    or foreign record is one. Media uses bytes; derived indexes/bookkeeping do
    not consume item allowance. Multiple matching tags still count once within
    each scope and once globally.
13. 2026-11-08, correcting the most-restrictive recommendation: use the LEAST
    restrictive explicitly user-defined applicable scope limit. If the user asks
    for 60 days of #Music, another tag on the same object must not shorten that
    retention. An unspecified scope does not veto an explicitly chosen scope.
    Manual whole-object purging still follows decision 4; this rule governs
    automatic retention across overlapping configured scopes.
14. 2026-11-08: limits govern retention, not permission to read. Background
    ingestion can skip known over-limit objects. Explicit retrieval may display
    them temporarily without retaining them, with a small not-kept-due-to-storage
    limit state where relevant. Never repeatedly download on redraw or silently
    relax a retention setting.
15. 2026-11-08: global age/item-count settings are defaults for content without
    an applicable explicit scoped setting, not a second limit able to defeat an
    explicit person/tag choice. Scoped settings may be more or less restrictive;
    when several apply, any admitting scope retains the object. The global media
    byte cap is a physical ceiling for the media it governs, and scoped media
    caps determine priority/partitioning within it. Decision 17 subsequently
    clarified that pinned media is protected and outside those evictable-media
    ceilings; UI distinguishes retention preference, evictable media and actual
    total disk use.
16. 2026-11-08: expose person/exact-tag/accepted-group database-or-media purges,
    global timeline/wiki/foreign-social-evidence/media category purges and Purge
    all refetchable cache, item-level/scoped Cached Media cleanup, and separate
    database compaction. Every purge previews unique objects, likely refetch,
    protected exclusions and shared-object effects. It never silently changes a
    subscription, block, follow, accepted alias or public relay state.
17. 2026-11-08: global/scoped media-byte caps govern evictable UNPINNED media.
    Explicitly pinned media is protected from automatic eviction and bulk purge
    until deliberately selected/unpinned; report its bytes separately and allow
    actual total media usage to exceed the evictable-cache cap. Replace the
    misleading “own uploads” label with honest pin/provenance language.
18. 2026-11-08: purging a root retains other refetchable annotations only in the
    bounded orphan model, subject to expiry and early eviction. They never imply
    that the root is held/verified and missing-root tag evidence is not complete
    per-tag trust proof. Purge annotations by their own selected author/category/
    scope or expiry, while own annotations and evidence required for protected
    choices survive a foreign root's removal; fix incidental FK/cascade behavior
    rather than claiming the current mixed behavior already implements this.
19. 2026-11-08: the global overview spans people/tags/categories for the ACTIVE
    signed-in account only. Do not read or expose another account's cache/private
    state by default. Its data cannot be edited without authenticating/unlocking
    that account (the owner's password boundary); the current account's session
    grants no cross-account purge rights. Coarse future device-wide totals are
    optional and not required.
20. 2026-11-08: Settings -> Storage is the overview, retention and purge home.
    Link Cached Media directly rather than via Swarm Settings, which stays
    network/peer focused. Add Profile -> Local data and tag/Alias-management
    scoped storage views. Node Status may link to storage/cache-limit diagnostics
    but does not duplicate management UI.

## Answer

The owner confirmed the complete active-account storage design on 2026-11-08.
All twenty owner decisions above are binding. In particular:

- Settings -> Storage, Profile -> Local data and tag/Alias-management controls
  expose physical unique-object accounting separately from non-additive person/
  tag attribution. Person attribution follows authorship. Global means the active
  unlocked account; another account cannot be inspected or changed through the
  current account's session.
- Identity/account state, user-authored records, curated choices and required
  evidence, local read/navigation state, and explicitly pinned media are
  protected. Foreign records, unpinned media and rebuildable artifacts are
  refetchable cache. Orphan annotations are bounded, evicted early and never
  presented as proof that a missing root is held.
- Database content uses maximum authored age and/or unique-logical-item counts,
  not a claimed byte ceiling. Media uses exact bytes for evictable UNPINNED
  media with the existing 2 GiB default. Global age/count rules are defaults;
  any explicitly configured admitting person/tag scope preserves an object, so
  the least restrictive explicit scope wins across overlapping tag choices.
- Eviction prefers cold/orphan/rebuildable/inactive data, protects the newest
  active-subscription window while colder candidates exist, evicts before
  admission and skips retention rather than fetch/delete looping. Limits govern
  durability, not permission to read: explicit old/over-limit retrievals may be
  transient without automatic repeated downloads.
- Initial tightening and every manual purge require previews with unique objects,
  protected/shared consequences and likely-refetching content. Purging deletes
  whole local objects without silently unfollowing, unsubscribing, blocking,
  unaliasing, tombstoning or deleting from relays. Refetch is possible but never
  guaranteed for all old history.
- Purge outcomes distinguish logical content removed, reusable DB pages and
  actual measured filesystem reduction. Compact database is separate, has
  progress/working-space warning and measures its real result.
- Item/scoped/category/all-cache purges preserve protected data, shared-media
  semantics and own/orphan annotation rules. Cached Media uses honest pinned
  versus peer/provenance terminology rather than calling every pin an upload.

Delivery is split into [accounting](14-local-storage-accounting.md),
[retention/eviction](15-retention-and-eviction.md),
[purge/compaction](16-scoped-purge-and-compaction.md),
[UI](17-storage-management-ui.md), and
[accepted-group integration](18-accepted-group-storage-integration.md). The last
coordinates with [shared aliasing](12-shared-tag-aliasing.md). Actual file-backed
measurement and public-boundary tests are required; current logical stats alone
are insufficient.

## Current-code fact check (2026-11-08)

- Settings Storage currently edits only global per-followed-author/per-tag item
  counts through `retention.set`; defaults are 100/200 and nonpositive UI values
  fall back to them. Flutter exposes no scoped override editors, age settings,
  purge preview, actual savings or Compact action. Saving does not itself run a
  cleanup. Backend zero is a real zero scoped budget and negative removes the
  override. `storedPosts` is actually a stored-note count including comments
  and protected notes, not a post-only or unique-byte statistic.
- Public retention operations are `retention.get/set/run`; the run path is
  opportunistic at startup/follow changes plus frontend pin/unpin fire-and-forget,
  not an admission-time total-cache controller. Current per-author counts combine
  kind-1 posts and kind-1111 comments, while per-tag counts process kind 1 only.
  Protected self-authored/rated/reposted/self-engaged items can consume a budget
  without being evicted. Overlapping scopes can currently double-count `evicted`;
  that is not a valid unique purge result for the new design.
- Public media operations are put/get/pin/unpin/stats, not general delete/purge.
  The default 2 GiB cap covers UNPINNED blobs only, evicted least-recently-used
  first. Pinned media never appears on the eviction list. `media.stats` provides
  logical payload bytes/counts, not actual filesystem usage. Ordinary ingestion
  automatically precaches addressed attachments and re-ingestion can schedule
  them again.
- Cached Media displays only its returned rows' count/size, uses P2P block
  creation time rather than the media LRU's last-access clock, and incorrectly
  labels pinned as “own uploads”: pinning is a retention flag and can apply to a
  fetched peer item. It offers refresh only. Its visible total is not a complete
  physical or necessarily complete catalog total.
- Profile has no per-person size/cap/purge readout. Cached Media is reached via
  Swarm Settings, which otherwise configures network behavior; Node Status is
  relay/network diagnostics rather than a second storage-management screen.
- `notes` raw events/authors/kinds/timestamps and exact-string `note_tags` support
  unique logical-object and non-additive multi-tag accounting. Media rows do not
  directly store author/tag/MIME/URL attribution; current authorship is inferred
  through retained notes' `imeta`, so durable attribution needed by the new
  scopes must survive deletion of a wrapping note.
- Identity/sealed account data, per-account database directories, p2p private
  keys and Flutter preferences are separate from ordinary note/media cache.
  Current overview operations do not account for these physical stores. No
  durable general compose-draft repository was found; draft protection remains a
  rule for any actual persisted drafts, not a claim that such a store exists.
- Note deletion removes the whole multi-tag object but does not itself delete
  media. Some attached/derived rows cascade while ratings/WoT evidence, labels,
  wiki context, read state and relay origins have different FK/orphan behavior.
  Current cleanup therefore does NOT satisfy one coherent protected/evidence
  contract without explicit per-record handling. Blocked-tag deletion is a
  separate gate/tombstone/moderation mechanism and must not be reused as generic
  cache purge semantics.
- Ordinary retention does not tombstone or unsubscribe. Periodic backfill
  requests retained missing roots, and media can return after note re-ingestion.
  Older author-history paging needs a retained cursor; a zero-held author may
  require explicit retrieval. Therefore “may refetch” must remain probabilistic
  and honest, not a promise that every purged object automatically returns.
- SQLite currently has no public database-page/WAL/freelist/filesystem-statistics
  or VACUUM/compact operation. Existing logical media sums cannot establish
  index/chunk/WAL or actual disk savings. Post-purge filesystem measurement and
  comparison need a real store/filesystem seam.
- Real in-memory SQL/FakeNetwork retention tests and media stores with controllable
  clocks/sources provide useful public/test seams. No existing tests establish
  the new group accounting, scoped purge, unique overlapped eviction counts,
  actual disk reclamation or storage Flutter UI behavior.

## Deliverable
including honest byte accounting, protected records, cap/eviction behavior,
per-person and global controls, and effects on rediscovery. File implementation
Delivery is split into tickets 14–18 as listed in the Answer. No product code belongs to this design ticket.
