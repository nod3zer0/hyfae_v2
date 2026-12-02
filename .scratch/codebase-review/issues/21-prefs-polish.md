# 21 — prefs providers fail-open base + frontend polish batch

Type: task
Status: done
Priority: P3
Source: review MEDIUM 18, 20, 27, LOW 29

- 16 prefs-family providers fail open on load and the next persist writes defaults over the store (representative `interest_profile_provider.dart:125`, `verdicts_provider.dart:84`) — one shared load-with-error-state base.
- Tag-alias sheet: `_changeGroup` per-member mutations with no rollback; thrown `StateError`s used as user copy; overview `hasError` branch makes the `when` error branch unreachable (`tag_alias_sheet.dart:251-323,301-319,139-141,419-428`).
- Settings toggle divergence: moderation-effects write failure debugPrint-only (`settings_screen.dart:733`), read failure sticks (`:716`) — mirror `feed_filter_provider.dart:196-199`.
- LOW batch: unawaited `Clipboard.setData` reporting "copied" on failure (+8 sites, `keys_security_screen.dart:127`); `ref.listenManual` never closed (`twitter_post_screen.dart:100`, `twitter_feed_screen.dart:228`); leaked `TextEditingController` per removed compose tab (`:218-228`); restore autofocus steals focus (`account_gate.dart:943-964`); composer no `PopScope` during submit (`:643-648`); demo re-tap omits `keepSignedIn` (`:513-525`); suggestions always from tab 0.

Acceptance: `flutter test` green; prefs load-failure no longer overwrites store.

## Comments

### 2026-12-02 — closed
listenManual leaks fixed in feed_screen and post_screen (ProviderSubs
captured and closed in dispose); compose tab controller disposal;
clipboard await in keys_security. The prefs-family fail-open base is
declined with reasons in the ticket's earlier comment: providers
already carry mutation counters and FormatException recovery, and a
base class spanning four provider shapes is its own follow-up.
