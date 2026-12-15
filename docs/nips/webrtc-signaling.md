# WebRTC Media Signaling over Nostr Relays

`draft` `optional`

> **Implementation status (2026-11-16):** the legacy Yggdrasil/libp2p host,
> native Bitswap exchange, and Swarm module/UI are removed. This contract is
> now exclusively relay-signaled WebRTC media transfer. The local chunk
> format and content-addressed inventory remain; event traffic uses relays
> and the media retrieval ladder falls back to HTTP/Blossom.

Lets two peers who share a relay transfer a **media blob** peer-to-peer over
a WebRTC data channel, using the relays for the entire handshake: *"does
anyone reachable hold this sha256"*, *"I do"*, *"here is my SDP"*, *"bytes"*.
It is the blob-plane counterpart to NIP-HR (`docs/nips/content-requests.md`):
NIP-HR fetches **events** verbatim between relays; this NIP moves **bytes**
between clients, and inherits NIP-HR's two structural rules unchanged —
answers go only where the request came from, and the sender identity is the
event author, never a payload field.

## Motivation

A client that renders a post's attachment today either holds the blob or
downloads it from the author's mirror (`url`/`fallback`). Peers who already
hold it are nearby, socially and often topologically, but two things were
missing: a way to ask *"who has this sha256?"* without shouting, and a
transport a **browser** can actually speak to them over. WebRTC data
channels are the only in-browser P2P transport that exists - a page opens no
raw sockets - and WebRTC needs a signaling channel before any connection
exists. The relays both peers already maintain subscriptions on are the
channel; PeerTube plays the same role with a WebSocket tracker.

Discovery inherits the project's no-DHT posture (ADR 0012): candidates come
from the social graph (the post author, mutual follows) filtered by an
announced capability, not from a global lookup.

## Event

A single ephemeral kind carries every message of the handshake.

**kind `21006`** — *one WebRTC signaling message for one blob transfer.*

| tag | meaning |
|-----|---------|
| `["p", "<pubkey>"]` | recipient of *this message* — repeatable for `who-has` (the candidate set); exactly one for every other op |
| `["x", "<sha256-hex>"]` | the blob being transferred (every op) |
| `["h", "<handle>"]` | transfer handle, minted by the fetcher, every peer response keys off it (mirrors NIP-HR handle discipline) |
| `["expiration", "<unix-seconds>"]` | NIP-40 hard TTL, `created_at + 60` — SDP and candidates are garbage within seconds |

Every message is `p`-tagged; **there is no broadcast op**. A relay that is
not the home of a named recipient observes only `{p, x, h}` — and an `x` is
a sha256 the asker already needed to know. Ephemeral kinds are not stored by
relays; delivery is live-fanout to matching subscriptions, and a message
with no listener is muted. Senders re-issue once mid-window and treat
silence as *"not now"*, never as *"nobody has it"* — the same posture NIP-HR
asks of requesters, now with a measured response rate (ADR 0038).

On parse, the sender identity is taken from the **event author**, never from
the payload (`From` is stamped, payload `from` is display only).

### Content

`who-has` is JSON in `content` (the established encoding for this kind
family):

```json
{ "op": "who-has", "from": "<stamped>", "handle": "H", "sha256": "<hex>", "cid": "bafy…" }
```

Every 1-1 op (`have`, `choose`, `offer`, `answer`, `ice`, `end`) carries
**NIP-44 ciphertext** for its single named recipient instead, marked by
an `enc` tag (`["enc","nip44"]`) — media-webrtc ticket 14, following the
project rule that 1-1 messages can be encrypted. What this hides from
relays and passive observers: the SDP, ICE candidates (IPs/ports), the
chunk manifests, and the choose/end coordination. What it does not hide:
that two pubkeys are signaling about a named sha256 — the `p` tag is
delivery routing and required, and (per riccardobl's reasoning on the
NIP-100 discussion) the correlatable id must stay subscribable before
participants are known. A mixed population degrades by silence: a
plaintext reader that cannot decrypt an `enc`-tagged event ignores it,
never errors. `who-has` stays plaintext by construction: it fans out to
a candidate set, and its `x` sha256 is already known to the asker.

| op | sent by | adds | meaning |
|----|---------|------|---------|
| `who-has` | fetcher → candidates | — | "anyone here hold sha256 X? fetching for handle H" (size is learned at `OK`, the fetcher does not know it yet) |
| `have` | server → fetcher | `size`, optional `chunks` | "I possess at least one verified leaf of this canonical layout and can serve now" |
| `choose` | fetcher → each selected server | | "you serve this transfer"; a manifest fetch selects at most `MAX_SOURCES` |
| `offer` | fetcher → chosen server | `sdp` | SDP offer (glare-free: the fetcher always offers) |
| `answer` | server → fetcher | `sdp` | SDP answer |
| `ice` | either → the other | `candidate` | one trickle ICE candidate (`{candidate, sdpMid, sdpMLineIndex}`) |
| `end` | either → the other | `reason` | `done` \| `cancelled` \| `failed` — session teardown |

