# 02: Diagnose "Cannot modify an unmodifiable list" (×4)

Status: resolved
Type: task

## Body

User report: repeated `[flutter-error] Unsupported operation: Cannot
modify an unmodifiable list` (×4), appearing immediately after
`media_kit: NativeReferenceHolder: Allocated ...` — the first Player
construction, i.e. a video post rendering in the feed.

## Search performed

- App code: every `.add(`, `.insert(`, `.remove(`, `.sort(`, `.clear(`
  call over lists that could be const/fixed-length; all feed/widget
  providers build fresh lists or copy before mutating.
- markdown 7.3.1: `DelimiterRun.tryParse` sorts the caller's tag list,
  but `DisputedSpanSyntax` passes a fresh `[DelimiterTag(...)]` list.
- flutter_markdown_plus 1.0.12: `_kBlockTags` global mutation in
  build (a data race under concurrent builds) — but it grows a
  growable list, not an unmodifiable one.
- media_kit 1.2.6 + media_kit_video 1.3.1: playlist handling copies
  lists everywhere.
- shared_preferences: `getStringList` copies.
- Flutter framework: adaptive_text_selection_toolbar,
  text_selection_toolbar, table/TableRow rendering, SelectionArea
  code — no const-list mutation found.

No root cause identified from static reading.

## Answer

Mitigation shipped: `FlutterError.onError` in `frontend/lib/main.dart`
now prints `details.stack` alongside the exception, so the next
occurrence names its caller and turns this from a diagnosis into a
one-line fix. The error is non-fatal (the framework recovers), so this
waits on reproduction rather than speculative patching.

Related finding from the user's follow-up report ("in few seconds it
freezes. Its too resource hungry"): the freeze itself is ticket 01's
firehose (ingestion flood + a 24k-post feed payload), not this
unmodifiable-list error. The error is non-fatal (the framework recovers), so
this waits on reproduction rather than speculative patching.

## Comments

- If it correlates with the first Player construction specifically, a
  candidate next step is reproducing with a minimal feed of one video
  post and `flutter run --profile` — but the stack trace will likely
  settle it faster once it recurs.
