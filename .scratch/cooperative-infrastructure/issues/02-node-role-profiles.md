# 02: Desktop/server role profiles and personal infrastructure

Type: research
Status: open

## Context

See `../spec.md`. Desktop and server clients could provide roles that mobile
and browser clients usually should not: public or personal relay, broad
indexer, long-lived event/media cache, backfill worker and Blossom media
service. Roles should be independent capabilities with resource ceilings;
"desktop" and "server" are presets, not separate protocol node classes.

A family-preferred infrastructure node is useful even if public reciprocity
never ships. It can give the owner's thinner devices better storage, search
and connectivity directly. This research track is independent of 01; using a
node as a family provider will consume 01's identity work when it exists.

## Questions to resolve

1. **Role catalog.** Define personal relay, public relay, NIP-50/Hyfae
   indexer, signed-event cache, backfill worker, WebRTC media cache and
   optional Blossom service. Identify which existing modules already provide
   each capability and which require new server surfaces.
2. **Independent switches and presets.** Every role has its own enablement,
   storage/bandwidth/CPU/connection ceilings and public/family-only scope.
   Desktop and server presets compose roles rather than hard-coding platform
   behavior.
3. **Thin-client contract.** Mobile and browser may offload crawling,
   indexing, retention and backfill, but must not silently lose key custody,
   signed-event integrity, moderation choice or the distinction between a
   trusted family provider and an untrusted public indexer.
4. **Personal-first value.** A family can prefer its own relay/index/cache and
   benefit without contributing publicly. Define discovery and fallback when
   that provider is offline, stale or unreachable.
5. **Public-service discovery.** Role advertisements contain support flags,
   endpoints, protocol versions and resource policy hints only. Capacity,
   freshness, held content, precision and availability are measured by
   consumers, never accepted as reputation claims.
6. **Transport boundaries.** A relay role speaks Nostr relay protocols. Event
   bytes do not move over direct WebRTC sessions. Media roles retain hash
   verification and the current local → WebRTC → HTTP/Blossom ladder.
7. **Operations and abuse.** Define NAT/reachability expectations, public vs
   authenticated access, spam and enumeration controls, retention/deletion,
   backup, legal/content controls, monitoring and safe defaults. Public relay
   and public indexer are opt-in, never implied by installing desktop.
8. **Reuse versus embedding.** Evaluate existing standards and software,
   including HAVEN for personal inbox/outbox/private relay and Blossom,
   NIP-11/NIP-42/NIP-50/NIP-65/NIP-66, and existing Hyfae want-list serving.
   Avoid building a second relay/indexer convention when an existing one fits.

## Scope

Produce the role/capability matrix, resource-configuration model, trust and
privacy boundary, deployment presets and a staged adoption plan. No public
service is enabled by this research ticket.

## Acceptance evidence

- Each role can be enabled independently with explicit resource ceilings and
  family-only/public scope.
- A desktop preset can provide personal relay/index/cache value without
  requiring public service or contribution credit.
- A thin client has a concrete fallback path when its preferred provider is
  absent and does not delegate account-key custody by default.
- Capability advertisements make no unmeasured availability, coverage or
  reputation claims.
- Relay, event and media behavior remains consistent with ADR 0051.
- The design distinguishes anonymous public service, attributable public
  service and authenticated family service.
- Server-only heavy dependencies remain outside browser/mobile builds.

## Prior art

- HAVEN personal relay and Blossom: https://github.com/barrydeen/haven
- NIP-11 relay identity/capabilities:
  https://github.com/nostr-protocol/nips/blob/master/11.md
- NIP-42 relay authentication:
  https://github.com/nostr-protocol/nips/blob/master/42.md
- NIP-50 search: https://github.com/nostr-protocol/nips/blob/master/50.md
- Search over Trust crawler/indexer separation:
  https://github.com/vitorpamplona/sot
- Current capability doctrine: `backend/pkg/v3/network/capabilities.go`.

## Comments

Filed from the owner's proposal to let desktop/server clients enable relay,
indexer, cache and related roles so mobile and browser clients can be thinner.
