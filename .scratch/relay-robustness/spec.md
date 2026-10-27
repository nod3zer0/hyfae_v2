# Relay robustness — spec

Born from the relay-scale validation of the subjective-logic era engine
(2026-10-27): three scripted gates on live khatru/slicestore hubs plus a
100-persona × 10-hub LLM run to budget, clean
(`~/hyfsim_runs/relay-scale-status.md` — findings ledger numbers cited
below as RL-S n). The engine's relay logic proved itself under load; what
is left is one missing app-side wiring, one wire-precision filter, and
hygiene items that made themselves visible along the way.

Order of work (proposed): 01 (user-visible correctness) → 02 (protocol
filter) → 03/04/05 (hygiene/hardening).

- 01 — the app's backfill has no last hop: fetched notes reach `netNotes`
  and no module, and a rootless comment is dropped without a trace, so the
  hole is invisible to gap detection (RL-S 5+6). The sim carries the
  working shape (`pkg/hyfsim/relaybackfill.go`); the app does not.
- 02 — author-gap cursor is inclusive at whole-second precision: content
  published in the cursor's own second rides a closed edge's last page
  (RL-S 4).
- 03 — Fulfiller re-answers duplicate FetchRequests once per sweep
  (RL-S 7).
- 04 — fake-bus boot race manufactures dangling threads at ~1-in-50
  engines (the original radek artifact); needs a subscriptions-up barrier.
- 05 — hyfsim `runTargets` has no deadline: one stuck turn parks the
  whole run (witnessed live: RL-S 10).
- 06 — healer.go congestion/migration publishes still unsigned (RL-S 8,
  deferred from the signing fix as "relay-robustness scope").
