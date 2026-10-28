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

All six resolved 2026-10-27/28, in order, each with its named tests in the
issue file's Comments; jj changes e6be8fdf (01), 46b50849 (02),
138088ad (03), b0ecafd4 (04), c4936c6a (05), e7319fee (06). Full Go suite
green on the last one.

- 01 — resolved — the app's backfill has no last hop: fetched notes reach
  `netNotes` and no module, and a rootless comment is dropped without a
  trace, so the hole is invisible to gap detection (RL-S 5+6). The sim
  carries the working shape (`pkg/hyfsim/relaybackfill.go`); the app does
  not.
- 02 — resolved — author-gap cursor is inclusive at whole-second
  precision: content published in the cursor's own second rides a closed
  edge's last page (RL-S 4).
- 03 — resolved — Fulfiller re-answers duplicate FetchRequests once per
  sweep (RL-S 7).
- 04 — resolved — fake-bus boot race manufactures dangling threads at
  ~1-in-50 engines (the original radek artifact); needs a subscriptions-up
  barrier. (Probe did not reproduce the race on the current boot order;
  the barrier closes the structural window anyway — see the issue file.)
- 05 — resolved — hyfsim `runTargets` has no deadline: one stuck turn
  parks the whole run (witnessed live: RL-S 10).
- 06 — resolved — healer.go congestion/migration publishes still unsigned
  (RL-S 8, deferred from the signing fix as "relay-robustness scope").