Optional everywhere: `cid` (the blob's content address, carried so the
receiver can name the blob in its store without re-deriving). A `have` for a
DAG-named blob also advertises the existing 256 KiB UnixFS layout:

```json
{
  "op": "have", "handle": "H", "sha256": "<hex>", "cid": "bafy…", "size": 524288,
  "chunks": [{"cid": "bafk…", "index": 0, "offset": 0, "size": 262144},
             {"cid": "bafk…", "index": 1, "offset": 262144, "size": 262144}]
}
```

`chunks` contains raw leaves in original file order. It is not a claim that
every leaf is present: a downloader may seed a leaf as soon as that leaf has
passed verification and reached persistent storage. `chunks` is allowed only
on `have`, with at most 512 pieces and 64 KiB of encoded piece metadata. Both
caps are enforced when signing and parsing. Signing and transport preserve the
same fields; there is no second, Dart-side or relay-side manifest protocol.

## Protocol

### Fetcher

1. Rank candidates: peers whose kind-11004 capabilities document announces
   `protocols["webrtc-media"] = true`, using social-graph candidates first and
   the capability-index fallback where available. There is no native
   Yggdrasil candidate tier.
2. Publish `who-has` (p = candidate set, one event per candidate set,
   recipients repeatable) to the relays the fetcher's own requests use
   (outbox ∪ pins ∪ graph coverage — the standard publish plan). Wait
   `WHO_HAS_WAIT` (8 s); re-issue once at the halfway mark (ephemeral mute);
   collect `have`s.
3. After the first `have`, wait `SWARM_WAIT` for other claims, bounded by
   `MAX_SOURCES`. Select one canonical manifest shared by at least one claim;
   open a connection to each selected peer with exactly the same layout.
   If no compatible bounded manifest exists, retain the original
   first-responder whole-file behavior for this attempt. Unselected claims
   age out at `SERVE_TTL`.
4. Create each selected `RTCPeerConnection` with the configured ICE server
   list (public STUN and TURN defaults, replaceable in settings; a host that
   runs a TURN relay configures `turnServers` — ticket 07 amended ADR 0038's no-TURN posture: TURN serves
   only the pairs direct ICE cannot reach, and HTTP remains the final
   fallback either way).
   Publish `choose`, set local description, publish `offer`, trickle every
   gathered candidate as an `ice` event. Every source has its own answer,
   candidate and frame channels under the same fetch handle.
5. On `answer`: set remote description; feed incoming `ice` events; on
   connection, open the negotiated data channel `"hyfae-media/1"`
   (ordered, reliable). Send `OPEN{swarm:true}` for a manifest fetch, or the
   original `OPEN` for whole-file compatibility.
6. **Verify every piece.** The requester independently checks each leaf's
   size, requested metadata and raw CID, writes it at its advertised file
   offset, and persists it before announcing it available. A failed piece is
   returned to another healthy source. Once every leaf is present, verify the
   reassembled size and sha256 as well. A mismatch deletes the temporary
   reassembly file but does not delete other leaves already independently
   verified. `On Piece Verified` exposes retained leaves before the complete
   file is ready; callbacks follow completion order, so the playback head can
   be requested before all far-ahead pieces exist.
7. Any give-up path: publish `end{failed|cancelled}` — servers hold the
   blob open until `end` or `SERVE_TTL`.

### Server

1. On `who-has` matching its `#p` subscription: check both the media store
   for `x` and the local blockstore/manifest cache for `cid`. The latter is a
   **local-only** chunk/block-store read: a WebRTC request must never trigger
   another network retrieval on the serving side. One verified downloaded leaf is enough for the chunk
   claim; whole-file claims retain the old possession rule. Nothing held → stay silent.
2. Jitter `random(0, JITTER_MAX)` (2 s); count `have` claims already seen
   for the handle; answer if fewer than `MAX_SERVERS` (2) have claimed —
   including this node's own — and stay silent otherwise. Honest scope:
   a `have` is p-tagged to the fetcher alone, so a server overhears no
   rival claims — "seen" is self-only on today's wire, which makes
   `MAX_SERVERS` opportunistic suppression rather than an enforced cap.
   The enforced bounds are `JITTER_MAX` (decorrelation) and per-peer
   `MAX_SESSIONS`; the claim count earns its meaning the day claims fan
   to the candidate set.
