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

**Status:** DONE (module + composition-root wiring complete; two deliberate deferrals recorded below) — the `media` module (`pkg/v3/modules/media`): one content-addressed store (`media_blobs`), the fixed-priority source walk with sha256 verification on every fetch, put/get/pin/unpin/stats, the subscription-time precache worker, plus at the FFI composition root the real `BitswapSource` (fetch, lvp-finishing ticket 05), a real `HTTPSource` (imeta url/fallback), and the put-side fan-out hook (`SetOnPut`) seeding every user attachment into the swarm blockstore via `host.BS.PutFileChunked` (swap-in/swap-out through the swarm module's `OnHostChanged`, same lifecycle seam the fetch closure already uses). Restart survival is now tested (`TestMediaRepo_PinnedSetSurvivesReopen`).

**Deliberate deferrals, recorded:**
- **Blossom upload leg of put fan-out.** No v3 Blossom *client* exists (v1 `pkg/media`'s dead one is not coming over). The `OnPut` seam is where a configured-Blossom policy would add the upload; until one exists, "configured Blossom" and "desktop swarm-seed" policies produce the same observable outcome (seed-or-nothing). Building the client is its own ticket if Blossom upload is wanted.
- **DAG chunking for >256KiB attachments.** ~~Deferred~~ **CLOSED** by `user-testing-readiness/issues/04-media-above-one-chunk-is-addressable.md`: `handlePut` now streams above the chunker's block size and names the blob by the UnixFS DAG root that `PutFileChunked` seeds it under, so the store row, the imeta announcement and the swarm blocks carry one CID. The original note's "bounded in practice because photos/clips this client attaches are well under 256KiB… they aren't" is exactly why it stopped being a deferral. Both sides now share one recipe (`pkg/chunking`) rather than two that must agree.
- **Named device-class policy surface.** No config object exists anywhere yet; today's behavior equals "desktop policy" (seed when swarm up, no-op when not) and "metered mobile" is start-the-app-with-swarm-off. Whether policy becomes a first-class settings surface or stays an engine-construction choice is a grilling question, not a gap the module can close alone.
- **Encryption-at-rest** (already recorded below).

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
  in this ticket (a later card if fetches feel slow). **Superseded for the
  WebRTC blob plane specifically by `media-webrtc/issues/05-multi-source-chunked-media-swarming.md`
  (2026-11-05) — that ticket picks up multi-source/latency-adaptive fetching
  as real, designed scope, not deferred-indefinitely.**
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

- [x] A node can store a media file through the module and receive its CID
      (CIDv1/SHA2-256/multihash, UnixFS-DAG for large files — content
      addressing per ADR 0012). (Media.put derives the raw-leaf CIDv1/SHA2-256
      for files up to one chunker block — the identity a UnixFS-DAG put of the
      same bytes collapses to — and the UnixFS DAG root above it, which is what
      makes this bullet's "UnixFS-DAG for large files" literally true as of
      `user-testing-readiness` ticket 04; see `pkg/chunking`.)
- [x] Given a `cid` from a post's `imeta` tag, a node resolves it through the
      fixed priority (local → bitswap → hinted mirror → blossom), verifies
      the sha256, and serves the bytes; every source kind is exercised by a
      test. (The priority walk, the sha256 gate on every source, and
      fall-through-on-mismatch are all landed and tested;
      `TestMedia_GetFallsThroughSourcesInPriorityOrder`,
      `TestMedia_GetVerifiesSHA256`, `TestMedia_GetResolvesLocalFirst`, and
      the real HTTP tier via `TestMedia_HTTPSourceFetchesFromURL` against a
      live httptest origin. **The real Bitswap strategy is wired at the FFI
      composition root** (lvp-finishing ticket 05): a stable `BitswapSource`
      handle whose fetch closure is swapped in/out through the swarm
      module's `OnHostChanged` — the lifecycle gap this checkbox's note used
      to record is closed.)
- [ ] Fetched media is re-servable by the fetching node (share-what-you-have),
      and a policy-disabled node does not re-serve. (A fetched blob enters the
      local store, so the next local or peer resolution finds it — that half
      is what the store design guarantees. **The peer-visible half is only
      put-side today**: what a user *attaches* lands in the swarm blockstore
      via `SetOnPut` and is served by Bitswap automatically; what a user
      *fetched* enters the v3 media store but never crosses into `host.BS`,
      so this node cannot answer a peer's want for it. The gap is one
      composition-root call (the same `PutFileChunked` seeding, invoked
      after a successful non-local fetch — an `OnFetch`/seed-on-fetch hook
      mirroring `SetOnPut`) plus a policy switch; deferred to a follow-up
      because it interacts with the cache eviction story (evicted bytes the
      swarm store still holds would keep being served, which may or may not
      be what "share what you have" means under a storage cap — a grilling
      question).)
- [x] Subscription-time precache: a feed item arriving with an `imeta`
      attachment causes a background fetch+pin within policy limits; the
      pinned entry downgrades to cache after the attachment is consumed.
      (`TestMedia_PrecacheFetchesFeedAttachments` and
      `TestMedia_PrecacheSkipsAlreadyHeldBlobs`: the subscription enqueues,
      the Worker fetches off the delivery goroutine and pins; consumption
      downgrade is the consumer's `media.unpin` call, not the worker's.)
- [x] Upload fan-out: `media.put` with desktop policy seeds to swarm; with a
      configured Blossom additionally uploads and records the URL; with
      metered-mobile policy it announces the cid only — three policies, three
      observable outcomes. (**Seam + swarm leg built.** The module exposes
      `SetOnPut` (called after local store+pin, error non-fatal); the FFI
      composition root binds it to `host.BS.PutFileChunked` whenever the
      swarm host is up and clears it when down — so "desktop policy seeds to
      swarm" and "metered mobile announces the cid only" are both real and
      observable (`TestMedia_PutInvokesTheOnPutHook`,
      `TestMedia_PutWithNoHookOrAFailingHookStillSucceeds`). For small files
      the seeded block's raw CID equals the cid `media.put` returns and
      imeta carries, so peer fetches resolve against the seed. The
      configured-Blossom leg is the deferral recorded in the status: there
      is no v3 Blossom client to upload with yet.)
- [x] The pinned set survives restart; the store respects its configured caps.
      (Caps: `TestMedia_EvictionRespectsBudget` — pinned blobs are never on
      the evictable list, LRU order otherwise. Restart survival:
      `TestMediaRepo_PinnedSetSurvivesReopen` — put pinned + cached blobs,
      close the store, reopen on the same db file, both rows and their
      pinned flags intact.)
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
