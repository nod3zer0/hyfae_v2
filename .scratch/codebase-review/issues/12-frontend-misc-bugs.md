# 12 — frontend misc P0 bugs: media_transport, composer editions, profile search, profile batch

Type: task
Status: open
Priority: P0
Source: review P0 #15, #16, #17, M19

- `media_transport_screen.dart:57` swallows failed `transport.get` then `_save` overwrites stored config with empty strings — failure state; save disabled until resolved.
- Composer: skip text-empty translation tabs once any tab published; wrap `recordUsed` best-effort (`twitter_compose_screen.dart:532-538,575-576,601-604`; `topic_provider.dart:60-63`).
- Profile Posts-tab quick-search narrows nothing (`profile_screen.dart:1713-1717` vs `_AuthorPostsList`:1797-1802,:1891) — render `searched` or delete the field.
- Profile screen batch: async-gap `Navigator.pop` after follow await (`:427-428`); forbidden `Colors.white` on accent (`:450-451` — design doctrine + `theme_contrast_test.dart`); uncached `ProfileService.get` FutureBuilder N+1 (`:782-785,:1020-1021`); other-profile body gated behind own `followsProvider` (`:96,198-210`).

Acceptance: widget tests; theme contrast test passes.

## Comments
