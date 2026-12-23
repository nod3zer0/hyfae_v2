# 05: Make peer recovery available, policy-bounded, and measurable

Type: task
Status: open
Blocked by: 03, 04

## Change

Integrate peer recovery with ADR 0061's resource-aware sharing rules and honest
availability model rather than creating a parallel replica reputation system.

### Replica eligibility and roles

Classify current capability from evidence: usable persistent storage, retained
scope, fresh presence, recent successful connections/delivery, transport
support, and operator service rules. Do not infer stability from “desktop” or
“WASM” labels alone. A browser tab can be an opportunistic replica but never an
availability anchor; a desktop process can be equally ephemeral.

Expose retained, shareable, direct-reachable, recently present, actively
recovering, observed-delivered, and availability-unknown as distinct states.
Capability advertisements are support claims only and never guarantees of
uptime, inventory, or successful retrieval.

### Sharing and forwarding policy

Map recovery discovery, event service, index queries, dial-back verification,
and TURN forwarding onto existing resource/audience/service/budget decisions.
Unknown peers may receive only an explicit bounded allowance; distrusted peers
receive no generic service. Connectivity help must not silently require a public
social-WoT identity when an `everyone`/`unknown` rule was intended to donate it.

Keep quotas, requester history, and transfer observations local. Public records
contain capabilities and expiry, not detailed budgets. TURN uses short-lived
credentials and independently accounts duration/bytes; routine background
recovery should choose ordinary relay fallback instead when TURN is not
explicitly justified.

Protected circle, DM, family-sync, and membership records remain excluded from
generic public sharing and recovery regardless of a broader public-content rule.

### Retention and completeness safety

Do not reduce source/relay retention on the basis of publication or a holder's
claim alone. Require the existing independent read-back, mirror, replica, or
successful-delivery observations appropriate to the claimed state. Archive
checkpoints provide an author-defined completeness denominator; peer absence
and peer exhaustion remain “unknown,” not “does not exist.”

This feature does not introduce redundancy-aware eviction. Observing that a peer
holds an object does not by itself make local deletion safe.

### Measure the actual benefit

Record closed, content-free counters needed to evaluate the architecture:

- direct-session attempts/success/failure by cause and endpoint class;
- time to first recovered event and time to scoped completion;
- events/bytes recovered directly versus through WSS and TURN;
- relay `Have`/fetch traffic avoided and duplicate/failed direct setup cost;
- reconciliation rounds/frames/set-cap fallbacks and index-query budget rejects;
- fallback to another peer/relay, stale capability, and false-availability rates;
- observed independent replica coverage and checkpoint completion.

Use cohort measurements to choose direct-setup thresholds; do not import IPFS
hole-punch rates as Hyfae expectations. Keep telemetry within ADR 0047's closed,
content-free posture and do not expose per-resource request history publicly.

## Acceptance

- Two equally capable processes receive the same replica treatment regardless of
  native versus WASM packaging; loss of persistence/presence downgrades either
  one without rewriting history into a false availability guarantee.
- The availability snapshot distinguishes retained, advertised, connected,
  served, and independently observed-delivered states across relay and direct
  recovery.
- Every recovery/service class resolves through the same sharing rule identity
  and bounded allowance, including unknown requesters and TURN forwarding.
  Public announcements expose no local quotas or requester history.
- A source cannot enter a reduced-retention state merely because a peer claimed
  coverage; the required independent observation is present and auditable.
- Checkpoint-complete, peer-exhausted, unsupported, stale, and unavailable states
  remain distinct in backend readouts and any user-facing recovery status.
- Measurements show the direct/relay/TURN byte split and setup overhead for small
  and large requests, allowing an uneconomical direct threshold to be rejected.
- No redundancy-aware eviction, anonymous-routing claim, or generic protected-
  content recovery is introduced.
