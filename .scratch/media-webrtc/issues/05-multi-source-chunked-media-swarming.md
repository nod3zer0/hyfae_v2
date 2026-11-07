# 05: multi-source chunked media swarming over WebRTC (PeerTube-style)

Type: task
Status: done
Blocked by: 04 (protocol boundary should land first, since this ticket may
want 04's freed-up kind number or at least a clean slate rather than
layering onto a boundary that's still blurry)

## Context

ADR 0038 built the relay-signaled WebRTC blob plane (`backend/pkg/rtc`, kind
21006) explicitly inspired by PeerTube ("we have yggdrasil for direct p2p
media — can we do the same with WebRTC, using the relays as discovery...
Peertube does something similar," `.scratch/media-webrtc/spec.md`) but
shipped it single-source on purpose: `Manager.Fetch` (`backend/pkg/rtc/fetch.go`)
fans out a who-has query, picks the first responder as `winner`, sends every
other candidate `end{cancelled}`, and streams the whole file from that one
peer (`frame.go`'s OK/DATA/END sequence, whole-file sha256 verified only at
the end). The ADR's own note says this "skips bitswap's per-block request
machinery" by design, and a later ticket
(`.scratch/lvp-implementation/issues/21-media-plane.md`) explicitly named
"WoT-ordered source preference... and latency-adaptive racing" as deferred
scope, not an oversight.

A design-review grilling session (2026-11-05) decided to reverse that
tradeoff: real multi-source swarming, modeled on PeerTube/WebTorrent, where
peers currently fetching a piece of media help seed its chunks to others —
the actual mechanism that lets a smaller creator's post go viral without the
traffic bottlenecking on their own upload bandwidth or the first lucky
WebRTC peer.

Key enabling fact found during the session: the chunk scheme does not need
inventing. `backend/pkg/chunking/chunking.go` already builds a UnixFS
balanced DAG (boxo `chunker.DefaultSplitter`, 256 KiB blocks) to compute
every blob's CID, and per `user-testing-readiness/issues/04-media-above-one-chunk-is-addressable.md`,
attachments above one chunk are already named by their DAG root and already
seeded into the swarm blockstore on the native/Bitswap side
(`PutFileChunked`). The gap is narrower than "no chunking exists" — it's
that the WebRTC blob plane's own store/transfer path never participates in
this chunk structure: `media.go`'s HTTP/local store keeps only the
reassembled whole file (`DiscardDAGService`), and `pkg/rtc/fetch.go`'s frame
protocol has no offset/range/piece concept at all (`maxFetchBytes` ceiling,
whole-file-or-nothing transfer, a dropped connection deletes the temp file
and restarts from zero).

## Decisions

1. **Reuse the existing UnixFS DAG chunks, don't invent a new piece-hash
   format.** Stop discarding the DAG when serving over WebRTC; the blob
   plane should address and verify at the same chunk granularity the native
   Bitswap swarm already uses. This is also what makes decision 5 (below)
   natural rather than requiring a translation layer between two chunking
   schemes.
2. **Piece order is playback-ordered, not rarest-first.** The goal is fast
   playback start, not fastest eventual full-swarm completion — sequential
   near the current playback position, with rarest-first only governing a
   look-ahead buffer beyond that.
3. **A peer may seed a chunk it has verified but not yet finished
   downloading the whole blob.** This is the defining "currently watching
   helps others" property; without it, this is still just today's
   single-source model with extra steps.
4. **Verified chunks persist in the existing media LRU cache afterward**
   (`backend/pkg/v3/repository.go`'s media blob eviction, already reviewed
   this session in the retention/eviction work) rather than a separate
   transient-seed-only lifecycle that forgets everything once the viewer
   navigates away.
5. **Native Bitswap holders also seed to browser peers over the WebRTC blob
   plane**, bridging the native and browser pools rather than leaving
   browser users to swarm only among themselves (the smaller, less steady
   population). Natural given decision 1 — both sides address chunks
   identically.
6. **One code path for all blob sizes, gated by a named size-threshold
   constant** for when multi-source actually activates — don't maintain two
   genuinely separate code paths for a 50 KB image versus a 200 MB video.
7. **Chunk-serving goes through the `ServePolicy`/emission-limiter machinery**
   built earlier this session (`backend/pkg/v3/network/serve_policy.go`,
   `emission_limiter.go`) — not exempt from the anti-amplification discipline
   the rest of the protocol now has.

## Scope

- `backend/pkg/rtc/frame.go`: extend the frame protocol with a chunk/offset
  concept (chunk index + its own hash, not just a whole-file `OK{Size}` +
  trailing sha256) so a chunk can be verified independently the instant it
  arrives, from whichever of several peers sent it.
- `backend/pkg/rtc/fetch.go` (`Manager.Fetch`): replace (or extend, behind
  the size-threshold gate from decision 6) the first-responder-wins logic
  with a multi-source fetch that opens connections to several candidates,
  requests different chunks from each per the playback-ordered picker
  (decision 2), and reassembles against the DAG root hash.
- `backend/pkg/v3/modules/media/`, `backend/pkg/chunking/`: stop the
  WebRTC-facing store path from discarding the DAG (`DiscardDAGService`);
  retain chunk-level data for serving, matching what the Bitswap-facing
  store path already does.
- Native-to-browser bridging (decision 5): whatever currently gates "will
  this native node answer a WebRTC who-has query" needs to also check its
  Bitswap-held blockstore, not only the WebRTC-specific media cache.
- A named size-threshold constant (decision 6) and whatever new budget
  constants chunk-serving needs, following `budgets.go`'s documented-
  rationale convention.
- Kind number: per ticket 04's note, decide whether this needs a fresh
  signaling kind or can extend 21006's existing payload — a real design
  question for whoever picks this ticket up, not pre-decided here.

## Out of scope

- Anything about non-media content — explicitly ruled out this session:
  posts, comments, want-lists, and all other events stay relay-only.
- Resuming ticket 04's retired peer-plane in any form.

## Testing

A blob with multiple available sources gets its chunks requested from more
than one peer in parallel, reassembles correctly, and verifies per-chunk
(not only at the end). A single-source case falls back to behavior
equivalent to today's — no regression when only one peer has the content.
Playback can begin before every chunk has arrived, given chunks near the
current position are prioritized. A native peer holding content only via
Bitswap successfully serves a chunk to a browser peer over WebRTC. Chunk
requests from an unknown/distrusted peer are capped/refused per the existing
`ServePolicy` verdicts, mirroring the tests already written for the
want-list emission limiter.

## Implementation (2026-11-07)

Implemented over the existing kind 21006 signaling boundary. No new kind or
Nostr tags were needed. `have` now carries a bounded canonical manifest; a
chunk-capable requester opens the same reliable ordered data channel with
`OPEN{swarm:true}`, then exchanges independently identified `REQUEST`/`CHUNK`
frames. A peer without a compatible manifest stays on the original whole-file
protocol. See `docs/nips/webrtc-signaling.md` for the wire and policy contract.

- `pkg/chunking` walks the existing UnixFS balanced DAG locally and verifies
  every visited block. Each received raw leaf must match its requested CID,
  exact index, offset and size; the reassembled file must also match the
  original size and SHA-256.
- One fetch selects up to two sources by default and opens both simultaneously.
  Piece dispatch starts after the selected connection attempts resolve, so a
  fast source cannot consume a short file while the second channel is still in
  SDP. The picker consumes a configurable eight-piece sequential playback window
  first, then uses source rarity with file order as the tie-breaker. Completed
  callbacks are allowed out of order. `FetchPosition` is the scheduler input;
  no frontend playback-position integration is claimed here.
- Verified leaves persist immediately and can be advertised before full-file
  completion. Completed files regenerate the DAG locally; no peer request is
  allowed to trigger a Bitswap retrieval. The composition installs a bridge to
  the native blockstore only. Media eviction and corrupt-file cleanup release
  the retained manifest and leaves without deleting the independent native
  blockstore. Shared leaves survive until their last manifest is released.
- The existing serving policy applies before local chunk reads. Unknown peers
  consume the same welcome item/byte allowance as relay content; distrusted
  peers are refused. A separate 64-request bound does not replenish or weaken
  that shared allowance. Existing whole-file policy and emission limits remain
  in force.
- One protocol covers all blob sizes. Signaled manifests are capped at 512
  pieces and 64 KiB encoded metadata, within the existing 256 MiB transfer cap.
  Above a manifest limit a compatible source serves the whole-file dialect; a
  native-only holder reassembles that view from locally verified leaves.

## Verification

- Real native WebRTC tests cover two sources contributing different pieces,
  single-source chunking, recovery after a corrupt contributor, policy refusal
  with verified-partial retention, playback/rarest-first scheduling, and
  advertising a root with only one verified downloaded leaf. Five consecutive
  RTC package runs passed after fixing the post-connection dispatch barrier.
- Real native SQLite and blockstore integration covers a Bitswap-only holder,
  including a manifest-aware client and an old whole-file client against the
  production opener fallback. It asserts that no whole-file media row exists.
- Real media-cache eviction tests cover removal of the whole-file row/path,
  manifest, leaves and root directory, and preservation of shared leaves.
  Five consecutive media package runs passed after wiring the production
  eviction release hook. Native signaling and shared-policy tests passed.
- The targeted RTC/relay-leg and chunk-storage race checks passed. The complete
  native backend suite passed with `go -C backend test -tags sqlite_fts5 ./...
  -p 1 -count=1`.
- `make -C backend wasmtest` passed for blobfile, rtc, media and the selected
  cmd/hyfae_ffi wasm tests. Native and supported `nop2p` browser production
  executables built to external temporary paths, and native and browser vet
  passed for the affected packages. (Building the browser tier without its
  required `nop2p` tag is unsupported and fails in existing libp2p/Yggdrasil
  dependencies.) No Flutter code changed.

These tests establish native Pion transport, native SQLite storage and compiled
Go's wasm test execution under Node. They do not exercise a live Flutter
browser application, an actual browser media element, or real video playback.
The native media suite still emits its expected `no peers to seed to` warning
in an unhealthy fan-out fixture while passing. The broad suite previously
exposed two unrelated flaky tests; both passed five isolated reruns and the
final complete suite passed. The pre-existing media `Precache` test race is
outside this ticket; the new chunk and RTC paths have their own passing race
checks.
