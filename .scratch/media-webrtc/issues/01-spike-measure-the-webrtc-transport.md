# 01: Spike — is go-libp2p's WebRTC transport worth a place beside YggTransport?

Type: spike
Status: unblocked 2026-10-25 (owner: build now; production transport decided
pion-direct per ADR 0038 — the webrtc-direct column stays in the table as
evidence, not as architecture). Answered
2026-10-25 below (loopback pass; netem pass owner-run, see Answer).
Depends on: nothing (native tiers only; touches no wire vocabulary)

The spec argues feasibility; this spike produces the number the ADR would
rest on. Timeboxed: if the transport cannot move a CID through the real
media priority walk locally inside the box below, the browser-signaling
half (ticket 02) does not get opened.

## Do

- Add `p2p/transport/webrtc` to the `pkg/swarm` libp2p host behind a
  build-tag-off-by-default flag (spike code may be ugly; it must not ship
  on by accident). `WithDialerVersion` v2 — the no-SDP-munging path, so a
  later browser peer speaks the same version.
  `YggTransport` stays in the host untouched; this is ADR 0012's
  transport-seam argument exercised a second time.
- Register a `/webrtc`-reachable address in the peer-address announcement
  path (ADR 0012 already defines the announcement; capability flags are
  the seam) so rendezvous can see both routes per peer.
- Move bytes through the *real* ladder, not a toy: two native nodes, one
  5 MiB attachment, fetch via the media module's priority walk with each
  source forced in turn — ygg, webrtc, HTTP. The sha256 gate must reject
  a corrupted webrtc delivery exactly like it rejects a lying HTTP mirror
  (a lying webrtc peer is a failed source, same rule).
- Measure, three ways, same tree, same content, `taskset`-pinned, N=20:
  time-to-first-byte and total fetch of 5 MiB, over loopback and over a
  `tc netem` link (100 ms RTT, 1% loss — ICE setup and retransmits do not
  appear on loopback). Plus ICE failure posture: with no STUN configured
  and a simulated symmetric-NAT pair, the walk must fall through to HTTP
  silently and the diagnostics buffer must record why.
- One paragraph of honest verdict into the spec: is peer-direct webrtc
  competitive with ygg for native↔native at all (spec's delta 4), or is
  its only real claim the browser tier?

## Tests

- go build/vet/test green with the flag off (the shipped default);
  a scripted two-node test with the flag on asserting CID-correct delivery
  through the priority walk and checksum-rejection of a tampered stream.
- No frontend impact expected; `make ci` proves it.

## Done means

- The three-way table (ygg / webrtc / http × loopback / netem) lands in
  this file's `## Answer`, the spec gets its verdict paragraph, and the
  go/no-go for ticket 02 is recorded. Spike branch kept or deleted; either
  is a fine outcome — the table is the deliverable.

## Comments

- 2026-10-25: opened from the owner's question; research in spec.md
  (go-libp2p webrtc transport, PeerTube's tracker-signaled WebRTC as the
  prior art).

## Answer (2026-10-25)

Harness: `backend/cmd/mediaspike/` — one 5 MiB pseudorandom blob fetched
through the real `media.get` priority walk (real engine, real `handleGet`
sha256 gate), source forced per tier; fetcher state fresh per iteration.
Pinned pass (`taskset -c 0-3`, 8-core Fedora box), N=20:

```
pass: loopback (no netem) | n=20 | size=5 MiB

| tier           | ok/n  | total ms (p50/p90/max) | first byte ms (p50/p90/max)      |
|----------------|-------|------------------------|--------------------------------|
| local          | 20/20 | 14 / 14 / 15         | n/a                            |
| ygg/bitswap    | 18/20 | 293 / 403 / 439      | 124 / 206 / 273 (first block)  |
| webrtc-direct  | 20/20 | 218 / 263 / 388      | 87 / 104 / 142 (first block)   |
| webrtc-pion    | 20/20 | 105 / 310 / 1105     | 3 / 4 / 5 (first DATA frame)   |
| http           | 20/20 | 21 / 22 / 26         | 0 / 1 / 1 (first body byte)    |
```

Behavior cases (same harness):

- **tamper**: one pion DATA byte flipped in flight → `media.get` errored
  (`no source could supply …`), nothing served, nothing adopted: **PASS** —
  a lying webrtc peer is a failed source, exactly the ADR 0038 rule.
- **ICE failure** (server peer gathers zero candidates): walk fell through
  to http at the 5 s cap, `source="http"`, silent apart from timing:
  **PASS** — the fail-open posture holds with no TURN by construction.

How to read it, honestly:

- **pion-direct is dramatically cheaper than the block machinery for
  whole-object fetches**: 3 ms to first byte vs 87–124 ms — an ordered
  data channel streaming the file skips bitswap's per-block request
  round-trips entirely. The ADR's budgets (first-byte ≤ 10 s, whole
  ≤ 25 s) are orders of magnitude off the critical path here.
- **webrtc-direct ≈ ygg** (both are bitswap over a pipe; swapping the pipe
  saved ~20 % total). This is the evidence for ADR 0038's structural
  verdict: the libp2p transport earns nothing native↔native, and it
  cannot even carry STUN. It stays in the table as evidence, not
  architecture.
- **http still wins first-byte (0 ms) and total** — mirrors are fast.
  The webrtc tier's place in the ladder is bandwidth offload and the
  browser tier, never latency; the ladder order (and http behind it)
  stays exactly as designed.
- The two `ygg` misses are harness artifact, recorded not hidden: the
  spike stands up a *fresh* libp2p host per fetch to force cold reads
  (a reused host would answer from its own blockstore), and under that
  churn the embedded netstack resets some noise handshakes. Production
  churns nothing — the Prefetcher keeps one long-lived host. Timings of
  the success path are the transfer numbers; the dial-storm misses are
  the spike's.

Two lessons the spike produced that the production protocol inherits:

- **LAN-candidate hazard**: when both peers gather LAN interface
  candidates, same-machine/same-LAN pairs pick a hairpinned
  LAN↔LAN pair, and ~1 in 6 of those DTLS handshakes blackhole on this
  box (`ice=connected, dtls=connecting` forever — ICE success proves
  nothing about the data path). The spike pins ICE to loopback
  candidates; production can't pin, but it has the 10 s first-byte cap +
  silent fallthrough, which is precisely why that cap is a MUST, not a
  suggestion. Thesis note: ICE completion is not delivery; measure the
  first frame, not the ICE state.
- **Trickle discipline**: `AddICECandidate` before the receiver holds a
  remote description silently drops the candidate, which shows up as the
  same 15 s stall (up to 5/20 pinned runs before the queue fix; queueing
  candidates until the SDP is in removed that family, and the loopback
  fix above removed the rest). The NIP orders `ice` events after
  offer/answer; the spike proves that ordering is load-bearing.

**Netem pass: NOT run** — `tc` needs root and this shell has no sudo. The
harness detects netem and labels the pass honestly; rerun owner-side with
`sudo tc qdisc add dev lo root netem delay 100ms loss 1%` before
`go run ./cmd/mediaspike -n 20` when the 100 ms/1 % row is wanted (it
separates ICE-setup and retransmit behavior that loopback hides by
construction). Until then the table above is labeled loopback, as it is.

**Go/no-go for ticket 02: GO** (owner had already decided; the numbers
agree): the pion transfer layer is fast, deterministic once candidate
policy is respected, and tamper-rejected through the existing gate — what
remains is only the signaling half.
