# 10: Adversarial privacy and anonymity validation

Status: proposed
Type: research
Blocked by: 04, 06, 08, 09

## Goal

Validate the combined system against its declared threat model and prevent
individual privacy features from being marketed as stronger than their
end-to-end behavior.

## Required scenarios

- Passive public collection of posts, wants, presence, capabilities,
  referrals, and coordination history, including archived replaceable and
  ephemeral events.
- Malicious relay logging filters, request/response timing, circuit/session
  reuse, source addresses where visible, and cross-persona correlation.
- Malicious holder/servee, private-circle member, circle hub, media author,
  Blossom/HTTP server, STUN/TURN server, and direct WebRTC peer.
- Forced Tor/I2P outage, DNS failure, relay migration, room failover, media
  fallback, and anonymous/Turtle route failure. Assert no forbidden fallback.
- Small-circle membership churn and intersection attacks, repeated unique
  searches, malicious first hops, colluding routers, and shared anonymous
  budget exhaustion.
- Phone/NAT intermittency, stable-host loss, offline response delivery,
  promotion/removal key rotation, and conflicting governance epochs.
- Device acquisition of local databases, notification payloads, membership
  lists, and retained ephemeral request keys.
- Explicit global-passive-observer and compromised-endpoint scenarios whose
  expected output is a documented non-guarantee, not a falsified pass claim.

## Measurements

- Exact emitted metadata per plane and observer, including IDs, pubkeys,
  filters, CIDs, handles, timestamps, sizes, and network addresses.
- Request/delivery success, p50/p95 latency, bandwidth, storage, battery,
  duplicate fulfillment, and availability under churn.
- Cross-persona linkage through relay leases, transport sessions, caches,
  telemetry install IDs, diagnostics, and media requests.

## Acceptance

- Automated leak tests cover every outbound network path and every derived
  artifact of public, local-circle, shared-circle, anonymous, and forwarded
  requests.
- Results distinguish verified guarantees from residual inference risks and
  include negative findings without converting them into anonymity claims.
- User-facing wording matches the measured guarantees, including account
  history that cannot be retroactively hidden and content already downloaded
  by removed members.
- Performance costs are reported by device role so stable servers, phones,
  and high-privacy users are not assigned identical expectations.
