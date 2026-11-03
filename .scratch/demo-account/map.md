# demo-account — map

One-tap seeded showcase account. Spec: `spec.md`.

## Decisions so far

- 2026-11-02: picker demo row + auto-boot; deterministic in-repo script;
  seed through real engines on FakeNetwork. Public constant passphrase
  (threat-model note in spec). Design verified by exploration + plan
  agent pass (see ~/.claude/plans/curious-tinkering-toast.md).
- Seed result contract: trust-ordered feed, attached-check card,
  community notes, labels both tiers, reposts, trustBreakdown peers
  split friend/followee, Corrections row, wiki revisions ×2 + revised
  notification, notifications ≥5 across ≥4 types, DM thread ×2,
  non-empty map/history/diagnostics. Only the rating clock fakes ages;
  event timestamps read "today".

## Fog

- Whether seed latency stays in seconds once all 8 engines boot
  (watched in 05).

## Tickets

01 runner · 02 scenario (b. 01) · 03 FFI ABI (b. 01) · 04 picker row
(b. 03) · 05 hardening (b. 02-04).

- 2026-11-03: ticket 01 resolved — pkg/v3/demoseed standing, gate
  TestSeededStoreReopensWithTrustFanIn first-run green (0.27s). Fan-in
  chain (follow/friend edges → dissenting ratings → setTrust gating →
  8803 drain → fresh-boot read) all proven by one test.
- 2026-11-03: ticket 02 resolved — full 8-persona script, counter
  table pinned exactly (seed_counters_test). Two script corrections
  vs plan: no attachment check-vote (a zero-weight vote sinks the card
  to hidden tier), demo self-labels cay's post (one untrusted flagger
  never clears the prompt floor; a self-label reaches applied tier).
- 2026-11-03: ticket 03 resolved — hy_demo_seed FFI seam green with
  boot/idempotency/force/refusal tests. Two findings beyond the plan:
  the seeded store is born already-purged (a firehosePurgeFlag marker;
  InitEngine's cleanup would otherwise eat the non-followed personas'
  posts at first boot), and the flaky day-0 trust share was a real
  follow-module bug — same-second list editions delivered out of order
  silently unfollow, fixed by monotonic commit stamps (own change in
  the stack, regression test mutation-checked). demoseed 25×-loop
  green after the fix.