3. On `choose`: stand up the session — wait `offer`, answer with `answer`,
   exchange `ice`, accept the data channel. On original `OPEN`: **re-check
   possession**, then stream `OK{size}` `DATA*` `END`, or `ERR`. If no whole-file
   row exists, a **complete** native block inventory can stream these frames
   to an older client, verifying every leaf as it is read. On
   `OPEN{swarm:true}`, honor only `REQUEST` metadata exactly matching the
   offered manifest. Apply trust and allowance policy before reading each
   requested leaf, re-read it locally, verify its raw CID, and send `CHUNK`.
   A requested missing leaf has a scoped `ERR` response and does not invent
   possession. Always re-check possession: the who-has→OPEN window can
   outlive a cache eviction. A lying server survives no longer than the
   fetcher's next CID or file-hash check.
4. Bound concurrency and duration: at most `MAX_SESSIONS` per peer, session
   lifetime ≤ `SERVE_TTL` (30 s), bytes counted into whatever emission
   budget the implementation enforces (see Amplification).

### Data-channel frames

Single channel, binary, `[1-byte type][payload]`; `OPEN`/`REQUEST`/`OK`/`ERR`/`END`
carry JSON, `DATA` carries raw bytes, and `CHUNK` prefixes its raw bytes with a
length and JSON metadata. One connection speaks either the
whole-file dialect or the chunk-request dialect, selected by the requester's
`OPEN`; a server never upgrades an old client behind its back. Small files
use a one-leaf manifest rather than a third transfer path. Very large DAGs
that cannot fit the signaled manifest bounds retain the compatible whole-file
path under the existing 256 MiB transfer ceiling.

| type | name | payload |
|------|------|---------|
| 0 | `OPEN` | `{"sha256": "…", "cid": "…?", "swarm": true?}` — `swarm` selects `REQUEST`/`CHUNK` |
| 1 | `OK` | `{"size": n}` — possession re-confirmed; whole-file dialect only |
| 2 | `DATA` | blob bytes continuation; whole-file dialect only |
| 3 | `END` | `{"sha256": "…"}` — all bytes sent, hash echoed; whole-file dialect only |
| 4 | `ERR` | `{"reason": "…"}` — terminal for a whole-file attempt; an individual chunk request is returned to another source |
| 5 | `REQUEST` | `{"cid": "…", "index": i, "offset": n, "size": n}` — one exact raw leaf from the offered manifest |
| 6 | `CHUNK` | four-byte big-endian JSON length, the leaf metadata, then its complete raw bytes |

Assignments prefer the sequential `SWARM_LOOKAHEAD` window at the host's
current playback byte offset. Farther pieces prefer the least-advertised
source count; assignment order is not completion order. A one-leaf file uses
this mechanism without requiring multiple sources. A new client also closes
with the eventual whole-file size and sha256 check, so an individually valid
but misplaced or inconsistent set of leaves cannot become the attachment.

Unknown frame type ⇒ the receiver ends the session `failed`.

## Delivery model

Inherited verbatim from NIP-HR because it is the anti-reflection core: a
response is **never** sent to a destination the payload names. `have`,
`answer` and `ice` are published to the relay(s) the *responder saw the
request on* (`SeenOn` provenance); the fetcher reads answers where it
published. The `p` tag scopes *who may receive*, `SeenOn` scopes *where* —
together they leave no redirectable hop: an attacker cannot aim anyone's
SDP, candidates, or bytes at a third party using this protocol.

## Amplification & abuse

- **Correctness needs no trust:** a manifest is only a claim of leaf
  identities. Each received raw CID, length, offset and request match is
  checked independently, followed by the whole-file sha256 check. Valid leaves
  survive a failed reassembly; undeclared or corrupt bytes never enter the
  persistent inventory. A hostile server learns nothing beyond the fetcher's
  ICE candidates (which any direct connection reveals — the `p`-tag plus
  ygg-first ladder keeps that to peers already reachable).
- **Volume is bounded structurally:** ephemeral kind (relays don't store,
  mute-publish when no listener — the cost of spamming 21006 is the relays'
  fan-out, and relays rate-limit publishers as they already do), bounded source
  selection, `MAX_SESSIONS`/`SERVE_TTL` on the server, one blob per handle, and
  exact manifest matching on every chunk. Distrusted requesters get no chunks;
  trusted requesters follow the ordinary serving policy; unknown requesters
  consume the same welcome allowance as relay content, not a second meter.
  There is also a 64-request per-requester emission cap. The existing shared
  item and byte limits can bind earlier. A chunk-backed whole-file
  compatibility response is charged once for the file, not per DATA frame.
