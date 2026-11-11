# Current media-sharing state — transport, chunking, and the missing URL

Date: 2026-11-11

## What the Nostr event carries

A post never carries media bytes. It carries a NIP-92 `imeta` tag describing
the attachment:

- `url` — external HTTP mirror, typically a Blossom server;
- `m` — MIME type;
- `x` — SHA-256 of the whole file;
- `dim` — dimensions;
- `blurhash` — preview hash;
- `cid` — Hyfae extension, the UnixFS DAG root or raw-leaf CID;
- `fallback` — Hyfae extension, a secondary HTTP mirror.

The relays carry the post and the tag. The bytes move through the media
plane.

## Current source ladder

The media module consults sources in a fixed order:

1. local store;
2. native Bitswap swarm;
3. WebRTC;
4. HTTP.

Every source result is verified against the `imeta` tag’s `x` SHA-256 before
it is accepted or rendered. A wrong source can only fail the fetch, never
poison the store.

## Bitswap over Yggdrasil: still present, not removed

A common misreading is that “Bitswap with Yggdrasil was removed in favor of
WebRTC.” That is not the current build.

What was removed is the **peer-plane event fetch**:

- `media-webrtc/issues/04-retire-the-peer-plane.md`;
- kind `21008` and the `hyfae-peer/1` data channel;
- the use of WebRTC to fetch arbitrary Nostr events from one peer.

What remains is the **blob plane**:

- kind `21006` WebRTC signaling;
- WebRTC data channels for media bytes only;
- native Bitswap as the first network rung.

The current build matrix is:

- native desktop and Android still compile the libp2p/Yggdrasil swarm;
- browser builds use `-tags nop2p`, so Bitswap is absent there;
- the Yggdrasil overlay is retained and parked for future ephemeral relays,
  not deleted.

A separate proposal to make `nop2p` the default on native as well exists in
`relays-as-trackers/issues/06-default-nop2p-keep-overlay-tagged.md`, but it
is still a deferred decision. It is not the shipped behavior today.

## WebRTC transport

WebRTC is the browser tier’s only direct-peer transport. It is signaled
through Nostr kind `21006`:

- `who-has`
- `have`
- `choose`
- `offer`
- `answer`
- `ice`
- `end`

Each signaling event is:

- signed;
- p-tagged to named recipients;
- scoped to the sender’s relay plan;
- ephemeral, with a 60-second expiration;
- never a broadcast.

The bytes move over WebRTC data channels.

## Chunked serving over WebRTC

Yes, WebRTC now serves blobs cut into pieces, in a WebTorrent-like shape,
but using the same chunking as the native Bitswap swarm rather than a
separate WebTorrent piece format.

The current design uses:

- UnixFS balanced DAG;
- 256 KiB raw leaf blocks;
- the DAG root CID as the attachment address;
- per-leaf CID verification.

On a chunked transfer:

1. `have` carries a bounded canonical manifest of the available leaves.
2. The fetcher selects up to two sources.
3. It opens `OPEN{swarm:true}` on each source.
4. It requests pieces with `REQUEST` frames.
5. Sources reply with `CHUNK` frames.
6. Each leaf is verified independently against its raw CID before it is
   persisted.
7. A completed file is re-verified against the whole-file SHA-256.

The scheduler is:

- playback-ordered, not pure rarest-first;
- an eight-piece sequential lookahead window first;
- then rarest-first beyond that window.

A peer may serve a chunk it has verified but not yet completed the whole
file. Verified chunks persist in the media cache and can seed later.

This is the PeerTube-style swarm behavior, but over Nostr-relay signaling
and the project’s own UnixFS chunk vocabulary.

## Blossom and the missing URL

The media module can already fetch over HTTP from:

- the `fallback` mirror first;
- then the `url` mirror.

However, the current composer-created attachments do not carry an external
URL. `media.put` returns only:

- `cid`;
- `sha256`;
- `size`.

The composition root’s `SetOnPut` hook seeds the file into the native
Bitswap blockstore when a swarm host is present, but there is no v3 Blossom
upload client and no code that writes a resulting mirror URL into the post’s
`imeta` tag.

So today, an attachment is reachable by peers through:

- the author’s local store;
- the native Bitswap swarm if the author seeds it;
- WebRTC if another peer already has the bytes;
- HTTP only if some other client or author supplied a mirror URL.

If the author is offline and no peer has the bytes, a composer-created
attachment can become unreachable even though the post is still readable.

## What “upload to both Blossom and WebRTC” would mean

WebRTC is not an upload destination. A peer cannot upload media *to* WebRTC
the way it uploads to a server. WebRTC availability is passive:

- the node holds verified chunks;
- it answers `who-has`;
- it serves requested chunks over a data channel.

So the dual-availability design would be:

1. local storage;
2. swarm seeding through the native Bitswap host;
3. WebRTC serving from held chunks;
4. Blossom upload to a configured server, producing a URL that is written
   into the post’s `imeta` tag.

That gives the post a permanent HTTP fallback while the P2P tier provides
bandwidth and offline-adjacent availability.

## Open gap

The missing piece is the Blossom upload leg and the URL written back into
the attachment metadata. That is now recorded in
`media-webrtc/issues/06-blossom-upload-and-imeta-url.md`.
