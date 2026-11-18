# 09: Hyfsim and browser validation

## Problem

Relay failover, relay-list discovery, participation, and queue behavior need
integration-level proof, not only unit tests.

## Scope

- Add hyfsim scenarios:
  - dead home relay with friend fallback,
  - relay-list discovery after target relay death,
  - relay migration with `10002` + `11002`,
  - participation seed/leech counters,
  - serving queue under scarcity,
  - Sybil flood bounds.
- Add browser device checks:
  - route failover remains responsive,
  - wasm memory stays bounded,
  - diagnostics show the same route/participation state.
- Record reproducible evidence under `backend/runs/` or `.scratch/evidence/`.

## Acceptance

- `make ci` passes after all tickets.
- Hyfsim failover scenario passes deterministically enough for CI.
- Browser run shows no unbounded growth and correct route reporting.
- Evidence includes before/after counters for participation and route health.
