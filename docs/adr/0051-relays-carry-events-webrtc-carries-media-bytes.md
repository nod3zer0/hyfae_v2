# Relays carry every event; WebRTC carries media blob bytes only

Date: 2026-11-07
Status: accepted
Supersedes: ADR 0017

## Context

A direct WebRTC event-fetch tier duplicated the existing relay want-list and
fetch protocol. Its sessions, discovery announcements and signaling made
"peer transport" mean both arbitrary Nostr events and media blobs, although
the media design (ADR 0038) only needs the latter.

## Decision

Nostr relays carry every event: posts, replies, ratings, flags, wiki content,
want-lists, trust shares, coordination messages and signaling events. Event
retrieval uses the relay want-list protocol in ADR 0015.

WebRTC is exclusively a peer-to-peer media-blob byte transport, with its
handshakes sent as relay events. It has no general-purpose event session,
request channel or fallback. The separate optional relay substrate and
libp2p media block exchange are not licenses to reintroduce direct fetching
of Nostr events.

A future transport shortcut for events must change this ADR explicitly and
explain why the existing relay protocol cannot meet the requirement; it is
not an implementation detail that can be added silently.

## Consequences

**Follow-up, 2026-11-16:** native Yggdrasil/libp2p and the Bitswap exchange
are retired. Event transport remains relay-only; media retrieval is local,
then relay-signaled WebRTC, then HTTP/Blossom. Local verified chunk storage
still serves WebRTC but no native swarm host or Swarm configuration exists.

`DirectFetcher`, `DirectServer`, peer event sessions and their selection and
discovery machinery are removed. Kinds 21008 and 11003 are retired and their
numbers must not be reused for another purpose without a new protocol review.

Relay want-lists, fetch requests, serving policy, contribution accounting and
ranking remain. Media kind 21006, the `rtc.Manager`, STUN configuration,
transfer limits and HTTP fallback remain unchanged. Media swarming is a
separate design and must define any additional media-only vocabulary.

**Later coordination assignments:** the separate network-pooling reviews
assigned kind 21008 to trust-gated relay-health verdicts and kind 21009 to
author-scoped reconciliation frames; trust refresh subsequently uses 21010.
These are new relay coordination protocols, not a revival of the retired
kind-21008 direct event session. Kind 31007 is the stored subscription ack and
is distinct from retired kind-21007 referrals. ADR 0023's current registry and
`docs/nips/coordination.md` are the effective references.
