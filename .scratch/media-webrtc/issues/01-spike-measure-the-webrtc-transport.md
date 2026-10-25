# 01: Spike — is go-libp2p's WebRTC transport worth a place beside YggTransport?

Type: spike
Status: unblocked 2026-10-25 (owner: build now; production transport decided
pion-direct per ADR 0038 — the webrtc-direct column stays in the table as
evidence, not as architecture). In progress.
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
