# 07: Nothing fails invisibly

Type: task
Status: open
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
