# Android media — root cause chain, complete (2026-11-23)

## The final answer

The android app's media never worked because **the engine's temp files
landed in `/data/local/tmp`** — Go's `os.TempDir()` on Android falls
back to `/data/local/tmp` when `$TMPDIR` is unset, and the app's UID
cannot write there (it is shell-owned). The webrtc fetcher's received
bytes staged there and died with:

```
open /data/local/tmp/hyfae-rtc-3071116321: permission denied
```

The transfer itself SUCCEEDED — the handshake, ICE, data channel and
frames all worked; the failure was the last-mile write. That is why
every prior symptom looked like a transfer bug: the linux node saw
`connected` then `data channel closed` (the fetcher aborted when the
write failed).

## The fix

`InitEngine` sets `TMPDIR` to `<dataDir>/tmp` (created) before any op
can run, and `shutdownLocked` restores the previous value — the env is
process-global and a second InitEngine (the tests, the app's account
switch) must not inherit a torn-down directory. The demo-seed test
failures on the first cut were exactly that leak, which is why the
restore exists.

## Visibility fixes landed on the way

- Media module warnings now route through the module logger
  (`Provision` capture) — `slog.Default()` is stderr-only on Android
  (release stderr is /dev/null).
- The get walk logs each real source failure with the attr key exactly
  `error` — the log sink forwards only the first error-named attr, and
  an attr named `err` vanished from the diagnostics.
- The Dart side mirrors engine log lines to logcat
  (`[hyfae:warn] ... | error: ...`) so adb pulls them directly.

## Verification status

- The emulator verified the engine's transfer path end-to-end — its
  shell uid owns /data/local/tmp, which is why it could never catch
  this bug.
- The phone's diagnostics caught it the moment the logger routing
  landed (the entry above).
- Remaining: the owner rebuilds with their keystore, picks an account,
  opens an image. adb logcat mirrors the lines now
  (`adb logcat | grep '[hyfae:'`), so any next failure is visible
  without an export.
