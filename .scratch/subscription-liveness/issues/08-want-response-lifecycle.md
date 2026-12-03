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

## Answer

### Retraction/release half wired into the want lifecycle (2026-12-03)

The broker, journal, and per-relay multiplexed sessions already existed (`response_lease.go`), with the
multipart acceptance shapes covered (`response_lease_test.go`, `response_restart_test.go`,
`response_delivery_test.go`) and the FFI root journal-wiring in place (`engine.go`'s
`SetResponseJournal`). This pass closed the release half the ticket names for unwatch/unsubscribe:

- **`Backfill.SetWantResponseLease(publish, retract)`** — the emission paths call `publish(handle)` when
  a signed want edition leaves (both `emitWantLiteral` and `publishAcceptedWant`), and every retraction
  site (`retractSatisfiedWants`'s closed-want supersede, the ledger reconcile's orphan retraction, the
  renegotiation loop's supersede) calls `retract(handle)` unconditionally — the release runs even when
  the retraction edition itself failed to sign, because the listener interest is dead either way.
- **`ConnectionManager.PrepareWantResponse(handle)`** — the publish half's seam: attaches the
  coordination listener for the handle to the current plan plus the Home anchors (deduped), so a want
  the queue is still retrying already has its response coverage standing. `CompleteResponse` remains
  the release: it clears the durable journal rows and the per-relay listener interest without touching
  other handles sharing the session.
- **Composition roots** (`cmd/hyfae_ffi/engine.go` startBackfill, `pkg/hyfsim/relaybackfill.go`
  standSimCatchup) wire `SetWantResponseLease(conn.PrepareWantResponse, conn.CompleteResponse)`.
- Acceptance mapping: partial acceptance (A rejected, B accepted) →
  `TestResponseLeaseTracksAcceptedRelayMultiplexesAndExpires` + new
  `TestWantLease_TotalDialFailureLeavesNoPhantomListener` (accepted empty, never guessed);
  post-acceptance Have engagement → `TestBackfillResponseHaveQueuesFetchAndContentCompletesIt`;
  one connection for many wants / first finish never disconnects the rest → the multiplex test +
  `CompleteResponse`'s neighbor assertion; restart-before-answer → `TestResponseRestorationReattachesMatchingHave`
  (+ `TestWantLease_AgedJournalRowsStillRestore`: age alone never drops a restored row — a standing
  want's ledger row keeps the scope outstanding, so removing the row would leave the durable want deaf);
  unwatch retraction → `TestWantLease_RetractionClearsJournalAndListener`; NIP-11 caps and preemption →
  `relay_lease_test.go`; arrive-before-listen is structural (prepare runs before publish in
  `publishTo`); shutdown with outstanding responses → `TestWantLease_ShutdownClosesOutstandingSessions`.
- Still open: the initiator-priority inheritance and pressure-deferral readout (low-priority listeners
  visible as degraded retry state), and an end-to-end sim scenario for the reconnect-grace path.
