# 01: An engine init failure must not kill the host app

Type: task
Status: open

`cmd/hyfae_ffi/main.go:24-30` is

```go
//export hy_init
func hy_init(config_json *C.char) C.int {
        InitEngine(configStr)
        return 0
}
```

and `InitEngine` calls `log.Fatalf` at `engine.go:191` (identity load/generate),
`engine.go:207` (store open) and `engine.go:342` (engine init). `log.Fatalf`
runs `os.Exit(1)` — inside a `c-shared` library loaded by a running Flutter
process, so the app does not show an error, it disappears. Meanwhile `hy_init`
returns `0` unconditionally, so when init *does* survive partway, Dart is told
it succeeded.

A test user hits this with an unreadable data directory, a corrupt store, a
disk-full first run, or a bad config — every one of which today looks like
"the app closes when I open it", which is the worst possible signal to receive
from a test build.

## Do

- `InitEngine` returns an error instead of exiting; the three `log.Fatalf`
  sites become wrapped errors naming the stage (identity / store / engine),
  because "identity" and "store" call for opposite user actions.
- `hy_init` returns the failure as a nonzero code and the message reaches Dart
  through the existing event channel (or a `hy_lastError` symbol — pick the one
  that does not need a second ABI change later; the FFI surface is six symbols
  and this is the reason to be careful, not to add a seventh casually).
- Dart shows a real screen on a nonzero init: what failed, what it means, what
  to do (retry / pick another data dir / report).
- Keep the simulator and `hyfsim` unaffected: they may keep failing fast, since
  a dead process is the right behaviour for a batch run.

## Tests

- A unit test that an unopenable store returns an error rather than exiting
  (assert on the error, not on a log line).
- The live e2e guard suite still compiles and its guarded cases pass.
