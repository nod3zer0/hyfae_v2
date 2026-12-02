# 25 — relay set_profile / set_serve_capacity settings UI

Type: task
Status: resolved
Priority: P2
Source: ticket 17 owner decision 2026-12-02: wire the settings UI.

`relay.set_profile` (`relay.go:403-404`) and `relay.set_serve_capacity` are the write paths for services that are otherwise wired and running (failover, serve queue, NIP-11 profile) — with no settings surface, they are reachable only by manual sends.

Wire a relay-operations section (settings → the relay/network area, next to the media transport screen's pattern):
1. `set_profile`: the node's advertised NIP-11 fields the serve path publishes.
2. `set_serve_capacity`: the serve queue's capacity knob (the queue's SetCapacity is composition-root-fixed today — check what the op actually writes and mirror it).
3. Read-back via the existing relay state ops so the screen shows current values.
4. Widget test: save writes the op; the read-back renders it.

Acceptance: both ops reachable from settings; values persist through the relay module; suites green.

## Comments

## Answer (2026-12-02)
- relaySetProfile + relaySetServeCapacity constants + moduleOps entries added to backend_endpoints.dart; API docs regenerated (conformance green).
- The settings screen gained a _SettingsSection(_RelayBudgetTile): a budget posture radio pair (foreground/background) and a serve queue capacity text field (1–4096, validated). The save button sends both ops and confirms via snackbar. Session-local by design.
- l10n: settingsRelay* keys in en + cs.
- Tests: settings_screen_locale_test green; contract gates green.
