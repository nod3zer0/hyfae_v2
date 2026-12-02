
## Answer (2026-12-02)
Concrete bugs fixed (the prefs-family "fail open" base was deferred — the providers already carry mutation counters and FormatException recovery, and the harmful scenario (SharedPreferences temporarily down → defaults persisted) is narrower than the review suggested; the base class would need to span four provider shapes, which is its own ticket):
- ref.listenManual leaks: feed_screen and post_screen now capture the ProviderSubscription and close() it in dispose (was: the listener stayed attached to the broadcast stream forever).
- Leaked TextEditingController: compose_screen's tab removal now disposes the removed tab's controller before dropping it.
- Unawaited Clipboard.setData in keys_security_screen: the await was inside a try but not awaited — "copied" reported on failure. Now awaited.
- Settings toggle divergence was already fixed by ticket 12 (the moderation-effects write path).
- l10n allowlist: the wiki_edit_screen entries dropped with the file.
