# 16: holdings-exchange between trusted peers (future design pass)

Type: task
Status: deferred — direction settled, wire format intentionally not speced

## Context

A design-review grilling session (2026-11-04) explored the user's broader
vision: "your friends cache and map the network (who you can trust, where
are the tags, latest articles etc) and by exchanging it the network is
improved." Three top-level decisions were settled; full wire-format and
integration design is explicitly deferred to a dedicated future pass, not
this ticket.

A fact-finding survey confirmed no existing mechanism is a real fit to
extend: watermark (30006) is author→follower self-production counts at
weekly cadence, wrong direction and wrong shape for "what I hold, cached
from anywhere"; trust-share (8803) is a sealed self-opinion vector with no
natural extension point; `NetworkView`'s tag-activity is locally-observed
relay telemetry, never itself exchanged peer-to-peer; wiki resolution
(8822) is a single-article pointer. This needs a genuinely new mechanism.

## Decisions (settled)

- **Scope**: holdings only — "what content do I hold." Trust already has
  its channel (trust-share); tag-location is already a separate
  relay-routing concern. Don't re-encode either here.
- **Mechanism**: build on NIP-77 Negentropy, not a custom digest format.
  `go-nostr` (already a dependency, pinned at `go.mod:20`) ships a complete,
  usable implementation at `github.com/nbd-wtf/go-nostr/nip77` —
  `nip77.NegentropySync(ctx, store, relayURL, filter, direction)` — real,
  exact set reconciliation with minimal round trips, not a probabilistic
  approximation. This project has never looked at it; adopting it is a
  dependency-use, not a port.
- **Audience/privacy**: public, not gift-wrapped. "What I hold" is more
  revealing than a trust score, but privacy-scoping this is explicitly
  deferred to the future Circles feature — keep gift-wrap reserved for 1:1
  for now, consistent with this project's existing posture elsewhere.
- **NOT for eviction**: this does not feed ticket 15's eviction policy.
  Redundancy-aware eviction ("check if a friend still has it before I
  delete mine") was explicitly rejected as a goal, now or later — see
  ticket 15's Decision section. This mechanism is about sync
  efficiency/discoverability (helping peers find and reconcile with each
  other), not about what's "safe" to delete.

## Explicitly not decided here (the future design pass's job)

- Transport: is this relay-mediated (NIP-77's native shape — client syncs
  against a relay) or applied over an already-authenticated direct-peer
  session (this project's existing "direct mode," ADR 0017), by wrapping
  this node's own repository as a `nostr.RelayStore` for a peer connection
  to sync against? `nip77.NegentropySync`'s signature assumes a relay URL;
  whether/how to adapt it to a direct peer session is unsettled.
  - If this requires wrapping `v3`'s repository as a `nostr.RelayStore`,
    that's new integration work independent of the Negentropy algorithm
    itself.
  - Where the exchange gets triggered from (periodic, on-friend-connect,
    on-demand) is unsettled.
  - What "trusted peer" gating applies to who you'll reconcile with is
    unsettled (presumably friends, mirroring trust-share's audience
    reasoning, but not confirmed).

## Scope (this ticket)

None — this file records the settled direction so the future design pass
doesn't start from zero, and so ticket 15 isn't blocked waiting for it.
Do not implement anything from this ticket without a follow-up grilling
session on the unsettled items above.
