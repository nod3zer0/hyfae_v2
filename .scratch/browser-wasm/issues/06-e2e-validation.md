# 06 — E2E validation + honesty audit

Status: open

- `flutter build web --wasm` green (this was the measured blocker — the
  3 dart:ffi files; ticket 04 removes them from the web path).
- Headless Chrome smoke test against the built site (COOP/COEP server):
  engine init completes, a request round-trips (e.g. profile.get or
  settings read), SQLite persists across a reload (write a settings key,
  reload, read it back — the waived probe, exercised in our own app
  instead of the author's harness), relay connect visible in logs.
- Honesty audit: MockHyfaeEngine absent from the web build's runtime
  path; swarm operations announce unavailability rather than 404ing the
  frontend; the tier claim in the thesis evidence updated
  (.scratch/thesis-assignment/evidence.md) with measured sizes and
  costs.
- Frontend test suite still green on VM; backend suite green on linux
  (both default and nop2p tags).
