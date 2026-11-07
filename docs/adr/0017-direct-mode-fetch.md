# Retired: direct mode fetches Nostr events from known peers

Date: 2026-11-07 (retirement; original decision predates it)
Superseded by: ADR 0051

## Status

Retired. Direct event transfer is no longer part of the protocol.

## Historical decision and why it changed

The original decision allowed a responder to return requested events over an
authenticated connection to a known peer instead of publishing them to the
relay where it had seen the request. That avoided reflecting traffic at a
requester-named third party and reused the existing serve policy.

The WebRTC implementation later grew `DirectFetcher`, `PeerManager`,
`SourceSelector`, peer sessions (`hyfae-peer/1`), kind-21008 signaling and
kind-11003 discovery. This second event fabric duplicated the want-list and
relay fetch protocol (ADR 0015), while violating the intended transport
boundary: WebRTC exists to move media blob bytes, not Nostr events.

ADR 0051 therefore makes relay `SeenOn` provenance the only response routing
for event requests. Relay serving and its trust/budget policy remain. The
historical `transport` negotiation in early NIP-HR drafts must not be read as
a live direct-event capability.
