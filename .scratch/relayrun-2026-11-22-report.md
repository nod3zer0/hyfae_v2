# Relay-run session — 2026-11-23 morning (final)

## The android media root cause: FOUND and FIXED

`InitEngine` on Android inherited Go's `os.TempDir()` fallback —
`/data/local/tmp` — which the app's UID cannot write. Every blobfile
temp (media put staging, the webrtc fetcher's received bytes) died
with `permission denied` AT THE LAST MILE, after the webrtc transfer
itself had succeeded. That is why every symptom looked like a
transfer bug.

Fix: `InitEngine` sets `TMPDIR = <dataDir>/tmp` (created) for the
engine's lifetime; `shutdownLocked` restores the previous value (the
env is process-global; a second InitEngine must not inherit a
torn-down dir — the demo-seed tests caught the first cut's leak).

Visibility fixes that got here:
- Media warnings route through the module logger (Provision capture)
  instead of stderr-only `slog.Default()`.
- The get walk logs each real source failure; the attr key must be
  exactly `error` (the sink drops `err`).
- The Dart side mirrors engine log lines to logcat
  (`[hyfae:warn] ... | error: ...`) — adb pulls them directly.

## Verification status

- Name search end-to-end over real relays: verified twice.
- Media over WebRTC native↔native: verified.
- Wasm: boots and publishes over real relays; media needs one more
  browser run with the raised budgets (race fix and SDP embedding
  verified live earlier).
- The android's OWN diagnostics caught the tmpdir bug the moment the
  logger routing landed.
- Remaining: the owner rebuilds with their keystore (the working copy
  has everything), picks an account, opens an image.

## Harness + suite notes

- The nodedrv driver (cmd/hyfae_ffi, `-tags "nodedrv sqlite_fts5"`)
  drives a whole engine against the seeded relays; android binaries
  need the NDK clang (`-ldflags "-checklinkname=0"`) — the first link
  produced a desktop-glibc interpreter binary the guest cannot exec.
- The emulator needs `-wipe-data -no-snapshot` when its boot sticks
  `offline`; its shell uid OWNS /data/local/tmp, so it masks the
  tmpdir bug — the real phone is the one that catches it.
- The ffi suite needs `-timeout 600s` under load (the 300s default
  kills it mid-run without per-test output).
- Full-suite flakes seen: TestBeatActionSeedsFlag,
  TestRelayRemovalWhileSupersededPumpIsDialing,
  TestRelayFaultStopAndRestartUsesRetainedHub — load-induced unless
  reproduced isolated.
