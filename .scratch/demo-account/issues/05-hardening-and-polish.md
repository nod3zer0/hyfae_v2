# 05 — hardening and polish

Type: task
Status: open
Blocked by: 02, 03, 04

## Body

- `seed_determinism_test.go`: two fresh runs produce identical store
  counters (compare counters, never event IDs — wall clock differs).
- Seed-latency budget check: log how long a full Seed takes in tests;
  target seconds, not minutes.
- `seed_clock_test.go`: old vs new rating rows decay to provably
  different masses under one read clock; `rating.Now` and
  `TrustShareDebounce` verified restored after Seed.
- Spec cross-check: every "Visible after boot" claim in the spec has a
  test or a manual-verification note in this ticket.
- Optional: point one integration_test screenshot at the seeded demo
  account so the docs get real-data frames.

## Comments
