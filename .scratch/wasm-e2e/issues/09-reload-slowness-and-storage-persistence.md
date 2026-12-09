# 09 — Reload slowness + storage persistence on the browser tier

Type: task
Status: claimed (2026-12-09)

## The report (owner, 2026-12-09)

After reload + login "lot of things are loading too long and it works
weird". Console: `persistent storage DENIED` on every boot, one
`engine init failed: the key is sealed` before the retry, a relay
redial storm (damus/nos.lol/offchain/kyrn/bitcoinhold), `network
backfill: delivered 1005 knowledge events`, and a stream of
`TimeoutException after 0:00:04` + `MissingPluginException`
(battery/connectivity).

## Findings (2026-12-09 live probe, headless Chromium on localhost:8080)

1. **`persistent storage DENIED` is a Chrome heuristic verdict, not a
   quota failure.** Probe: quota 10 GiB, usage 2 KiB, secure context,
   OPFS + IndexedDB both writable — and `navigator.storage.persist()`
   still answers false. Chrome grants persistence on engagement signals
   (installed PWA, notification permission, bookmarks/file access,
   frequent visits); a plain localhost dev page answers DENIED, and
   headless auto-denies notifications, which pins it harder. OPFS and
   IndexedDB keep working (write probes pass, the demo's envelope and
   OPFS db survive); the DENIED line means *evictable under disk
   pressure*, not *broken*. The bridge's log now names the escape
   hatches (PWA install / notification permission) instead of just
   alarming. Keep the recovery phrase regardless — the design already
   says so.
2. **The sealed-key first boot is by design, and the retry that follows
   is the ADR 0044 resume doing its job.** Credential-less probe →
   `locked` → saved sign-in unwrap → boot with the passphrase. The log
   lines read alarming but cost only the unwrap (~ms). The REAL
   slowness is the restore window after boot: `network backfill:
   delivered 1005 knowledge events` — the restore replay holds the
   single SQLite connection (OPFS locking_mode EXCLUSIVE, one conn) for
   seconds, and every 4s-timeout read issued in that window dies.
3. **The 4s TimeoutException spam is EngineHelper.sendRequest callers
   with `retries: 0` whose Riverpod FutureProviders CACHE the
   TimeoutException** (demo-account ticket 07 documented the mechanism;
   only 5 of 34 provider files used retries). Fixed this session:
   `storage_provider` (all storage.* + media.stats), `net_state_provider`
   (the 45s poll), `standing_requests_provider` (15s poll) — retries: 2
   on the idempotent reads.
4. **MissingPluginException storm fixed at the root:** battery_plus /
   connectivity_plus ship no web implementation the app can use;
   `deviceConditionBridgeProvider` now returns early on kIsWeb.
   (data-saver keeps its fail-open zero condition, which is what the
   bridge pushed anyway.)
5. **The relay redial storm (damus, nos.lol, offchain, kyrn,
   bitcoinhold) is the convergence tick's coverage planner working as
   designed** against unreachable hosts — dial failures are liveness's
   domain (RecordDial), the subscription ladder backs off 1s→1m, and
   the AIMD gate punishes NOTICE pressure. No code change; the noise is
   the network being down, not a loop.

## Remaining work

- [ ] The 29 remaining no-retry provider files — triage which are
      screen-mounted reads (same fix) vs fire-and-forget writes (no
      retry wanted).
- [ ] A repeatable e2e pin for the resume flow (this ticket's flow 1
      already covers create+reload twice; add a re-assertion that the
      feed renders within a ceiling after reload — ticket 02's timer).

## Comments