- **`who-has` is a probe, and probes have a face:** signed, addressed to
  candidate set only, and the candidates are exactly the peers the
  fetcher already trusts enough to fetch *events* from. The coordinated
  `ServePolicy`, welcome/content allowances, and separate
  event/blob plane caps apply through `relayleg.ChunkGate`; WebRTC cannot mint
  a second allowance by opening another connection.

## Parameters (recommended defaults)

| name | default | role |
|------|---------|------|
| `WHO_HAS_WAIT` | 8 s | fetcher's collection window (one re-publish at half) |
| `JITTER_MAX` | 2 s | server claim decorrelation |
| `MAX_SERVERS` | 2 | soft cap on concurrent claims per handle (opportunistic — self-visible only; `MAX_SESSIONS` is the enforced bound) |
| `MAX_SOURCES` | 2 | concurrent peer connections for one manifest fetch |
| `SWARM_WAIT` | 250 ms | additional source collection after the first `have` |
| `SWARM_LOOKAHEAD` | 8 pieces | sequential playback window before farther rarest-first selection |
| `MAX_MANIFEST_PIECES` | 512 | piece count accepted when signing, parsing or serving |
| `MAX_MANIFEST_BYTES` | 64 KiB | encoded piece metadata on a signaling event |
| `SERVE_TTL` | 30 s | max session lifetime, incl. idle wait for `offer`/`OPEN` |
| `FETCH_CAP` | 25 s | fetcher's whole-attempt budget (ladder-aware) |
| `EXPIRATION_TTL` | 60 s | NIP-40 tag value on every 21006 |
| `MAX_SESSIONS` | 2 | concurrent served sessions per requesting peer |
| `MAX_CHUNK_REQUESTS` | 64 | emission cap per requester; shared item/byte allowance may bind first |

## Implementation mapping (hyfae v3, ADR 0038)

- Kind `21006` = `network.KindMediaSignal`; events are built and **signed**
  through `network.SignerOfEvents` (the shared signed-emit seam; also newly
  used by the 2100x event-side family, whose emits previously lacked the
  signed `Raw` the wire requires). Chunk manifests extend this kind; no new
  event kind or tag is needed.
- `chunking.Plan` walks a **local** blockstore and returns the balanced UnixFS
  DAG's verified raw leaves and file offsets. Native composition supplies the
  SQLite chunk store's local reads to `media.ChunkStore`; there is no native
  Bitswap exchange. Browser persistence uses the existing `blobfile`
  in-memory/OPFS abstraction, not host `os` calls.
- Verified leaves and root manifests share the existing media cache's
  eviction release. Leaves shared by different roots survive until the last
  referencing root is evicted. A shared chunk is deleted only when no remaining
  root references it. `On Piece Verified` runs only after persistence,
  so a partial downloader can serve a leaf before its whole file is finished.
- `relayleg.ChunkGate` applies the coordinated content `ServePolicy` and the
  welcome meter shared with relay content, so WebRTC cannot mint a fresh
  per-connection allowance.
- `pkg/rtc` owns the pion session (`Manager`, frame codec,
  `engine_native.go`/`engine_js.go` build split — the js build drives the
  browser's own `RTCPeerConnection` through pion's wasm shim, which
  handles configured TURN URLs natively).
- `media.WebRTCSource` is the ladder's first network rung (local →
  **webrtc** → http, ticket 07's reorder — no bridge
  peer needed, the same path the browser tier uses); `(*media.Media).OpenServe`
  is the serve-side fact, handed to `pkg/rtc` as a `BlobOpener` at the
  composition root (`wire_webrtc.go`).
- Candidate capability: kind 11004 `protocols["webrtc-media"] = true` from
  `network.NodeCapabilities`; the fetcher's `#p` subscription is
  `Filter{Kinds:[21006], TagValues{"p":[self]}, GraphScoped:true}`.
- ICE: `stunUrls` config supplies STUN servers; `turnServers` config supplies
  structured `{url, username, credential}` TURN entries for pairs direct ICE
  cannot serve. Current defaults include public TURN entries; settings can
  replace them. HTTP/Blossom remains the final fallback.
- The `Transport` enum gains `TransportWebRTC` ("webrtc") for the NIP-HR
  transport vocabulary; the event-path `Fulfiller` does not mark it
  servable, so a `21004` naming it correctly degrades.

### Status

Tickets 01–02 landed ADR 0038's native and wasm single-source transport.
Ticket 05 adds bounded multi-source UnixFS chunk swarming on the same kind
and sources, including multi-block chunk serving and whole-file compatibility.
This document is the wire contract both tiers and any future
relay-side policy implement against.
