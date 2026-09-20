# 21: Media plane — multi-source resolution and network-effect seeding

**What to build:** The transfer half of media that ticket 18 deliberately left
out — as a **media plane**, not a CID resolver. Ticket 18 gave v3 posts the
ability to *name* media (NIP-92 `imeta` + Hyfae P2P extensions `cid` and
`fallback`, carried at the user's explicit request); this ticket makes every
attachment resolvable and makes the network's core mechanic literal for media:
**share what you have**. Every piece of media has interchangeable sources —
local store, Bitswap peers, the author's hinted mirror, Blossom HTTP servers —
and every consumer is by default also a seeder, within their device's policy.
Mobile nodes carry *reduced* responsibility with an off switch; the author's
role is to announce, typically to seed, but availability never rests on any
single actor — between the author, their circle's precaching, and Blossom
mirrors, there should always be enough nodes that a few images or videos are
not a burden on anyone in particular.

(Shape settled by grilling with the user, 2026-09-19; this file replaces the
earlier thin "CID resolution only" ticket. The residual decisions from that
grilling — budget defaults, stats surface, blossom auth — are folded in
below.)

**Blocked by:** 15

**Status:** in-progress (core + HTTP tier landed; review-hardened) — the `media` module exists (`pkg/v3/modules/media`): one content-addressed store (`media_blobs`), the fixed-priority source walk with sha256 verification on every fetch, put/get/pin/unpin/stats, the subscription-time precache worker, and a real `HTTPSource` (imeta url/fallback — Blossom and mirrors) wired into the FFI composition root and tested against a live httptest origin. **Not yet wired:** the real Bitswap strategy (needs the swarm host's lifecycle reachable at the composition root — the same not-yet-wired state the swarm module's own SetManager doc comment records for its relay bridge), the three upload fan-out policies, and the restart-survival test. `media.put` guarantees local storage only.

## Shape

- **A new `media` module** under `pkg/v3/modules/media` (Media is an entity
  per CONTEXT.md). Registry-driven ops like every other v3 module, so FFI +
  apidoc come free. Sources are strategy implementations behind one module
  interface — same pattern ticket 16 established for content sources.
- **Fixed source priority** for every fetch: local store → Bitswap peers →
  the author's hinted mirror (`fallback` / author's own signaled Blossom) →
  other Blossom servers. Deterministic; "P2P first, HTTP is the graceful
  degradation" matches the product thesis. Wrong bytes are harmless — every
  fetch is sha256-verified against the `imeta` tag and a mismatch is a fetch
  failure, never a silent bad render — so racing/latency-adaptivity is *not*
  in this ticket (a later card if fetches feel slow).
- **One content-addressed store** with a pin flag: pinned = keep (my uploads
  forever; precached feed media *until consumed*), cache = evictable under
  pressure (LRU-ish). One store, one flag, one eviction rule.
- **Seeding by default, policy-capped.** "Share what you have" is the
  mechanism: media I fetched enters my store and is re-served. Mobile nodes
  participate reduced: policy switches can cap or disable seeding (storage
  MB, wifi-only, charging-only). Desktop-class nodes default to full
  participation.
- **Precache trigger: subscription-time.** As feed items arrive via normal
  subscriptions, their `imeta` attachments are scheduled for fetch+pin in
  background, per policy cap — availability for the network only materializes
  if the fetch doesn't wait for reads. Read-time is the fallback for anything
  the background pass missed, not the trigger.
- **Upload: one op, module-decides fan-out.** Attaching media to a post: the
  client blockstores the file, pins it, announces the `cid` in `imeta` — and
  then per policy (mobile/metered vs wifi-desktop vs configured Blossom
  present) additionally seeds to the swarm and/or uploads to the user's
  configured Blossom server, recording that URL in `imeta` too. Blossom is
  additional insurance, never a requirement; friend-seeding needs no
  delegation channel because friends' own subscription-time precache picks up
  the author's new post automatically.
- **Ops surface** (names indicative, implementation settles): `media.get
  {cid}` → resolved source + bytes-path; `media.put` (upload fan-out above);
  `media.pin`/`media.unpin`; `media.stats` → store size, pinned/cache split,
  who-I'm-serving-to, per-fetch source used — a debugging surface *and* a
  trust signal ("I'm serving this to N peers"), deliberately minimal.

## Acceptance

- [ ] A node can store a media file through the module and receive its CID
      (CIDv1/SHA2-256/multihash, UnixFS-DAG for large files — content
      addressing per ADR 0012). (Media.put derives the raw-leaf CIDv1/SHA2-256
      — the identity a UnixFS-DAG put of the same bytes collapses to for
      small files. **DAG chunking for large files is not implemented**: put
      reads the whole file; wiring the existing `pkg/swarm` chunker in at
      the composition root is the remaining half of this criterion.)
