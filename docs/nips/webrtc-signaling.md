# WebRTC Media Signaling over Nostr Relays

`draft` `optional`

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

JSON in `content` (the established encoding for this kind family):

```json
{ "op": "who-has", "from": "<stamped>", "handle": "H", "sha256": "<hex>", "cid": "bafy…" }
```

| op | sent by | adds | meaning |
|----|---------|------|---------|
| `who-has` | fetcher → candidates | — | "anyone here hold sha256 X? fetching for handle H" (size is learned at `OK`, the fetcher does not know it yet) |
| `have` | server → fetcher | `size` | "I hold X and can serve it now" (first-two-claim, then suppress) |
| `choose` | fetcher → chosen server | | "you serve it" — releases the other claimants |
| `offer` | fetcher → chosen server | `sdp` | SDP offer (glare-free: the fetcher always offers) |
| `answer` | server → fetcher | `sdp` | SDP answer |
| `ice` | either → the other | `candidate` | one trickle ICE candidate (`{candidate, sdpMid, sdpMLineIndex}`) |
| `end` | either → the other | `reason` | `done` \| `cancelled` \| `failed` — session teardown |

Optional everywhere: `cid` (the blob's content address, carried so the
receiver can name the blob in its store without re-deriving).

## Protocol

### Fetcher

1. Rank candidates: peers announcing the `webrtc` capability (kind 10094 tag
   `["webrtc","1"]`), preferring peers with **no** yggdrasil capability —
   for them this is the only direct path; ygg-capable peers should already
   have answered on the event/mesh tiers.
2. Publish `who-has` (p = candidate set, one event per candidate set,
   recipients repeatable) to the relays the fetcher's own requests use
   (outbox ∪ pins ∪ graph coverage — the standard publish plan). Wait
   `WHO_HAS_WAIT` (8 s); re-issue once at the halfway mark (ephemeral mute);
   collect `have`s.
3. `choose` the first (or best) server; `end cancelled` to the rest.
4. Create the `RTCPeerConnection` with the configured ICE server list
   (public STUN; **no TURN** — pairs that need a relay fall back to HTTP).
   Set local description, publish `offer`, trickle every gathered candidate
   as an `ice` event.
5. On `answer`: set remote description; feed incoming `ice` events; on
   connection, open the negotiated data channel `"hyfae-media/1"`
   (ordered, reliable), send `OPEN`, stream to a temp file.
6. **Verify.** The bytes are accepted only under the blob's sha256 — the
   transfer's own hash gate, identical in posture to NIP-HR's signature
   verification and the HTTP tier's content-hash check. A mismatch or a
   `ERR` frame ends the session `failed`; the client is free to try the next
   source, and a mirror is always next.
7. Any give-up path: publish `end{failed|cancelled}` — servers hold the
   blob open until `end` or `SERVE_TTL`.

### Server

1. On `who-has` matching its `#p` subscription: check the media store for
   `x`. Not held → stay silent.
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
   exchange `ice`, accept the data channel. On `OPEN`: **re-check
   possession** (the who-has→OPEN window can outlive a cache eviction) then
   stream `OK{size}` `DATA*` `END`, or `ERR`. A lying server survives no
   longer than the fetcher's next hash check.
4. Bound concurrency and duration: at most `MAX_SESSIONS` per peer, session
   lifetime ≤ `SERVE_TTL` (30 s), bytes counted into whatever emission
   budget the implementation enforces (see Amplification).

### Data-channel frames

Single channel, binary, `[1-byte type][payload]`; `OPEN`/`OK`/`ERR`/`END`
carry JSON, `DATA` carries raw bytes.

| type | name | payload |
|------|------|---------|
| 0 | `OPEN` | `{"sha256": "…", "cid": "…?"}` |
| 1 | `OK` | `{"size": n}` — possession re-confirmed |
| 2 | `DATA` | blob bytes continuation |
| 3 | `END` | `{"sha256": "…"}` — all bytes sent, hash echoed |
| 4 | `ERR` | `{"reason": "…"}` — terminal for this attempt |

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

- **Correctness needs no trust:** the sha256 gate accepts nothing a peer
  chose; a hostile server burns its own bandwidth on bytes that are
  deleted, and learns nothing beyond the fetcher's ICE candidates (which
  any direct connection reveals — the `p`-tag plus ygg-first ladder keeps
  that to peers already reachable).
- **Volume is bounded structurally:** ephemeral kind (relays don't store,
  mute-publish when no listener — the cost of spamming 21006 is the relays'
  fan-out, and relays rate-limit publishers as they already do), first-two
  `have` claims, `MAX_SESSIONS`/`SERVE_TTL` on the server, and one blob per
  handle.
- **`who-has` is a probe, and probes have a face:** signed, addressed to
  the candidate set only, and the candidates are exactly the peers the
  fetcher already trusts enough to fetch *events* from. WoT-scaled
  per-identity budgets (NIP-HR layers 2-4) apply to this kind unchanged —
  and, as there, remain planned rather than coded; what ships is the
  structural layer.

## Parameters (recommended defaults)

| name | default | role |
|------|---------|------|
| `WHO_HAS_WAIT` | 8 s | fetcher's collection window (one re-publish at half) |
| `JITTER_MAX` | 2 s | server claim decorrelation |
| `MAX_SERVERS` | 2 | soft cap on concurrent claims per handle (opportunistic — self-visible only; `MAX_SESSIONS` is the enforced bound) |
| `SERVE_TTL` | 30 s | max session lifetime, incl. idle wait for `offer`/`OPEN` |
| `FETCH_CAP` | 25 s | fetcher's whole-attempt budget (ladder-aware) |
| `EXPIRATION_TTL` | 60 s | NIP-40 tag value on every 21006 |
| `MAX_SESSIONS` | 2 | concurrent served sessions per requesting peer |

## Implementation mapping (hyfae v3, ADR 0038)

- Kind `21006` = `network.KindMediaSignal`; events are built and **signed**
  through `network.SignerOfEvents` (the shared signed-emit seam; also newly
  used by the 2100x event-side family, whose emits previously lacked the
  signed `Raw` the wire requires).
- `pkg/rtc` owns the pion session (`Manager`, frame codec,
  `engine_native.go`/`engine_js.go` build split — the js build drives the
  browser's own `RTCPeerConnection` through pion's wasm shim and rejects
  TURN URLs by construction).
- `media.WebRTCSource` is the ladder's third rung (local → bitswap →
  **webrtc** → http); `(*media.Media).OpenServe` is the serve-side fact,
  handed to `pkg/rtc` as a `BlobOpener` at the composition root
  (`wire_webrtc.go`).
- Candidate capability: kind 10094 `["webrtc","1"]` tag → `webrtc_cap`
  column; the fetcher's `#p` subscription is `Filter{Kinds:[21006],
  TagValues{"p":[self]}, GraphScoped:true}`.
- ICE: `stunUrls` config, default public STUN list; **no TURN field, code
  path, or plan exists** — the HTTP/Blossom tier is the fallback.
- The `Transport` enum gains `TransportWebRTC` ("webrtc") for the NIP-HR
  transport vocabulary; the event-path `Fulfiller` does not mark it
  servable, so a `21004` naming it correctly degrades.

### Status

Landing with ADR 0038 (`.scratch/media-webrtc/` tickets 01-02): native
tier, then the wasm tier on the same `pkg/rtc` sources. This document is
the wire contract both tiers and any future relay-side policy implement
against.
