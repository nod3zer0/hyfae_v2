# Architecture decision records

ADRs preserve why a decision was made and which alternatives were rejected.
They are **historical records, not independently current specifications**.
Read retirement, amendment, and supersession notes, then confirm current
behavior in [../architecture.md](../architecture.md) and source.

## Short current-decision reading list

| Topic | Records |
|---|---|
| Engine and client boundaries | [0002](0002-module-contract.md), [0003](0003-pure-data-service-split.md), [0020](0020-frontend-contract.md), [0045](0045-the-pre-v3-tree-is-retired.md) |
| Content, tags, and custom kinds | [0006](0006-carry-dont-transcode-serialization.md), [0010](0010-flat-tags-dual-representation.md), [0019](0019-comments-unify-discussion.md), [0023](0023-custom-kinds-registry.md), [0029](0029-posts-require-at-least-one-tag.md) |
| Trust and feed composition | [0007](0007-wot-resource-allocation-no-zaps.md), [0008](0008-content-and-person-trust.md), [0009](0009-trust-propagation.md), [0032](0032-traction-orders-the-default-feed-and-resurfaces-read-posts.md), [0033](0033-trust-weighted-composition-and-personal-stances.md), [0039](0039-trust-as-evidence-opinion-as-view.md), [0053](0053-trust-share-slices-pull-refresh.md) |
| Viewer-local moderation | [0022](0022-baseline-moderation.md), [0030](0030-flags-as-proposals-trust-honored-in-feed.md), [0049](0049-public-visibility-is-the-honesty-mechanism.md), [0052](0052-two-verdict-tiers-blocks-delete-mutes-hide.md), [0055](0055-moderation-standing-structural-axis-and-roles.md) |
| Event and media networks | [0013](0013-relay-convergence-topic-discovery.md), [0015](0015-backfill-two-phase-discovery-fetch.md), [0038](0038-relay-signaled-webrtc-media.md), [0048](0048-relays-as-trackers-the-network-backbone.md), [0051](0051-relays-carry-events-webrtc-carries-media-bytes.md), [0054](0054-per-plane-maintenance-policies-over-shared-transport-primitives.md), [0056](0056-subscription-liveness-planes-over-shared-leases.md), [0061](0061-resource-sharing-and-availability.md) |
| Identity and custody | [0027](0027-signer-port-capability-not-keymaterial.md), [0037](0037-the-sealing-passphrase-is-a-boot-time-input.md), [0040](0040-key-backup-goes-to-the-platform-vault.md), [0041](0041-compromise-attestation-and-viewer-local-quarantine.md), [0042](0042-rotation-uses-the-nip06-account-index.md), [0044](0044-stay-signed-in-wraps-the-passphrase-in-a-browser-only-key.md), [0057](0057-family-device-identity.md), [0058](0058-multidevice-sync-and-circles.md) |

Important history: [0012](0012-native-transport-yggdrasil-bitswap.md) and
[0021](0021-dual-key-identity.md) describe the retired native
Yggdrasil/libp2p plane; [0051](0051-relays-carry-events-webrtc-carries-media-bytes.md)
records the effective relay/WebRTC boundary. Wiki/fact-check records 0016,
0026, 0034, and 0035 explain a retired product surface. [0047](0047-telemetry-is-closed-content-free-and-on-by-default-for-the-test.md)
has a later correction to its original “content-free” claim.

## Complete index

