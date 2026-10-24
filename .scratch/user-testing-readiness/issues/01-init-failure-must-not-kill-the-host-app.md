# 01: An engine init failure must not kill the host app

Type: task
Status: resolved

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

## Answer

`log.Fatalf` is gone from the boot path and a failed boot is now a screen. The
chain, end to end:

- `engine.go`: `InitEngine` returns `error`. The three exit sites became
  `initFailed("identity"|"store"|"engine", err)`, which wraps with the stage
  word, records the failure in `lastInitErr`/`lastInitStage` under
  `lifecycleMu`, logs it (a developer still reads logcat) and returns it.
  `InitEngine` clears the record *first*, so a boot that succeeds cannot be
  reported against an older failure.
- `LastInitErrorJSON()` encodes `{"stage":…,"message":…}` (both `omitempty`, so
  a clean boot is `{}` — the value Dart sees after a recovered retry).
- `hy_init` returns 1 on error, 0 otherwise. The message crosses the ABI on a
  new symbol, `hy_last_error_json`, which returns a `C.CString` freed by the
  existing `hy_free_string`; `main_js.go` exports the same-named global so the
  browser tier has the identical contract. The FFI surface is now seven
  symbols, and the two tiers were changed in the same commit for that reason.
- `hyfae_worker.js` reads that guarded global into the `ready` message's new
  `error` field; `hyfae_bridge.js` passes it through **and stops memoizing a
  failure** — it clears `initPromise`, drops the worker handle, drains queued
  events and terminates the dead worker. Without that last part "Try again"
  would re-display one error forever, because `initPromise` caches whatever the
  first boot returned.
- Dart: `EngineInitException{stage, message}` on the transport seam, thrown by
  `FfiHyfaeEngine.initialize()` (which does not start the event bridge — nothing
  pumps events on a node that never booted) and by `WasmHyfaeEngine` before
  `onEvent` is wired and before `_initialized` flips.
  `HyfaeBindings.lastErrorJson()` looks the symbol up defensively: this Dart
  tree and the native library are separate build artifacts, and a hard lookup
  would turn "init failed, and here is why" into "the library is missing".
- `bootstrap.dart` splits the two cases the old code conflated. A library that
  will not **load** keeps the mock engine plus its banner — there is nothing
  left to ask. A library that loaded and refused to **boot** keeps an inert mock
  only so no provider dereferences a null, and hands the shell the failure; the
  banner is suppressed in that case because "native library failed to load" is
  a different, wrong story.
- `app.dart` is stateful now, and `EngineInitFailedScreen` replaces `home` while
  a failure is set: stage-specific sentence, the non-destructive reassurance,
  **Try again** (a real `bootstrapApp()` re-run; the `ProviderScope` is keyed on
  the engine instance because it reads `overrides` once and would otherwise keep
  talking to the node that died), **Copy details** (the verbatim engine line —
  a translated diagnostic matches nothing in the backend), and the restart hint
  for the tier you are on. Red sits on the icon, never on the words.

Tests: `cmd/hyfae_ffi/engine_init_failure_test.go` — unopenable store,
unreadable identity, and a recovered boot that clears the record and then
*answers* a query; `frontend/test/engine_init_failed_screen_test.dart` (6) —
stage picks the sentence and no other stage's, unknown stage hides the empty
details box, retry fires once and disables-and-renames while in flight, copy
puts the raw line on the clipboard, the gate blocks the app with no mock banner,
and the payload parser tolerates `{}`/null/''/a bare string. Full frontend suite
480 green; `go build ./...`, `go vet ./cmd/hyfae_ffi`, the
`GOOS=js GOARCH=wasm -tags nop2p` compile and the whole `cmd/hyfae_ffi` package
green. `hyfsim` and the simulator are untouched: they still exit on a dead node,
which is right for a batch run.

Two things to hand on rather than bury:

- **A stale build artifact silently reverts this fix.** `frontend/web/hyfae.wasm`
  is gitignored and was last built before this change; an old `.so` or `.wasm`
  exports an `hy_init` that always returned 0 and no `hy_last_error_json`, so
  the app goes back to booting "successfully" into a half-dead node. Ticket 09
  (build identity per tier) should carry the version handshake, and ticket 10's
  checklist needs "rebuild the engine artifact, do not trust the one in the
  tree".
- The ticket's suggested user action "pick another data dir" is **not**
  implemented, deliberately: `ffi_hyfae_engine.dart:28` takes
  `getApplicationDocumentsDirectory()`, so there is no second directory to pick
  on any tier, and on web there is no directory at all. The store-stage sentence
  names what to change instead (space and permissions on the device). A real
  recovery path belongs with ticket 05's key custody, where the thing worth
  saving is the mnemonic rather than the folder.

One pre-existing test flaked in the runs around these edits, and the note first
written here about it was **wrong**, so it is replaced rather than left standing.
`TestMultipleRequestsGetCorrectResponses` failed twice inside full-package runs
(in 0.04 s and 0.12 s) while passing alone; the first diagnosis blamed the 5-second
deadline being pressed by a cold first run. Retrying it a dozen times could not
confirm that, and rewriting the test to wait per request id turned the rare failure
into a **reliable** five-second timeout — which is how the real shape became
legible: `eventLoop` dispatches every request with `go handleRequest(req)`
(`engine.go:1826`), so the sink answers in *completion* order, not submission
order. The original test read the first three events off the sink and compared
their request ids as a set, so any other event in that window (module
notifications share the stream, `engine.go:702`) pushed one answer out and the set
mismatched — the fast failure; a helper that waited for id 1, then 2, then 3 threw
away whichever answer arrived first, which is why my rewrite failed every time.
The deadline was never the cause, and neither was this ticket's code.

Fixed in the change after this one, in `cmd/hyfae_ffi/engine_test.go`:
`collectResponses` drains the sink keyed by request id until every requested id is
answered (order-insensitive, notification-tolerant) and the test then asserts per
id that the answer came from the module and operation that id asked for — stronger
than the set comparison it replaces — and `TestQueueOverflowNoPanic` moved to its
own id range, since a request still in flight when a test shuts its engine down
answers into the *next* test's channel. Three consecutive full-package runs and a
`-count=2` run are green.
