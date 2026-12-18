# 02: Metadata minimization and persona hygiene

Status: proposed
Type: design
Blocked by: 01

## Goal

Reduce avoidable metadata leakage before adding more complex anonymity
mechanisms. A proxy or anonymous want must not be defeated by automatic media
loads, public presence, cross-persona identifiers, or plaintext private
state.

## Required design

- Make third-party media and preview retrieval policy-aware. Unique URLs in
  ingested posts must not cause unconditional tracking requests; define
  on-demand, background, proxy, and disabled behavior.
- Decide which capabilities, presence, forwarder claims/acks,
  follow-observed reports, trust asks, and reconciliation frames may be
  public, circle-scoped, ephemeral-pseudonymous, or disabled. Record the
  availability cost of each reduction.
- Prevent private relay hints, referrals, media CIDs, and response handles
  from crossing into public coordination or cache indexes.
- Define separation between persistent public/anonymous personas: relay
  leases, transport sessions, caches, diagnostics, telemetry, and external
  accounts must not silently re-link them.
- Account for telemetry's per-install identifier and dynamic diagnostic
  metadata even though sharing is currently opt-in.
- Specify protection and retention limits for private local state, including
  DM bodies, notification payloads, membership lists, and anonymous request
  keys. Sealed identity keys alone do not protect these records.
- Preserve viewer-local read state; do not reintroduce it as wire metadata.

## Acceptance

- Every background outbound request has an explicit privacy-policy decision.
- Privacy-sensitive operation can disable automatic third-party retrieval
  without breaking local rendering of already-held content.
- Reduced public coordination has a documented effect on forwarding,
  reconciliation, and availability rather than being presented as free.
- The design names all cross-persona correlation channels and all private
  plaintext stores that need protection or minimization.
