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

**Status:** open — queued after ticket 10 (queue: 10 → 21 → 20 → 19 Group B →
14 → 17 Phase B, per the tracker-reconciliation review; 21 lands before the
feed-routing and UI work that would consume media).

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
      addressing per ADR 0012).
- [ ] Given a `cid` from a post's `imeta` tag, a node resolves it through the
      fixed priority (local → bitswap → hinted mirror → blossom), verifies
      the sha256, and serves the bytes; every source kind is exercised by a
      test.
- [ ] Fetched media is re-servable by the fetching node (share-what-you-have),
      and a policy-disabled node does not re-serve.
- [ ] Subscription-time precache: a feed item arriving with an `imeta`
      attachment causes a background fetch+pin within policy limits; the
      pinned entry downgrades to cache after the attachment is consumed.
- [ ] Upload fan-out: `media.put` with desktop policy seeds to swarm; with a
      configured Blossom additionally uploads and records the URL; with
      metered-mobile policy it announces the cid only — three policies, three
      observable outcomes.
- [ ] The pinned set survives restart; the store respects its configured caps.
- [ ] Encryption-at-rest for stored media blocks via the Sealer is applied,
      or its deferral is explicitly recorded in this ticket with the boundary
      named (one of the two, not implicit).
- [ ] `pkg/v3/API.md` regenerated; FFI roundtrip coverage for `media.get` /
      `media.put` per the house pattern.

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
