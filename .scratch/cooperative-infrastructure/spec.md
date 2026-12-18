# Cooperative infrastructure and federated search

Status: open

## Problem

Hyfae search currently answers from local SQLite FTS5 and, after an explicit
network action, from other Hyfae nodes' interest-scoped caches through public
want-lists. Coverage is therefore limited by what those nodes happen to hold.
At the same time, desktop and server nodes could provide substantially more
storage, indexing, relay and backfill capacity than mobile or browser clients,
but there is no coherent role model or way to attribute that contribution to
all of one user's independently keyed devices.

The research question is whether real indexers, NIP-50 relays, YaCy, Matrix
multi-device identity and cooperative P2P incentives can improve coverage and
connectivity without introducing a global indexer, DHT, payment layer,
reputation authority or shared device key.

## Owner direction from the research discussion

- Learn from real indexers and YaCy rather than treating the current cache
  federation as the final search architecture.
- Desktop and server clients may enable independent roles such as relay,
  indexer and cache. Mobile and browser clients should be able to become
  thinner by using those providers.
- Providing useful service should improve connectivity from the peers that
  benefited.
- Devices belonging to one user form a family whose contribution is shared by
  the whole family.
- **Do not copy the same Nostr private key onto several devices.** Use the
  Matrix approach: separate device keys explicitly cross-signed into one
  account/device family.

## Existing assets to reuse

- `backend/pkg/v3/repository/sql/fts.go`: local FTS5, literal AND terms and
  BM25 over held signed events.
- `backend/pkg/v3/network/backfill.go` and `fulfiller.go`: explicit public
  query wants, peer-local answers, `Have` IDs and normal signed-event fetch.
- `backend/pkg/v3/network/serve_policy.go`: follows, measured `ServedUs`, WoT
  and a bounded welcome allowance, with unknown distinct from distrusted.
- `backend/pkg/v3/network/peerrank.go`: decayed, saturating direct-service
  credit used for peer selection.
- `contribution_ledger` and `fn:contribution`: actual fulfilled event/blob
  requests, visible contribution and a resource-specific evidence axis.
- Kind-11004 capabilities: support flags only; capacity, held content and
  reputation are measured rather than asserted.
- NIP-11/NIP-66 relay facts already parsed and stored.
- Existing ADR boundary: relays carry signed events; WebRTC carries media
  bytes. A relay role must use the relay protocol, not revive direct WebRTC
  event sessions.

## Research conclusions to preserve

1. **Replicate verifiable events and provenance; derive indexes locally.** Do
   not transfer YaCy-style posting-list fragments or accept remote index rows
   as authoritative state.
2. **Real Nostr indexers are the nearest source of additional coverage.**
   NIP-50 explicitly recommends querying several search relays, checking
   precision locally and treating ranking as implementation-specific.
3. **A personal/family infrastructure node is valuable before incentives.**
   A preferred family relay/index/cache can reduce mobile storage and network
   work without any network-wide credit mechanism.
4. **Use Matrix-style identity for the resource plane first.** Separate device
   keys, device-list certification and revocation provide per-device audit and
   pooled family attribution. Social Nostr authorship needs a separate answer,
   normally NIP-46 delegated signing, so devices do not become unrelated
   authors and the account private key is not copied.
5. **Reciprocity is beneficiary-local, not global karma.** Record observed
   service as `(family, device, role, verified value, time)` for audit, then
   aggregate it to `family` for priority. No transferable global ledger is
   required.
6. **Contribution changes priority under contention, not basic access.**
   Mobile-only users, new accounts and NAT-limited peers retain ordinary relay
   sync and bounded welcome service.
7. **Evaluate recall separately from ranking.** Compare current search,
   external indexers and WoT reranking over a fixed judged candidate set before
   replacing storage engines or adding embeddings.

## Non-negotiable safety boundaries

- No shared device private keys.
- No global contribution currency, transferable credit receipts or payment
  requirement.
- No extra welcome allowance or trust multiplier per enrolled device.
- No credit for capability claims, promised uptime, raw search-hit floods or
  unattributable service; credit actual delivered and verified value only.
- Resource contribution never becomes content Quality, Agreement, moderation
  standing or factual credibility.
- Remote BM25 scores are not directly comparable. Verify and deduplicate signed
  events, then rank locally; duplicate delivery by several sources is not a
  relevance bonus.
- Unknown trust remains distinct from negative trust.
- No YaCy-style DHT or automatic global fan-out.
- No Vespa/OpenSearch/Solr dependency in mobile or browser engines. Heavy
  search infrastructure is optional for server indexers only.
- Web-page crawling is a separate product decision. Searching URLs in held
  posts is not indexing the linked documents; SIP-01 is prior art if that scope
  is opened later.

## Tickets

1. `01-matrix-device-family.md` — device keys, cross-signing, enrollment,
   revocation and the social-authorship boundary.
2. `02-node-role-profiles.md` — independently configurable relay/index/cache/
   backfill/media roles and thin-client presets. Independent research track.
3. `03-family-aware-reciprocity.md` — family-resolved direct-service evidence
   and priority, blocked by 01 and 02.
4. `04-real-indexer-search-evaluation.md` — independent NIP-50/source-coverage
   experiment and local retrieval/reranking evaluation.

## Primary prior art

- YaCy RWI distribution and costs: https://yacy.net/operation/rwi-index-distribution/
- YaCy requester-owned ranking proposal:
  https://github.com/yacy/yacy_search_server/blob/master/ir/search-ranking-proposal.md
- NIP-50 search: https://github.com/nostr-protocol/nips/blob/master/50.md
- ants relay/query planning: https://github.com/nostr-search/ants
- Search over Trust: https://github.com/vitorpamplona/sot
- Matrix device model:
  https://matrix.org/docs/matrix-concepts/end-to-end-encryption/#devices
- Matrix cross-signing overview:
  https://matrix.org/docs/older/e2ee-cross-signing/
- NIP-46 remote signing: https://github.com/nostr-protocol/nips/blob/master/46.md
- HAVEN personal relay/media infrastructure: https://github.com/barrydeen/haven
- BitTorrent direct reciprocity and optimistic unchoking:
  https://bittorrent.org/bittorrentecon.pdf
- Distributed work-accounting limits:
  https://www.ifi.uzh.ch/ce/publications/Accounting_Mechanisms.pdf
- SIP-01 signed web-index observations, only if web crawling is opened:
  https://github.com/SIP-01/SIP-01/blob/main/public/spec/SIP-01.md
