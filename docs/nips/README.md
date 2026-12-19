# Hyfae protocol specifications

These documents specify Hyfae protocols **on top of Nostr**. They are not
upstream Nostr Implementation Possibilities (NIPs), and “NIP-HR” is a project
name rather than a claim of upstream acceptance. Reused upstream NIPs are
listed separately below.

For a source/type view, see [../diagrams.md](../diagrams.md). For every active
and retired event number, use the complete
[ADR 0023 registry](../adr/0023-custom-kinds-registry.md).

## Current full specifications

| Document | Active kinds | Coverage |
|---|---|---|
| [content-requests.md](content-requests.md) | 30008, 21003, 21004, 21001, 21005 | Two-phase event discovery, relay fulfillment, retraction, serving policy, SeenOn delivery |
| [webrtc-signaling.md](webrtc-signaling.md) | 21006 | Addressed WebRTC blob discovery and sessions, encrypted one-to-one signaling, chunk manifests, STUN/TURN, HTTP fallback |
| [trust-refresh.md](trust-refresh.md) | 8803, 21010 | Partial trust slices, complete refresh/retraction, stamped evidence cells, pull asks |
| [compromise-and-migration.md](compromise-and-migration.md) | 1985 (`annotation` labels) | Compromise alarms, migration claims, viewer-evaluated attestations and quarantine |
| [coordination.md](coordination.md) | 21002, 21008, 21009, 11002, 11004, 11005, 11006, 30002, 30006, 30009, 30010, 30011, 31007 | Relay health/migration, capabilities, observation, presence, vouches, notice forwarding, author reconciliation |
| [multidevice-circles.md](multidevice-circles.md) | 21012, 21013, 21014, 21015, 21016 | Self-encrypted multidevice sync, local groups, shared-circle epochs, encrypted media and availability mailboxes |

All active custom kinds are either in this table or in the social/moderation
section below. There is no third undocumented active-kind family.

## Social and moderation kinds

The complete field-level registry and design links are in
[ADR 0023](../adr/0023-custom-kinds-registry.md#active-social-and-moderation-kinds).

| Kind | Meaning | Primary specification/source |
|---:|---|---|
| 8801 | Quality/Agreement rating | ADR 0008/0009/0039; `modules/rating` |
| 8802 | Tag-repair dispute | ADR 0008; `modules/rating` |
| 8804 / 8805 | Alias declaration / same-signer withdrawal | ADR 0023; `modules/rating/aliases.go` |
| 8821 | Gift-wrapped Hyfae DM rumor | ADR 0025 and [../limitations.md](../limitations.md); not full NIP-17 |
| 8825 | Moderation flag vote | ADR 0030/0052/0055; `modules/moderation` |

Trust shares (8803) and trust asks (21010) have their own
[full specification](trust-refresh.md).

## Reused upstream protocols

Hyfae deliberately reuses standard event kinds and algorithms instead of
inventing parallel versions:

| Upstream protocol | Hyfae use |
|---|---|
| NIP-01 (0, 1) | Profiles and tagged posts |
| NIP-02 (3) | Public follow graph |
| NIP-09 (5) | Deletion/retraction handling where relays cooperate |
| NIP-18 (6) | Reposts |
| NIP-22 (1111) | Unified comments |
| NIP-32 (1985) | Moderation, media/person/URL, compromise, and migration labels |
| NIP-44 / NIP-59 (1059) | DM and one-to-one signaling encryption/gift wrap |
| NIP-65 (10002) | Inbox/outbox relay discovery |
| NIP-66 (10166, 30166) | Relay monitor and discovery announcements |
| NIP-77 | Negentropy algorithm inside custom kind-21009 frames |
| NIP-92 | Media `imeta` attachments |
| Blossom BUD-02 (27235) | HTTP mirror authorization and media fallback |

Reusing a primitive does not imply complete client interoperability. Hyfae
does not reconstruct NIP-10 threads and does not implement full NIP-17 DM
semantics; see [../limitations.md](../limitations.md).

## Retired protocols

[ADR 0023's retired section](../adr/0023-custom-kinds-registry.md#retired-or-legacy-assignments)
records wiki/fact-check kinds, Friendship, direct-event transport, native
swarm announcements, and renumbering history. In particular:

- kind 21008 now means **relay verdict**, not the retired direct-event signal;
- kind 31007 is the stored subscription ack, not retired kind-21007 referrals;
- kind 11005 is now the vouch list, while presence is 11006;
- kind 30007 remains in source only for legacy fixtures/diagnostics;
- native Yggdrasil/libp2p/Bitswap is not an optional current transport.

The earlier direct-mode NIP-HR draft is preserved as
[../archive/content-requests-draft.md](../archive/content-requests-draft.md)
and must not be used as the current contract.

## Verification model

Protocol documents are manually reconciled with producer/parser source and
round-trip, rejection, retraction, budget, and integration tests. The
`Implementation and verification map` section in each full specification
links representative files. These tests validate wire behavior, not every
sentence of design prose or the behavior of an external relay/client.
