# 08 — Flow: P2P media between two browser tabs over the local hub (stretch)

Status: open
Blocked by: 01, 06
Type: prototype

## The ticket

The wasm P2P tier has never had an automated two-party test: the
fabric (hyfsim) proves the Go half under Node, and the live sessions
are the only evidence the browser half works at all — which is exactly
how the cooldown-burn bug (2026-12-06) survived. The flow:

1. two pages, one profile each (the harness needs a multi-profile
   driver mode — separate user-data-dirs), both pointed at the local
   hub via relay.add;
2. tab A seeds a blob (media.put of a harness-provided image);
3. tab B resolves it (`media.get` through the bridge, sha256 from the
   driver);
4. assert B's get answers `source: webrtc` and the bytes verify — the
   who-has/have/choose handshake ran over the local hub between two
   real browser engines.

## Why prototype-typed

The plumbing questions outnumber the assertions: two Chromium
instances against one khatru hub (fine), two wasm engines in one
machine's RAM (the 256 MiB cache budget ×2), the RTCPeerConnection
pair between two same-origin tabs (host candidates — should connect
loopback ICE fine), and the candidate discovery (capability documents
must cross the hub — they will, kind-11004 publishes at boot). If the
harness fights back past a day, the fallback documented in the spec
(one tab + the driver acting as holder through a second engine
instance in-process) still proves the wire contract.

## Acceptance

Green twice, no flake; the who-has/have log lines from BOTH engines
captured in the report as the proof the signaling crossed the hub.
