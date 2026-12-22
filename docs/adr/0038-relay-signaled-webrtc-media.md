# Relay-signaled WebRTC media

Date: 2026-10-25
Status: accepted — landed 2026-10-26 across the native and browser
tiers; the live two-tab browser acceptance is pending as a recorded manual
check (`.scratch/media-webrtc/` ticket 02), not as an open design question.

## Context

The media ladder (ADR 0009's module, as amended) resolves a blob as: local
store → swarm strategies → HTTP. On native builds the swarm tier is Bitswap
over a libp2p host whose transport is embedded Yggdrasil (ADR 0012); on the
browser build it is nothing. The WASM engine ships `-tags nop2p`: its swarm is
the announcing stub, so a browser node publishes peer-address and content
announcements it can never act on, and every attachment it renders arrived by
HTTP. A browser cannot open raw TCP or UDP, so among in-browser P2P
transports WebRTC data channels are not the fastest option — they are the
only one that exists.

Discovery is not the open question; the project settled it in ADR 0012: no
DHT, because "relay-gossiped local signaling is both faster and better
suited" than Kademlia for a network whose members already publish to known
relays. Whatever new transport the media plane gains inherits that discovery
and needs only its own handshake channel.

PeerTube is the existence proof for the shape. As verified against its
`develop` tree on 2026-10-25: playback P2P was modularized out of core into
the `@peertube/p2p-media-loader` library, but the mechanism is unchanged —
BitTorrent-style tracker announces, a WebSocket endpoint carrying the
signaling ("the web player needs at least one websocket (wss://) tracker"),
a configured public STUN list, and a permanent HTTP fallback with P2P
opt-in per video. The restructure is itself the caution: PeerTube's first
in-core WebRTC player was reworked once precisely because P2P trades
first-byte latency for origin egress savings — a win measured in server
bandwidth cost, not in speed for the viewer. Any claim this ADR makes about
WebRTC being "faster" would repeat the mistake the restructure corrected;
what is claimed instead is *directness* (one peer hop instead of a mirror
round trip, fewer mesh forwards than the yggdrasil tier) and *capability*
(the browser tier gaining a direct path at all). The scoreboard this ADR
commits to is cohort delivery success rate and per-fetch time against the
existing tiers, not against IPFS folklore.

Two facts from source decided the transport choice. First, go-libp2p's
bundled WebRTC transport is webrtc-*direct* only — its SDP handshake rides
custom UDP packets its own `udpmux`, its `Protocols()` is
`P_WEBRTC_DIRECT`, and its `webrtc.Configuration` is built with a
deterministic DTLS certificate and nothing else: no ICE servers, and no
option that adds any (`p2p/transport/webrtc/transport.go` at v0.49.0). It
can neither speak through a signaling channel we operate nor traverse a
single NAT — structurally. Second, `pion/webrtc/v4` — already in the module
graph as go-libp2p's indirect dependency, so zero new modules — ships a
complete `js/wasm` build: `peerconnection_js.go` wraps the browser's own
`RTCPeerConnection` including `iceServers` pass-through, and
`datachannel_js.go`/`sctptransport_js.go` implement data channels over it
(the shim even *rejects* TURN URLs). One Go sourcebase can therefore drive
WebRTC on Android, Linux and in the browser tab.

A pre-flight read of the send path found the prerequisite: every
coordination event the NIP-HR family emits (want-lists, Have, fetch requests
and rejects) is built by `eventNote`, which stamps no `Raw`;
`wssConn.Publish` refuses exactly those notes ("carry, don't transcode",
ADR 0002), and nothing between the `Backfill`/`Fulfiller` and the wire signs.
The family has been publishing into the void and queueing silent retries.
The signaling this ADR adds must be signed at emission anyway, so the shared
signed-emit seam (the `Watermark.SignedNote` pattern) lands as part of it.

## Decision

**pion-direct is the production WebRTC path, not go-libp2p's transport.**
Sessions are managed by a new `pkg/rtc` — pion and stdlib only, deliberately
free of libp2p, compiling for native and `js/wasm` alike, with a thin
`engine_native.go`/`engine_js.go` split for the seams that only exist on one
side (a UDP listener and `SettingEngine` tweaks are native; under `js` ICE
belongs to the browser). The measurement harness (ticket 01) still records a
webrtc-direct column through the real priority walk, so the thesis numbers
cover it; the architecture never depends on it.

**One new ephemeral kind: 21006 `KindMediaSignal`**, the sixth member of the
2100x family, with every operation `p`-tagged to named recipients — including
the discovery op (`who-has`, addressed to the candidate set rather than
broadcast). A relay not named by a `p` tag never sees signaling at all, and
what a named relay sees is metadata only: `{p, x = sha256, h = handle}` plus
a NIP-40 `expiration` of sixty seconds. The payload rides `Note.Content` as
a JSON object with `op ∈ {who-has, have, choose, offer, answer, ice, end}` —
the established `eventNote` convention, with `From` stamped from the event
author on parse, never from the payload. Spec:
`docs/nips/webrtc-signaling.md`.

**The handshake follows the WebTorrent convention: the fetcher offers.** A
fetcher ranks candidates, sends a signed `who-has`, waits ≤ 8 s for `have`
responses (servers answer with jitter, first-two-claim then suppress — the
Fulfiller's discipline reused), sends `choose` to one and `end cancelled` to
the rest, creates the `RTCPeerConnection`, and trickles `offer` + `ice`
events; the server answers in kind; bytes stream on an ordered, reliable
data channel labeled `hyfae-media/1` as `OPEN{sha256,cid}` → `OK{size}` →
`DATA*` → `END`/`ERR`. The fetcher writes a temp file and returns it to the
ladder, where **`handleGet`'s sha256 gate remains the only acceptance test**:
a lying server is a failed source, and the walk continues — exactly the rule
the HTTP tier already enforces against a lying mirror.

**Signaling answers go where the request came from.** The delivery rule of
NIP-HR (ADR 0017) transfers verbatim: no operation of 21006 names a
destination; responses are published to the relays the responder *saw* the
request on (`SeenOn`), and the fetcher listens on the relays it published
to. The subscription a peer stands for 21006 carries `#p = self` on the wire
REQ, so SDP and ICE candidates travel only to peers whose live subscription
names them.

**Serving reads the v3 media store, not the blockstore.** The serve side
opens blobs through a new `Media.OpenServe` (resolve by sha256/CID, verify,
corrupt-means-drop), exposed to the session manager as a `BlobOpener`
closure at the composition root — the `SetOnPut`/`SetFetch` doctrine: policy
outside, facts inside. Because it reads the same store `handleGet` fills,
bytes that arrived by HTTP become serveable over WebRTC immediately, and the
browser tier — whose media store is filled by the same op — both fetches
*and* serves. The bitswap tier's separate non-reseeding asymmetry is
untouched and stays out of scope.

**Ladder position and budget.** `webrtc` slots between bitswap and HTTP on
every tier. The tier caps itself — who-has 8 s, first byte 10 s, whole fetch
25 s — under the operation context the module hands it, because the front
end's `media.get` budget is 60 s and the ladder must not become the reason
it expires. It ships **enabled by default** for the test cohort, with a
runtime off-switch (`mediaWebrtc.enabled`) for A/B measurement runs; every
failure mode — no responders, ICE failure, timeout, lying peer — exits as a
source decline, which the walk already treats as "try HTTP", plus one
structured warning with the phase that failed. A WebRTC failure is a
measured outcome, never an error state the app shows.

**Public STUN, and no TURN anywhere.** ICE uses a configurable list of
public STUN servers (PeerTube's three as the shipped default) — the
"service that shows you your address from outside". TURN is absent by owner
decision and reinforced by the js shim's own rejection of TURN URLs: pairs
that need a relay fall back to HTTP, and their share becomes a cohort
measurement rather than new operated infrastructure.

**Capability is announced as a tag, not an address.** The peer-address
announcement (kind 10094, ADR 0012) gains `["webrtc","1"]` when the node's
rtc manager is live; browsers announce it too — they hold no listen
address and need none, since their ICE gathers ride the signaling events.
Consumers gate on the capability column, not on multiaddr ordering.
The privacy rule — WebRTC hands real interface addresses to whoever ICE
completes, while yggdrasil hands pseudonymous `0200::/7` — is enforced by
ladder *order*: bitswap-over-ygg runs first, so between two native peers
WebRTC fires only after the pseudonymous path already failed. Candidate
ranking is the second belt: peers with no ygg capability (browsers) first.

**Signed emission is a seam, not a special case.** `MediaSignal.SignedNote`
is built on a shared `SignerOfEvents`-based helper that the existing
coordination emits are routed through in the same push — the pre-flight
fabric assertion proves the gap and the fix. The blob plane is the family's
first member that could demonstrably reach a relay; making the rest of it
do so is the same line of work.

**The browser tier's file plane is the `pkg/blobfile` seam, because Go's
browser syscalls have no filesystem.** Phase C's investigation step
("what path does the WASM media tier use TODAY") resolved to: none —
Go's `js/wasm` layer answers ENOSYS for every fs operation in a browser,
so the media walk died at its first `os.CreateTemp` below every rung, and
`OpenServe` could not reopen what a fetch had just written. The seam is
one build-split pair under the module's existing path discipline: a
native twin delegating to `os` verbatim (the native suite IS its
specification) and a js twin keeping blob bytes in a process-lifetime map
keyed by the same path strings — store rows, `GetResponse.Path` and CID
filenames keep working; only what `open()` means differs. The js twin's
honesty is bounded on purpose: blobs live as long as the tab, OPFS-backed
rows name dead keys after a reload, and the module's existing corrupt-row
posture (open fails → drop row → re-fetch heals) already answers exactly
that as a miss. OPFS-backed blob files are the recorded follow-up. Bytes
reach Flutter through one new export, `hy_read_blob(path) → Uint8Array |
null` — deliberately beside the JSON `hy_*` envelope, not inside it,
because JSON has no binary arm and megabytes of JPEG do not belong in
base64; the Dart half is a conditional-import seam whose native tier is
"the path is the artifact" and whose web tier feeds `Image.memory`.
The gate that makes any of this testable is Node running the wasm
binaries (`make -C backend wasmtest`), with its own recorded trap: under
Node `os` is the real host disk, so the twin never delegates to `os` and
no js test asserts a blob path through it — the suite grades the browser
twin's contract, never Node's disk.

## Consequences

**Wire-additive.** One ephemeral kind, no REQ-shape change, no feature a
stock relay must add: khatru hubs fan 21006 to matching subscriptions like
any ephemeral, never store it, and mute-publish it when nobody listens —
which is why the requester re-publishes `who-has` once mid-window and the
cohort reports a have-response rate: ephemeral delivery failure is silent
by design and this design has to measure its own silence.

**A signaling spam surface is opened, and priced.** `who-has` is signed,
addressed to peers who *both* announced the capability and share the
asker's graph, carries a sha256 the asker must already know, and costs the
asker nothing to fake but reputation to burn; `offer` travels only after a
`have` from the peer and a `choose` back. A spammer can dox nothing they
can see: SDP appears only inside events the victim's own subscription
requested. Byte-level budgeting (NIP-HR layers 2-4) remains unbuilt for
this family as it already was for its event-side siblings; what is
structural here is destination-binding (SeenOn), recipient-scoping (`#p`),
and non-acceptance by default (the sha256 gate).

**Wasm gets bigger; the delta is recorded, not waved at.** pion's js shim
is a thin wrapper, but the Go media plane around it joins the browser
binary; the build-size delta lands in ticket 02, and `-tags nowebrtc`
becomes the documented ship posture if it ever exceeds a good reason.

**The timeout stack becomes visible.** A worst-case ladder (bitswap 45 s +
webrtc 25 s) already exceeds the front end's 60 s for `media.get` once both
tiers miss and stall — pre-existing with bitswap plus a slow mirror; the per-tier
times in the measurement table and the `webrtc` cap chosen not to add the
full 25 s to every failure path are the mitigation, and harmonizing the
timeout stack is a named follow-up.

**Event-content delivery over WebRTC stays future work.** The `webrtc`
transport token enters the `21004`/`21005` vocabulary, but the event-path
Fulfiller never marks it servable, so a fetch request naming it correctly
degrades to the next transport. What ships is the blob plane.

**Nothing here makes WebRTC outrank anything.** The ladder stays
local → bitswap (ygg) → webrtc → http, on every tier, native and browser.
The claim under measurement is capability for the browser tier and a second
peer path for the native tiers; the honest failure mode is "it fell through
to HTTP 9 % of the time at median 340 ms of attempt", and the ticket 01
table plus the cohort telemetry is where that sentence gets its numbers.

## Amendment (2026-11-13, media-webrtc tickets 07/12)

Two of this ADR's positions were superseded by ticket 07's resolved
decisions, recorded here so the reader does not have to trust folklore:

1. **TURN is now a config knob, not a forbidden scheme.** The no-TURN
   posture below ("TURN = an operated server … HTTP fallback covers the
   failure today") served until the ladder reorder made WebRTC the
   first network rung — at which point the fraction of pairs direct ICE
   cannot serve had no intermediate tier at all. `mediaWebrtc.turnUrls`
   appends a host-operated TURN relay after the STUN list; the default
   list stays STUN-only, and HTTP/Blossom remains the final fallback.
2. **The ladder is reordered: local → webrtc → bitswap/ygg → http.**
   "Nothing here makes WebRTC outrank anything" held while the routed
   P2P path outranked a fresh ICE negotiation; ticket 07 reversed the
   call — WebRTC needs no bridge peer, connects directly once ICE
   succeeds, already carries chunked verified media, and is the same
   path the browser tier uses, so the native tier no longer sits on a
   transport the browser tier cannot share. The relays-as-trackers
   transport boundary (events over relays, media bytes over WebRTC)
   is untouched by both changes.

## Amendment (2026-12-22): reviewable severe-media retrieval

A trusted `csam` or `nonconsensual-sexual-content` media label pauses automatic
precache and retrieval through `media.get`. If automatically cached bytes
arrived before the label, moderation removes only their unpinned cache rows;
explicit pins are preserved. The accusation remains reviewable: an explicit
reader request uses `media.get {ephemeral:true}`, which performs the same
source walk and SHA-256 verification but returns transient render bytes instead
of admitting them to the durable store or retention inventory. Direct inline
image loads wait for the label read, and the gallery/fullscreen viewer carries
the same ephemeral choice. There is no special evidence flow and no permanent
preview prohibition.
