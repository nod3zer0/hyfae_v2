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

- 2026-11-03: cleared — seed latency measured 0.31-0.6s for the full
  8-persona scenario (30s ceiling pinned in seed_latency_test.go).

## Tickets

01 runner · 02 scenario (b. 01) · 03 FFI ABI (b. 01) · 04 picker row
(b. 03) · 05 hardening (b. 02-04) · 06 web seed seam (b. 04).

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
- 2026-11-03: ticket 04 resolved — the picker's demo row end-to-end:
  defensive hy_demo_seed lookup, seam variables (native asks the
  library, web not offered), AccountSlot.isDemo on the mode literal,
  seed-then-boot with the public passphrase, listed-demo tap boots
  directly (marker-slot shape), long-press reset behind a red confirm,
  failure sentence without a boot. Five widget tests, neighbors and
  both doctrine guards green; one unrelated keyring flake in the full
  suite (green in isolation). Manual flutter-run click-through still
  owed — needs a device with a real .so.
- 2026-11-03: ticket 05 resolved — determinism (two seeds, identical
  counters), latency (0.31-0.6s, 30s ceiling), clock (same-lean rows
  10 days apart decay to different masses; Now/Debounce restored at
  Seed return), and the spec cross-check. The cross-check caught a
  real scenario bug: community votes carried zero weight (checkWeight
  reads the viewer's fn:fact-checking expertise for the voter), so
  bee's notes read hidden — fixed with two setTrust rows + one vote,
  no counter moved. New concern tests: community (both notes plain,
  tallied), history (Corrections row + the repost-derived third row),
  DM (both directions). postBy(author) is not a stable selector for
  fay's two posts — pick by tag. Diagnostics is a manual note
  (net.state reads live NetState, not the store). Screenshot harness
  and the device click-through remain owed together.
- 2026-11-03: ticket 06 implemented — the web tier's demo row now
  exists. Two-stage js seam (hy_demo_seed_prepare/run, staged like
  hy_prepare_account/hy_init), dedicated one-shot seed worker
  (_opfs_init closes once per runtime; the resident engine worker
  must never host a seed), demoseed's os coupling behind
  StoreSeams/RestoreStoreSeams (personas seed into private in-memory
  stores, only the demo DSN is OPFS), bridge writes the slot record
  and terminates the seed worker. Both build tiers green, native and
  widget suites green, wasm rebuilt. Owed: the manual browser
  click-through — the hidden-error probe the ticket was opened for.
  Known edge, recorded: bridge shutdown orphans the booted worker, so
  an in-page logout-then-reset can hit OPFS handle exclusivity
  (ordinary seed failure; a reload clears it).
- 2026-11-07: [ticket 07 resolved](issues/07-web-run-findings.md) by
  real Chrome verification. No context-query stalls or event drops;
  Discover shows four populated articles and My Articles the demo's
  own article; Dana/Faye have non-flat multi-axis profiles, and Ari's
  two-axis line is recorded accurately.
- 2026-11-07: [ticket 06 resolved](issues/06-web-seed-seam.md) by the actual
  browser content walk and the remaining reset/reload acceptance. The
  confirmed disposable reset reseeded and booted the feed; reload retained
  one stored demo slot and preserved the other isolated account; clicking
  that existing slot reopened the same demo with bootstrap relays disabled
  and rendered its seeded feed. Initial raw DOM text lookup falsely counted
  zero demo rows despite the visible row; the corrected follow-up checked
  the app's public account-prepare slot list. The failed first result is
  retained separately from the passing resumed-reload result.
