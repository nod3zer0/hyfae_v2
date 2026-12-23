# 03: Preserve relay-room discovery while adding direct historical fulfillment

Type: task
Status: open
Blocked by: 02

## Change

Amend ADR 0051 narrowly and extend the existing two-phase content-request
protocol so relay discovery can be fulfilled by a selected direct recovery
session. Do not create a general peer event fabric or move live publication and
subscriptions off relays.

The request flow is:

1. Publish the historical `WantList` to the relay room as today, preserving the
   ability to ask every present holder.
2. Collect `Have`, capability, presence, coverage, and checkpoint evidence.
3. Select one or a few holders using scope, recent success, freshness, sharing
   policy, expected response size, and direct-connection cost.
4. For a sufficiently large recovery, establish ticket-02's scoped WebRTC
   session and transfer only the selected original signed events.
5. Keep ordinary relay fulfillment available until direct bytes verify. A holder
   offer, reservation, signaling message, or `Have` never counts as delivery.
6. On direct setup/transfer failure, resume the same request through another
   holder or the existing WSS path without losing correlation or claiming the
   events are absent.

Use the existing `FetchRequest.transports` and `FetchReject.supported` seam for
recovery negotiation. A direct transport option is an implementation of phase B,
not a replacement for `WantList`, `Have`, live notices, or `SeenOn`-based relay
coordination. Update every affected producer, consumer, and protocol document in
one shape; no dual legacy/event transport encoding.

Direct setup is optional and cost-aware:

- One or a few small event responses normally use relay fulfillment.
- Large threads, author archives, and large historical results may use direct
  transfer.
- An already-connected healthy peer lowers the threshold.
- Routine background recovery falls back to relays rather than requiring TURN.
- Live publication, subscriptions, notices, generic discovery, and signaling
  remain relay-mediated even when a direct recovery session exists.

All received events follow ordinary signature, event-ID, module, replaceable-
event, moderation, deduplication, and retention ingest. Protected content never
enters this generic public recovery path.

Document the ADR 0051 amendment around this exact boundary. ADR 0017's retired
peer sessions and ADR 0046's retired discovery mechanism stay retired.

## Acceptance

- With two holders in one relay room, a historical want still discovers both;
  selecting one for direct fulfillment does not erase the other as a fallback.
- A large direct response delivers the original signed bytes, verifies and
  deduplicates them, and only then satisfies the corresponding request.
- Direct setup failure, mid-transfer disconnect, invalid events, and exhausted
  holder allowance each resume another holder or WSS without a false “not found”
  result or duplicate accepted events.
- A one-event/small-byte request completes without opening WebRTC; an already-
  connected large recovery reuses its session.
- A direct holder that advertises support but stays silent times out into normal
  fallback and does not suppress other responders.
- Live posts and notices use relays even while direct recovery is active.
- Circle, DM, family-sync, and membership records are neither enumerated nor
  transferred by the generic recovery session.
- The protocol specification and ADR 0051 describe the same narrow direct-
  fulfillment boundary; no general direct-fetch/gossip behavior appears.
