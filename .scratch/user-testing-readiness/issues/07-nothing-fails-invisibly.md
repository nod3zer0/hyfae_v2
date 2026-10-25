# 07: Nothing fails invisibly

Type: task
Status: implemented (2026-10-25); verified on the Go unit tier, the Flutter
  widget tier and the Linux render tier; browser (WASM) tier unverified here
Pairs with: 08 (the same events, two consumers: the user and the collector)

Three separate silences, all measured in the audit:

- **Engine-side `slog` output goes where the user cannot see it.** On the
  desktop tier it lands in a terminal nobody is running; on the browser tier it
  goes to a console nobody opens; on Android it goes to logcat. Engine errors
  that a user *can* see are the ones a module returned through the op channel —
  everything else is invisible by construction.
- **No crash or unhandled-error surface.** Not the auditor's claim that
  `debugPrint` is stripped in release (that is `assert`, and it is false) — the
  real gap is that nothing records or reports the failures the UI does not
  render, so a test user's "it just didn't load" has no artifact behind it.
- **No in-app way to say "this was wrong" without leaving the app.** A feedback
  path that requires opening an email client loses most of the cohort.

## Do

- A ring buffer of the last N engine-side warnings/errors, in the same shape
  the diagnostics already use (ticket 08), surfaced under Settings →
  Diagnostics, with copy and share.
- A `FlutterError.onError` / `PlatformDispatcher.onError` handler that records
  the frame instead of printing it, and a visible "something went wrong" state
  rather than a blank area — the wiki load-failure screen the rework branch
  just added is the pattern to follow, not to reinvent.
- A "report a problem" affordance on the error states themselves, pre-filled
  with the buffer, since that is the moment the context exists.
- Keep the buffer off the network by default; ticket 08 decides what gets
  pushed. A privacy-focused app's error log must not become a content leak:
  message, module, op name, timings — not post bodies.

## Tests

- A widget test that a thrown render error leaves a visible state and a
  recorded entry.
- A test that the buffer's entries carry no payload text from user content.

## Shipped (2026-10-25)

Both silences are closed, and the privacy line was made structural rather
than policy-filtered: nothing in either half of the pipeline *can* carry a
payload, so there is no filter to forget to update.

- `backend/cmd/hyfae_ffi/log_sink.go`: a slog handler that turns every
  Warn-or-worse record into a `{type:"log"}` event on the same wire as
  notifications — level, message, the `module` tag from the logger's own
  `With("module", ...)`, and the first `error` attr. Every other attr is
  dropped: attrs are where a future call site would put the unreviewed
  thing, so the veto is the handler's, not each call site's. Text capped at
  400 runes.
