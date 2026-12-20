# Resource-scoped sharing and honest availability

Date: 2026-12-20
Status: accepted

## Context

Hyfae's serving gate answered only `(requester, request class)`. Retention,
acquisition, mirroring, and operator diagnostics lived on separate screens, so
none of them could express "share this author/tag/post/media with this audience
under this budget." `hyfaed` retained and re-mirrored family works but exposed
no useful operator state. A pinned item, an advertised item, a WebRTC source,
and a completed mirror were at risk of being called by the same ambiguous word:
"seeding."

ADR 0007 makes voluntary resource allocation trust-aware rather than monetary.
ADR 0051 fixes the transport boundary: relays carry events and WebRTC carries
media bytes. ADR 0057 gives availability devices independent keys and a
social-key-signed family roster. This decision uses those boundaries instead of
adding a parallel transport, identity, or settings system.

## Decision

### One resource-aware policy

A `sharing` engine module owns the persisted ordered policy. Each rule matches:

- a resource: all public held content, own/family works, author, exact tag or
  accepted alias group, thread, event, or media object, with optional age and
  full-object-size bounds;
- an audience: everyone, known/unknown/distrusted, followers/following/mutual,
  contributors, explicit people, a verified family, topic-scoped trust, an
  owner-private local group, or current shared-circle membership;
- a service: discovery/Have responses, signed-event bytes, or WebRTC media
  bytes.

The first matching rule wins. Device posture, global daily usage, concurrency,
and protected-content boundaries remain outer constraints. Acquisition and
retention keep their existing modules and meanings; a sharing rule never
secretly downloads or pins anything. Public relay/Blossom publication is a
separate decision and is not follower-only access control.

The legacy trust gate remains the requester classifier. It is not a second
resource policy. The generated defaults reproduce the prior posture: broad
discovery, uncapped known-peer service, the existing unknown-peer welcome
allowance, and no content for distrusted peers. An explicit rule may override a
broader one by order. No matching rule grants no bytes.

`network.ServeRequest` carries the resource, and both the relay fulfiller and
WebRTC chunk gate consult the same policy. Discovery is checked before a broad
scan and again per candidate, including negentropy inventory. Fetch charging is
per note. Media requests distinguish full object size from the current chunk.
Protected circle, sync, DM, and membership records use only their specialized
delivery paths and never generic public sharing.

### Bounded, explainable allowances

Decisions carry rule ID and explanation. A simulator returns the matched rule
without spending. Reservations happen only immediately before bytes go out;
failed or unused reservations are released with the original rule identity.

A capped rule has item and byte limits over a rolling window. Per-requester
caps may have a second outer pool, preventing key rotation from multiplying the
donation. Verified family devices consume one family identity rather than one
allowance per key. Local-group criteria resolve through the current sync record
plus active-author and topic-trust reads; they are not frozen at edit time or
published. Shared-circle membership is checked against the current roster and
fails closed when it cannot be verified.

### One honest availability model

The engine, daemon, and Flutter desktop client consume the same availability
snapshot and per-resource observations. Retained, shareable, seeding, actively
serving, mirrored, and observed-delivered are distinct states. Seeding means
verified local bytes plus an active serve rule and transport, not merely a pin
or cache row.

Coverage has an honest denominator. Held family events are "discovered" until a
social-key-signed archive checkpoint names a complete target. Media coverage is
against attachments referenced by held events. Relay acceptance, independent
relay read-back, mirror upload completion, and successful client retrieval are
different observations. Unsupported measurements are absent with a reason,
never fabricated zeroes.

Family availability uses kind-11006 presence and kind-11004 support claims,
signed as resource events under the current kind-11007 roster. A remote client
combines fresh verified presence/capabilities with its own measured successful
fetch history. It displays "recently present" or "availability unknown," never
a guaranteed online/service-level badge. Public announcements contain no
quotas, requester history, detailed inventory, or transfer log.

`hyfaed status`, `status --watch`, and `status --json` expose the same engine
snapshot as the desktop Sharing & availability console. No unauthenticated HTTP
control server is introduced.

Social-key-signed archive checkpoints provide an optional exact completeness
target. A replaceable head names a checkpoint and page count; bounded signed
pages carry event IDs and media hashes. The low-privilege availability device
verifies but cannot author them.

## Consequences

- Resource rules change serving behavior, not public-content confidentiality.
  Denying a requester on this node cannot retract public Nostr content or
  already downloaded plaintext.
- Settings storage keeps one complete ordered policy. Existing live accounts
  import their prior trust-gate posture into the generated defaults; no dual
  rule format or UI-only override remains.
- Existing participation accounting remains aggregate. Per-resource activity
  stays local, bounded, and separate from public capability claims.
- Per-item policy checks add work to discovery. Implementations must use
  durable indexed media attribution and short-lived audience/resource caches,
  not whole-trust-graph or whole-store rebuilds per request.