| ADR | Title |
|---:|---|
| [0001](0001-migration-route-v3-grows-upward.md) | Migration route: v3 grows upward, module by module |
| [0002](0002-module-contract.md) | Module contract: registration, lifecycle, and dispatch |
| [0003](0003-pure-data-service-split.md) | Pure-data/service split with reference-by-id |
| [0004](0004-signing-layer-scope.md) | Signing layer: LocalSigner now, RemoteSigner deferred |
| [0005](0005-sealer-shared-encryption-boundary.md) | Sealer: shared encryption boundary, not per-module gift-wrap |
| [0006](0006-carry-dont-transcode-serialization.md) | Carry-don't-transcode serialization |
| [0007](0007-wot-resource-allocation-no-zaps.md) | WoT as the anti-free-rider resource-allocation layer; no zaps |
| [0008](0008-content-and-person-trust.md) | Content and person trust: ratings, derivation, and override |
| [0009](0009-trust-propagation.md) | Trust propagation: quality damps through peer reports, agreement is never derived |
| [0010](0010-flat-tags-dual-representation.md) | Tags: flat, dual wire representation, no generic edge table |
| [0011](0011-reuse-nip-by-default.md) | Reuse-a-NIP-by-default policy |
| [0012](0012-native-transport-yggdrasil-bitswap.md) | Native transport: Yggdrasil-as-libp2p-transport, Bitswap, CID; no DHT — retired |
| [0013](0013-relay-convergence-topic-discovery.md) | Relay convergence and topic→relay discovery |
| [0014](0014-two-tier-relay-model.md) | Two-tier relay model: permanent inbox/outbox, temp tier deferred |
| [0015](0015-backfill-two-phase-discovery-fetch.md) | Backfill: two-phase discovery/fetch, scoped to the convergence set |
| [0016](0016-wiki-non-replaceable-revisions.md) | Wiki revisions move off the NIP-33 replaceable kind — retired product |
| [0017](0017-direct-mode-fetch.md) | Direct mode fetches Nostr events from known peers — retired |
| [0018](0018-friend-bridge-cross-transport-only.md) | FriendBridge rescoped: cross-transport bridging only — deferred |
| [0019](0019-comments-unify-discussion.md) | Comments unify all discussion; no third product tier |
| [0020](0020-frontend-contract.md) | Frontend contract: transport-neutral engine, generic envelope |
| [0021](0021-dual-key-identity.md) | Dual-key identity and per-device peer-address announcement — retired |
| [0022](0022-baseline-moderation.md) | Baseline moderation: one WoT-weighted flag, no relay-operator authority |
| [0023](0023-custom-kinds-registry.md) | Hyfae custom event kinds — the registry |
| [0024](0024-push-delivery.md) | Push delivery: one event sink, author-filtered notifications |
| [0025](0025-dm-gift-wrapped-append-only.md) | DM: gift-wrapped, append-only, client-derived |
| [0026](0026-optimistic-wot-automerge.md) | Wiki edits from trusted contacts merge optimistically — retired product |
| [0027](0027-signer-port-capability-not-keymaterial.md) | The Signer port asks for capabilities, not key material |
| [0028](0028-wot-propagation-along-follow-edges.md) | Trust shares propagate along follow edges, not just friendships |
| [0029](0029-posts-require-at-least-one-tag.md) | Every post must carry at least one tag |
| [0030](0030-flags-as-proposals-trust-honored-in-feed.md) | Flags are proposals; every viewer's walk decides their effect |
| [0031](0031-read-state-is-viewer-local-and-impression-reported.md) | Read state is viewer-local and impression-reported |
| [0032](0032-traction-orders-the-default-feed-and-resurfaces-read-posts.md) | Traction orders the default feed and resurfaces read posts |
| [0033](0033-trust-weighted-composition-and-personal-stances.md) | Trust-weighted composition and personal stances rank the tag feed |
| [0034](0034-trust-weighted-fact-checks-and-wiki-resolution.md) | Trust-weighted fact checks and per-viewer wiki resolution — retired product |
| [0035](0035-attached-context-federates-on-kind-30007.md) | Attached context federates on kind 30007 — retired product |
| [0036](0036-graph-scoped-control-plane-reads.md) | Control-plane reads follow the social graph |
| [0037](0037-the-sealing-passphrase-is-a-boot-time-input.md) | The sealing passphrase is a boot-time input, and locked means no engine |
| [0038](0038-relay-signaled-webrtc-media.md) | Relay-signaled WebRTC media |
| [0039](0039-trust-as-evidence-opinion-as-view.md) | Trust as evidence, opinion as view: the subjective-logic kernel |
| [0040](0040-key-backup-goes-to-the-platform-vault.md) | Key backup goes to the platform vault, in NIP-49 form |
| [0041](0041-compromise-attestation-and-viewer-local-quarantine.md) | Compromise is attested, not adjudicated, and quarantine is viewer-local |
| [0042](0042-rotation-uses-the-nip06-account-index.md) | Rotation uses the NIP-06 account index; what carries over is the hard part |
| [0043](0043-sybil-posture-permissive-membership.md) | Sybil posture: permissive membership now, strictness one gate away |
| [0044](0044-stay-signed-in-wraps-the-passphrase-in-a-browser-only-key.md) | Stay signed in wraps the passphrase in a key this browser cannot export |
| [0045](0045-the-pre-v3-tree-is-retired.md) | The pre-v3 tree is retired: one engine, one database |
| [0046](0046-peer-discovery-is-a-published-claim.md) | Peer discovery is a published claim, not a probe |
| [0047](0047-telemetry-is-closed-content-free-and-on-by-default-for-the-test.md) | Telemetry closed-test decision — amended privacy claim |
| [0048](0048-relays-as-trackers-the-network-backbone.md) | Relays as trackers, Blossom as custodian, direct p2p as an accelerator |
| [0049](0049-public-visibility-is-the-honesty-mechanism.md) | Public visibility is the honesty mechanism, not a verification protocol |
| [0050](0050-public-trust-shares-retire-friendships.md) | Public trust-shares replace the friendship protocol |
| [0051](0051-relays-carry-events-webrtc-carries-media-bytes.md) | Relays carry every event; WebRTC carries media blob bytes only |
| [0052](0052-two-verdict-tiers-blocks-delete-mutes-hide.md) | Two verdict tiers: blocks delete, mutes hide — crossed with person and tag scopes |
| [0053](0053-trust-share-slices-pull-refresh.md) | Trust shares become capped slices with stamps; retraction moves to GC on a complete refresh |
| [0054](0054-per-plane-maintenance-policies-over-shared-transport-primitives.md) | Per-plane maintenance policies over shared transport primitives; no unified sync protocol |
| [0055](0055-moderation-standing-structural-axis-and-roles.md) | Moderation standing: the structural axis, roles, and the two walls |
| [0056](0056-subscription-liveness-planes-over-shared-leases.md) | Subscription liveness: planes over shared leases |
| [0057](0057-family-device-identity.md) | Family devices have independent keys and master-signed rosters |
| [0058](0058-multidevice-sync-and-circles.md) | Multidevice sync and encrypted circles |
| [0059](0059-social-event-discovery-and-proximity-alerts.md) | Social event discovery and proximity alerts |
| [0060](0060-connected-moderation-curation-and-label-policies.md) | Connected moderation: curated lists and viewer-local label policies |
| [0061](0061-resource-sharing-and-availability.md) | Resource-scoped sharing and honest availability |
