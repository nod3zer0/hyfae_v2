# 03: Family-aware direct reciprocity without global karma

Type: research
Status: open
Blocked by: 01, 02

## Context

See `../spec.md`. When one family device provides useful service, the owner
wants the family's other devices to receive better connectivity from the peers
that benefited. This should extend Hyfae's existing measured-service policy,
not create a currency or a network-wide reputation authority.

Current code already has the essential primitives: `ServingInputs.ServedUs`,
`PeerRanker`, the fulfilled-want contribution ledger, participation counters,
bounded unknown-peer service and the separate `fn:contribution` axis. The new
problem is resolving independently keyed devices to one family and defining
exactly which service earns which benefit.

## Questions to resolve

1. **Attribution tuple.** Record direct observations as
   `(family, serving device, role, verified value, timestamp)`. Keep per-device
   rows for audit and abuse handling; derive the family aggregate for policy.
2. **Family resolution.** Define where device-to-family resolution enters
   `ServePolicy`, `PeerRanker`, participation and contribution reads. Missing
   or stale family proof must not silently confer family credit.
3. **Eligible work.** Fulfilled signed-event wants, verified media chunks and
   bounded useful search/index responses can count. Capability claims,
   promised uptime, unsolicited traffic, duplicates and raw result floods do
   not. Define deduplication, per-request caps and treatment of low-precision
   indexer responses.
4. **Beneficiary-local memory.** A peer rewards families that served that
   peer. No transferable receipt or global ledger is needed. If second-hand
   reports remain in `fn:contribution`, define strict damping, caps and why
   their Sybil/collusion risk is acceptable.
5. **Benefits.** Consider queue priority, concurrent media sources,
   backfill/search allowances, response/retention windows, redundant routes
   and retry policy. Apply contribution under contention rather than blocking
   ordinary relay synchronization or basic cold start.
6. **Cold start and ability to contribute.** Preserve bounded welcome service
   and optimistic discovery for new/mobile-only/NAT-limited users. Do not
   introduce byte-for-byte settlement, payment or a permanent leech verdict.
7. **Family anti-multiplication.** Ten devices are one family budget, not ten
   welcome allowances or ten independent trust scores. Adding, replacing or
   revoking devices cannot reset, duplicate or transfer earned credit.
8. **Revocation semantics.** A revoked device loses future family priority;
   valid service already delivered remains family history. Define handling of
   service during an unverified/revoked-list interval.
9. **Public and anonymous roles.** Service that a beneficiary cannot attribute
   earns no automatic reciprocity. Define how NIP-11 relay identity and
   optional NIP-42 authentication bind real service to a device/family without
   making every public search user authenticate.
10. **Trust separation.** Resource contribution remains distinct from content
    Quality, Agreement, moderation standing and factual credibility. A large
    server is not a more truthful author.

## Scope

Produce the family-aware accounting and allocation policy, its relation to the
existing contribution axis, and adversarial simulation scenarios. Do not add a
portable credit ledger, transferable receipts or payment mechanism.

## Acceptance evidence

The design and simulation plan cover at least:

- Desktop `D` of family `F` serves peer `P`; mobile `M` of `F` later receives
  family-priority treatment from `P` after proving `M → F`.
- `P` can audit which device performed the service while applying one family
  allowance.
- A revoked device receives no new family benefit and cannot use an old list.
- Additional devices do not multiply welcome quotas, credit or trust weight.
- Duplicate/spam search results and unsolicited serving cannot farm credit.
- Colluding identities cannot turn self-generated work reports into global
  priority.
- Unknown/new/mobile-only peers retain baseline connectivity.
- Resource contribution has no path into Agreement or content credibility.

## Prior art

- Existing cooperative-incentive reassessment:
  `.scratch/media-webrtc/issues/08-cooperative-incentives-reassessment.md`.
- Existing trust-gated serving:
  `.scratch/relays-as-trackers/issues/05-trust-gated-serving.md`.
- BitTorrent direct reciprocity and optimistic unchoking:
  https://bittorrent.org/bittorrentecon.pdf
- Work-accounting misreport/Sybil limits:
  https://www.ifi.uzh.ch/ce/publications/Accounting_Mechanisms.pdf
- Transitive-accounting tradeoffs:
  https://www.ifaamas.org/Proceedings/aamas2014/aamas/p205.pdf

## Comments

Filed from the owner's proposal that providing resources should improve
connectivity and that the increased connectivity should be shared by every
device in the user's family.
