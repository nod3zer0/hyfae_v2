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

Root cause found and fixed (the stack-trace mitigation paid off
immediately — the user sent the trace on the next occurrence):

`twitter_feed_screen.dart:143` ranked posts with a conditional
expression carrying a cascade:

```dart
final rankedPosts = filter.isNeutral
    ? feedState.posts
    : <Post>[...feedState.posts]..sort(...);
```

Dart's grammar types conditional branches as `expressionWithoutCascade`,
so the cascade binds to the whole ternary *result*:

```dart
(filter.isNeutral ? feedState.posts : <Post>[...])..sort(...)
```

At the neutral default (what every fresh install runs) that sorts the
provider's own `const <Post>[]` — unmodifiable, hence the throw on
every feed rebuild (x4 = one per slice/state rebuild; the media_kit
correlation was coincidence: the first Player constructs in the same
rebuild batch). The non-neutral path had a second latent bug — the
copy was the intended sort target but the provider's list got mutated
in place on the neutral path.

Fix: plain `if/else` — neutral passes the list through untouched, the
ranked path sorts its own copy. Audited every other cascade-mutation
site in the codebase (`..sort`/`..clear`/`..addAll`): all the others
are statement-position cascades over locally-built lists, which is the
safe form. The `FlutterError.onError` stack-trace printing stays — it
is what turned a two-week mystery into a one-minute fix. The error is non-fatal (the framework recovers), so
this waits on reproduction rather than speculative patching.

## Comments

- If it correlates with the first Player construction specifically, a
  candidate next step is reproducing with a minimal feed of one video
  post and `flutter run --profile` — but the stack trace will likely
  settle it faster once it recurs.
