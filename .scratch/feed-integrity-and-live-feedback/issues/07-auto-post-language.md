# Automatic post language recognition

Type: task

Status: implemented — undeclared posts are recognized on-device and
filter by that recognition when the reader opted in.

## Problem

Posts without an author-asserted NIP-32 language label rendered no
language chip and passed the understood-language filter as unknown.

## Required behavior

- The author's declared label stays authoritative.
- Undeclared posts get an on-device detection from their content, with
  a confidence floor; short or ambiguous bodies stay unknown rather
  than guessing.
- The reader-visible chip states detection separately from an
  author-declared language.
- The understood-language filter uses the effective language: declared
  first, then confident detection. A body the detector cannot judge
  confidently passes rather than being hidden by a guess.

## Implementation

- `fast_language_detector` (pure Dart) added for on-device recognition.
- `effectivePostLanguage(Post)` in `lib/modules/twitter/edition_display.dart`
  returns declared label, else a detected code above the 0.45 score
  floor, else null.
- `filterByUnderstoodLanguages` uses `effectivePostLanguage`, so an
  undeclared body above the confidence floor is filtered like a
  declared row; an unjudgeable body passes.
- The post card language chip uses the effective language; its screen
  reader label says "Detected language" when the author declared none.
- ARB keys added for the detected-language semantics.

## Verification

- `flutter test test/post_language_detection_test.dart` — declared
  precedence, English/Czech recognition, unknown short/ambiguous bodies,
  and confident-recognition filtering all pass.
- `flutter test test/language_filter_test.dart` — undeclared readable
  bodies are judged by detection; ambiguous bodies pass.
- `flutter test test/feed_language_filter_test.dart` — existing
  understood-language behavior still passes.

## Comments
