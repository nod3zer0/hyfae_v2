# 12 — frontend misc P0 bugs: media_transport, composer editions, profile search, profile batch

Type: task
Status: resolved
Priority: P0
Source: review P0 #15, #16, #17, M19

- `media_transport_screen.dart:57` swallows failed `transport.get` then `_save` overwrites stored config with empty strings — failure state; save disabled until resolved.
- Composer: skip text-empty translation tabs once any tab published; wrap `recordUsed` best-effort (`twitter_compose_screen.dart:532-538,575-576,601-604`; `topic_provider.dart:60-63`).
- Profile Posts-tab quick-search narrows nothing (`profile_screen.dart:1713-1717` vs `_AuthorPostsList`:1797-1802,:1891) — render `searched` or delete the field.
- Profile screen batch: async-gap `Navigator.pop` after follow await (`:427-428`); forbidden `Colors.white` on accent (`:450-451` — design doctrine + `theme_contrast_test.dart`); uncached `ProfileService.get` FutureBuilder N+1 (`:782-785,:1020-1021`); other-profile body gated behind own `followsProvider` (`:96,198-210`).

Acceptance: widget tests; theme contrast test passes.

## Comments

## Answer (2026-12-02)
- media_transport_screen: a failed transport.get no longer leaves blank fields marked loaded — the form stays hidden behind a load-error state with a Retry (commonRetry key) that re-reads the stored config; _save cannot run until real values are in hand, so the overwrite-with-empty-strings data loss is structurally gone.
- Composer: a tab participates when it has WORDS (the shared media picker made the old per-tab test admit a text-empty tab whenever any media was selected); when no tab has words the first tab publishes the bare image post; the media attaches to the FIRST published tab only — the old loop re-attached the shared picker's media to every edition, duplicating the image set into each version. recordUsed is best-effort inside its own catch: a SharedPreferences failure no longer reports "post failed" after every tab already published.
- Profile Posts-tab quick-search: _AuthorPostsList renders the filtered `searched` list (its provider re-watch shadowed the field; the computed list had zero readers).
- Profile batch: the follow-await pop guards the SAME context it pops (the screen's always-mounted context was checked, the sheet's was popped — the async-gap crash); the follow button's Colors.white on accent became HyfaeColors.bg per the file's own precedent (the theme's last holdout of the forbidden pairing); both ProfileService.get FutureBuilders now read the cached profileProvider(pubkey).future (a rebuild no longer re-issues profile.get — one profile view was N+1 engine calls); a stranger's profile body no longer waits for the viewer's own follow list (every tab's consumption of it sits behind a !viewingOther branch; the tab construction is extracted into _profileTabs and gated only for the own profile).
- Friends-tab pagination and delete/rate slice routing landed with ticket 10.
Verification: dart analyze clean on every touched file; profile suites 9/9, compose edit 4/4, theme_contrast 33/33 green.
