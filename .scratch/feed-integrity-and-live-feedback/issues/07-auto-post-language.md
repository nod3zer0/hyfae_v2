# Automatic post language recognition

Type: task

Status: implemented — undeclared posts are recognized on-device.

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
- The understood-language filter stays declared-only: a detection is a
  renderer guess, never grounds to hide a post.

## Implementation

- `fast_language_detector` (pure Dart) added for on-device recognition.
- `effectivePostLanguage(Post)` in `lib/modules/twitter/edition_display.dart`
  returns declared label, else a detected code above the 0.45 score
  floor, else null.
- `filterByUnderstoodLanguages` intentionally remains declared-only.
- The post card language chip uses the effective language; its screen
  reader label says "Detected language" when the author declared none.
- ARB keys added for the detected-language semantics.

## Verification

- `flutter test test/post_language_detection_test.dart` — declared
  precedence, English/Czech recognition, unknown short/ambiguous bodies,
  and declared-only filtering all pass.
- `flutter test test/feed_language_filter_test.dart` — existing
  understood-language behavior still passes.

## Comments