- [x] Given a `cid` from a post's `imeta` tag, a node resolves it through the
      fixed priority (local → bitswap → hinted mirror → blossom), verifies
      the sha256, and serves the bytes; every source kind is exercised by a
      test. (The priority walk, the sha256 gate on every source, and
      fall-through-on-mismatch are all landed and tested;
      `TestMedia_GetFallsThroughSourcesInPriorityOrder`,
      `TestMedia_GetVerifiesSHA256`, `TestMedia_GetResolvesLocalFirst`, and
      the real HTTP tier via `TestMedia_HTTPSourceFetchesFromURL` against a
      live httptest origin. **The real Bitswap strategy is not yet
      registered** — the swarm host's lifecycle is not reachable at the
      composition root; the `Source` seam waits for it, per the swarm
      module's own SetManager comment recording the same gap.)
- [ ] Fetched media is re-servable by the fetching node (share-what-you-have),
      and a policy-disabled node does not re-serve. (A fetched blob enters the
      local store, so the next local or peer resolution finds it — that half
      is what the store design guarantees. **The actual re-serve wire path
      (answering peer fetches) belongs to the swarm module and is not wired
      to this store yet; policy-disable is likewise composition-root work,
      deferred to the remaining half.**)
- [x] Subscription-time precache: a feed item arriving with an `imeta`
      attachment causes a background fetch+pin within policy limits; the
      pinned entry downgrades to cache after the attachment is consumed.
      (`TestMedia_PrecacheFetchesFeedAttachments` and
      `TestMedia_PrecacheSkipsAlreadyHeldBlobs`: the subscription enqueues,
      the Worker fetches off the delivery goroutine and pins; consumption
      downgrade is the consumer's `media.unpin` call, not the worker's.)
- [ ] Upload fan-out: `media.put` with desktop policy seeds to swarm; with a
      configured Blossom additionally uploads and records the URL; with
      metered-mobile policy it announces the cid only — three policies, three
      observable outcomes. (**Not built.** The op guarantees local storage;
      the three policy outcomes need the real strategies wired first.)
- [ ] The pinned set survives restart; the store respects its configured caps.
      (Caps: landed and tested (`TestMedia_EvictionRespectsBudget` — pinned
      blobs are never on the evictable list, LRU order otherwise).
      **Restart survival is untested** and depends on the store persisting
      through the same DataDir across engine restarts — true by construction
      once the FFI root uses one DataDir, but no test pins it yet.)
- [ ] Encryption-at-rest for stored media blocks via the Sealer is applied,
      or its deferral is explicitly recorded in this ticket with the boundary
      named (one of the two, not implicit). (**Deferred**, recorded here:
      the Sealer (ADR 0005) gift-wraps Nostr *events* for a recipient — it
      has no whole-file cipher. The natural boundary is a
      file-encryption-at-rest layer under the media store (encrypt on
      storeBlob, decrypt on read), keyed by the node's own identity, with
      content-addressing applied to the plaintext so CIDs stay stable
      across devices. That layer does not exist; building it is a deliberate
      deferral, not an oversight — the bytes at rest are plaintext today.)
- [x] `pkg/v3/API.md` regenerated; FFI roundtrip coverage for `media.get` /
      `media.put` per the house pattern. (`TestMediaPutGetRoundTrip` in
      `cmd/hyfae_ffi/engine_test.go`; API.md carries all five ops.)

## Deliberately out of scope

- Synced playback, watermarking, and the rest of v1 `pkg/media`'s unfinished
  ambitions.
- WoT-ordered source preference (media bytes are hash-verified; a malicious
  source can't poison you, only bore you) and latency-adaptive racing.
- Author-offload delegation to a specific friend (needs its own channel;
  revisit only if mobile-authored media empirically dies on the vine).
- No DHT, per ADR 0012; peer discovery stays with relay-gossiped signaling.

## Folded-in decisions (from grilling)

- **Storage budget defaults:** named per device class in the implementation
  (small precache-pin cap on mobile, larger on desktop), tunable in settings;
  the spec deliberately does not invent MB numbers.
- **Source transparency:** `media.stats` as the minimal ops surface above; no
  UI promises in this ticket — 17 Phase B decides what to render from it.
- **Blossom auth:** uploads authenticate with the node's own Nostr identity
  (NIP-42-style signed auth); the only identity the node has. Implementation
  note, not spec'd deeper.

## Notes

- The `Source` interface (`Kind() string`, `Fetch(ctx, sha256, cid) (path, error)`)
  is the module's one extension point: the composition root (FFI engine.go)
  adds real strategies in priority order via `AddSource` — bitswap first,
  then the hinted mirror, then Blossom. Tests inject `NewSourceFunc` fakes,
  which is why the whole priority/verification contract is testable without
  any network.
- One store, one flag, one eviction rule: `media_blobs` (v3 repository, NOT
  pkg/swarm's `p2p_block` — that schema belongs to the carried-over P2P
  layer per ticket 15 and stays as-is). The two stores coexisting is
  temporary: until the real bitswap strategy is wired, the v3 store indexes
  what this module holds; the strategy adapter is where the two meet.
- The precache subscription matches kind:1 and parses imeta via
  `network.MediaFromEvent` — shared wire-shape code with the post module,
  not a reimplementation. A tag with neither `url` nor `cid` is not a
  fetchable attachment on the wire (network package's own rule), so
  sha-only imeta never triggers a fetch — noted because it surprised the
  first test draft.
- Eviction runs after every put/unpin/precache-store: walk the evictable
  list (pinned never on it), LRU first, until the cache fits. Budget 0 =
  unlimited, the default until a device-class policy is applied at the
  composition root.

## Open questions (deferred, non-blocking)

- Should `media.get` local-hit verification failure (corrupt bytes on
  disk) also try the network sources? Today it does — a corrupt row is
  deleted and the walk proceeds. Arguably right (self-healing) but worth
  a second look when a real strategy exists to observe the traffic.
- The `pinned` downgrade "after consumption": what counts as consumed is
  the consumer's call (unpin). If the feed renderer never calls unpin,
  precache pins accumulate — the cap on the *pinned* set (vs cache) is a
  device-class policy decision the composition root must make.
