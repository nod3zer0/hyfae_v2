# 24 — wire the topic.autoSignals settings toggle

Type: task
Status: resolved
Priority: P2
Source: ticket 17 owner decision 2026-12-02: wire the toggle.

`topic.autoSignals{enabled}` opts the node into auto topic-signal editions: a background worker (≤1 pass/day per tag, only when the tag's top-relay set changed) re-publishes kind:30002 editions for tags THIS node has itself posted under (interest-gated, capped at 10, most-recent-first; a never-posted tag can never reach the wire — privacy by construction, network-pooling ticket 03). The op exists; no settings UI anywhere has ever enabled it.

Wire:
1. A persistence-backed preference (the settings table pattern the transport screen uses) + a settings row under the feed/tuning area: label it for what it does ("publish my top relays for tags I post in, automatically").
2. On boot (and on toggle), send `topic.autoSignals {enabled}`.
3. Widget test: toggling sends the op; the preference survives restart.

Acceptance: the toggle flips the engine's auto-signaling on/off across restarts; suites green.

## Comments

## Answer (2026-12-02)
- topicAutoSignals constant + moduleOps entry added to backend_endpoints.dart; API.md + BACKEND_API.md/json regenerated (conformance test green).
- The settings screen gained an _AutoSignalsTile: a SharedPreferences-backed switch (autoSignalsEnabled key) that persists the choice, sends topic.autoSignals{enabled} on toggle, and re-arms the worker on every boot (the topic module's worker state is per-cycle; a restart resets it to off unless the op re-arms). A send failure shows a Retry snackbar but does not roll the preference back — the next boot re-arms.
- l10n: settingsAutoSignalsTitle/Subtitle in en + cs.
- Tests: auto_signals_settings_test.dart — 3 tests (default off + toggle sends; stored true re-arms on boot; toggle off sends disable). All green; contract gates green; settings locale suite green.
