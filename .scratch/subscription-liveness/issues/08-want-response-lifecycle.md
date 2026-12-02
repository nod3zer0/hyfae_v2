# 08: Bind wants to bounded response listeners

Type: task
Status: open
Blocked by: 07

## Change

Close the request/response half of the lease model. A durable request ledger must distinguish intended endpoints, actual accepted endpoints, current response listeners, peer replies, fetched content ingest, completion, retraction, and retry. It covers kind-30008 wants and ephemeral 21004 fetch requests; shared handles and IDs are validated on ingestion, never accepted just because a listener heard arbitrary bytes.

Publication must expose per-endpoint results to the request owner. Acquire or extend response coverage before emission on endpoints that actually accept the publication, plus our Home inbox coordination. If delivery fails, record/retry the exact same edition rather than minting another handle or reporting phantom coverage.

Responses include both kinds:

- coordination Have (21003), fulfillment marker (21001), fetch reject (21005), subscription ack (31007), and negotiation frames;
- the actual requested content/ID events delivered by fulfillers.

Acquire one aggregated response subscription per physical relay for all requests sharing it. Dispatch through the existing Backfill/Subscriber/shared-ingest paths, preserved across standing replans where they belong to a different lease role. Listen for the actual handle-targeted coordination responses and requested IDs, not only the current screen's filter.

A one-shot lease expires after answer/terminal error plus a small response grace or failed-delivery retry. Release one handle's interest without disconnecting other outstanding requests on the same relay. Final-release idle close is resource-aware. Open watched requests are durable independently: keep Home coordination and refresh their dynamic answer coverage on bounded recheck/proven activity, rather than holding every responder socket open indefinitely.

The response lease inherits its initiator's priority (profile display, watched thread, notice, or maintenance). Low-priority answer listeners can be deferred under real platform/resource pressure but show degraded retry state; they never silently become dead completed requests. Idle/listener capacity limits are distinct from the number of durable pending handles.

## Acceptance

- A want sent to planned relays A and B but accepted only by B results in response coverage on B and Home, not a false listener on A or a guessed follow-on socket elsewhere.
- A Have received immediately after acceptance is recorded and its unheld IDs engage response fetch coverage; unrelated handles and mismatched author/ID answers do not complete the request.
- Many wants sharing one relay produce one physical connection/listener; the first to finish cannot disconnect the others.
- Restart after publication but before answer recovers durable handle/source/response state, reuses the same edition, and reattaches the response listener without redownloading held events.
- Answer loss during a short disconnect is repaired by revalidated/replayed request coverage; an ephemeral answer is not treated as relay-persisted history.
- Unwatch/unsubscribe retracts and releases the listener after in-flight recipients can respond or grace expires. Idle open watches do not accumulate permanent dead sockets.
- NIP-11 caps, resource pressure, partial relay acceptance, total dial failure, response arrive-before-listen race, malicious/mismatched replies, and shutdown with outstanding responses all have deterministic focused tests.