- The handler is **delivered** (`v3engine.WithLogger(...)` at `engine.New`),
  not `slog.SetDefault`'d. SetDefault makes the stdlib `log` package write
  *through* the new handler, and this codebase's pre-existing `defaultHandler`
  writes back through `log.Output` under the stdlib log mutex — a measured
  deadlock (the `cmd/hyfae_ffi` suite hung until go test's 600 s timeout).
  The reason is documented in the file so nobody reintroduces it.
- `lib/shared/diagnostics/diagnostics_store.dart`: the ring buffer — a
  process-global singleton ChangeNotifier (the engine, the render builder and
  boot all report from where there is no BuildContext), capacity 256, every
  text field capped at 400 runes. `DiagnosticsEntry` has **no field a payload
  could live in**. `DiagnosticsKind`'s enum names are wire words — ticket 08
  joins on them, so they rename like a protocol field. Exposed as a plain
  `Provider`, never a `ChangeNotifierProvider`: disposal would eat the buffer.
  `attachEngine` *swaps* the subscription (re-boot hands a new engine object).
- `lib/shared/engine/engine_helper.dart` records where the op name and the
  round-trip time actually meet: `opError` (error event, with `latencyMs`),
  `opTimeout`, `opRefused` (non-zero send status — recorded once even when the
  throw follows — or a send that died before an answer), and `opNoData` (the
  ack-with-no-data class). The store's engine-log listener folds backend
  `log` events into the same buffer.
- `lib/src/app/hyfae_error_widget.dart` + `main.dart`: the app's own
  `ErrorWidget.builder`, installed once (it is process-global) — a thrown
  build leaves "This screen failed to draw", not the default release-mode
  blank; `PlatformDispatcher.onError` records escaped async errors too. The
  Do list said the *onError handler* should record; recording lives in the
  builder instead because every path that shows the surface went through
  onError already (recording in both would double-count), and onError is
  where widget tests cannot reach. One record per built surface, whoever
  asked. Boxes under 200×120 dp get the mark, not sentences — an error widget
  that itself overflows is the worst failure shape this ticket could ship.
  `FormatException` is the reason the recorded text is cut at the first
  newline: its second line *is* the offending input, i.e. remote author text.
- `lib/modules/settings/diagnostics_screen.dart` + the Settings → About row:
  the buffer newest-first with kind glyph, `module.operation`, message,
  detail, latency and absolute stamps; the empty state reads as good news;
  "Copy diagnostics" puts the JSON bundle on the clipboard, "Report a
  problem" copies first and then opens a mail sheet — subject only, no
  recipient, no body (URL length with 256 entries; the clipboard is the
  payload, so a missing mail client swallows the launch error and the
  tester still has the artifact).
- Copy: 18 ARB keys en (with `@key` rationale) + cs in the informal register;
  the intro sentence states the privacy promise in user language ("lives on
  this device only, carries no post text and no messages").
- Tests: Go `log_sink_test.go` (5) — forwarding with module/operation/level,
  the attr veto asserted with planted `PRIVATE CONTENT` and `npub1example`
  attrs reaching the wire in none of its forms (only `error` is forwarded),
  Info dropped, the 400 cap, nil-sink and untagged-logger tolerance.
  Dart 22 tests in `diagnostics_store_test.dart` (ring, caps, export order,
  event filtering, attach-swap), `diagnostics_engine_test.dart` (each kind
  through the real EngineHelper over the mock, plus privacy on both the
  failure path and the mock's payload-echoing ack path),
  `hyfae_error_widget_test.dart` (the ticket's own test: thrown build →
  visible state + one entry, marker from the exception's second line absent;
  one record per build; clipboard; tiny box), `diagnostics_screen_test.dart`
  (empty state, newest-first order, copy, report-without-mail, the Settings
  row, Czech). Full widget suite 537 green; doctrine/l10n/contrast guards
  62 green with all ratchets unchanged.
- Render tier: three artifacts — `diagnostics_en.png`, `diagnostics_cs_320.png`
  and `error_surface.png`, each read visually. The Czech shot carries a
  `find.text('Diagnostika')` assertion of its own because locale is a *boot*
  preference: an earlier version re-pumped in the same test, silently
  photographed English under a Czech file name, and the guard makes that fail
  loudly next time.

## Ledgered decisions and open questions

- **The mail sheet has no recipient.** Whichever address reports should go to
  is the owner's call, and hardcoding one into a distributed app is worse
  than an empty To field; ticket 08's collector may make the in-app send the
  real path and reduce this to a convenience.
- **Backend log events ride `ctx.Log` only.** Direct `log.Printf` callers
  (e.g. `initFailed`) stay stderr-only — routing them through the sink is
  the SetDefault deadlock above; their failures already surface through
  `hy_last_error_json` and the boot-error entry.
- **The buffer is in-memory.** A crash that kills the isolate loses the
  buffer's tail; persistence is ticket 08's bounded local file, not a
  second mechanism here.
- **The browser (WASM) tier is unverified.** Everything is pure Dart over the
  existing event stream and `Clipboard`; no tier-specific risk is known, but
  the WASM runtime cannot be executed here and the claim is made from two
  tiers, not three.
