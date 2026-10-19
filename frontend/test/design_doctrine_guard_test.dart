// The design doctrine, enforced Dart-side (docs/agents/design-doctrine.md
// is the mapping; this is its teeth). The plugin kit's gates are
// browser/CSS based and blind to Flutter's canvas rendering, so the rules
// that can be checked statically are checked here, over the real sources:
//
// * no raw Color(0x...) outside the token files (lint_hardcodes)
// * no deprecated .withOpacity(
// * no one-sided borders on cards (the kit's slop tell), beyond the
//   reviewed allowlist (thread-indent depth cue)
// * zero emoji in sources (check_no_emoji, ported to scan .dart)
// * fontSize: literals outside the token files never GROW (the ratchet —
//   the pre-token UI is ~330 strong; it burns down, never up)
// * and the token files the ratchet SKIPS still obey the 11px floor, which
//   needs its own check precisely because they are skipped
//
// A skipped gate is not a pass; these run in the normal `flutter test`
// suite, so CI sees them on every push.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

/// Emoji + dingbat pictographs, ported from the kit's check_no_emoji.py
/// (same ranges). Deliberately EXCLUDES arrows and box-drawing, which
/// are legitimate typographic notation.
final RegExp _emoji = RegExp(
  '[\u{1F000}-\u{1FAFF}]|[\u{2600}-\u{26FF}]|[\u{2700}-\u{27BF}]'
  '|[\u{2B00}-\u{2BFF}]|[\u{FE0F}]|[\u{20E3}]',
  unicode: true,
);

/// A raw `fontSize:` together with the pixels it names, for the scans that
/// read sizes rather than merely count them.
final RegExp _fontSizePx = RegExp(r'fontSize:\s*(\d+)');

/// The files allowed to define colors and sizes: the token source and its
/// sanctioned alias layer. Everything else composes from them.
const List<String> _tokenFiles = <String>[
  'hyfae_tokens.dart',
  'app_theme.dart',
];

/// Reviewed one-sided-border deviations: the thread-indent rule on
/// nested replies is a depth cue (the Reddit/HN convention), not the
/// decorative accent-bar tell.
const List<String> _oneSidedBorderAllowlist = <String>[
  'comment_thread_widget.dart',
];

/// The ratchet: fontSize: literals outside the token files, as of the
/// guard's introduction. May only shrink — every migration lowers this
/// to the then-current count; at zero it becomes an assertion of zero.
///
/// Lowered 333 -> 302 -> 300 -> 297 (the post card's `fontSize: 8` language
/// flag and its `fontSize: 10` edition count, then the backfill bar's three
/// status lines: all under the 11px floor, all carrying information, now the
/// caption token).
///
/// The 333 had drifted 29 above the tree it guards — an upper bound nobody
/// re-measures stops being a ratchet and becomes a 29-literal allowance —
/// and the old count included comment prose and formatter line-wraps, so
/// documenting a migration registered as new debt. Re-measure rather than
/// guess (same rule the test applies: occurrences on non-comment lines):
/// `grep -rn --include='*.dart' --exclude=hyfae_tokens.dart \`
///  `--exclude=app_theme.dart 'fontSize:' lib | sed 's/^[^:]*:[0-9]*://' \`
///  `| grep -vE '^[[:space:]]*(//|\*)' | grep -o 'fontSize:' | wc -l`
const int _maxFontSizeLiterals = 297;

/// Collects every .dart file under lib/, excluding nothing: generated
/// files are under lib/l10n/generated/ and are checked too (they are
/// shipped copy, and the emoji rule wants them).
List<File> _dartSources() {
  final Directory lib = Directory('lib');
  return lib
      .listSync(recursive: true)
      .whereType<File>()
      .where((File f) => f.path.endsWith('.dart'))
      .toList();
}

void main() {
  final List<File> sources = _dartSources();
  // Sanity: the scan must see the tree it is guarding, not silence.
  test('the source scan sees the tree', () {
    expect(sources.length, greaterThan(100));
  });

  test('no raw color literals outside the token files', () {
    final List<String> violations = <String>[];
    for (final File f in sources) {
      if (_tokenFiles.contains(f.path.split(Platform.pathSeparator).last)) {
        continue;
      }
      int n = 0;
      for (final String line in f.readAsLinesSync()) {
        n++;
        if (line.contains('Color(0x')) {
          violations.add('${f.path}:$n');
        }
      }
    }
    expect(
      violations,
      isEmpty,
      reason: 'Use HyfaeTokens — a raw hex color is a second theme.',
    );
  });

  test('no deprecated withOpacity calls', () {
    final List<String> violations = <String>[];
    for (final File f in sources) {
      int n = 0;
      for (final String line in f.readAsLinesSync()) {
        n++;
        if (line.contains('.withOpacity(')) {
          violations.add('${f.path}:$n');
        }
      }
    }
    expect(
      violations,
      isEmpty,
      reason: 'withOpacity is deprecated; use .withValues(alpha: ...).',
    );
  });

  test('no hand-rolled relative timestamps outside the locale seam', () {
    // The screenshot pass turned up THREE private relative-time
    // formatters (post cards, wiki teasers, the cached-media list), each
    // hardcoding English `m ago` / `hr ago` / `d ago` — so the most-seen
    // string in the app read `290d ago` on the Czech build. It is the
    // defect relative_time.dart's header describes, re-invented per
    // screen because the sanctioned seam offered only the long form (it
    // has formatRelativeCompact now).
    //
    // This is a source rule because nothing else can see it: no ARB key
    // covers a hardcoded English word, no string sweep finds it, and a
    // monolingual reviewer reads right past it.
    final RegExp englishAgo = RegExp(r"ago\s*'");
    final List<String> violations = <String>[];
    for (final File f in sources) {
      // Generated localizations ARE shipped copy, in every language.
      if (f.path.contains('l10n${Platform.pathSeparator}generated')) {
        continue;
      }
      int n = 0;
      for (final String line in f.readAsLinesSync()) {
        n++;
        final String t = line.trim();
        if (t.startsWith('//') || t.startsWith('*') || t.startsWith('///')) {
          continue;
        }
        if (englishAgo.hasMatch(line)) {
          violations.add('${f.path}:$n');
        }
      }
    }
    expect(
      violations,
      isEmpty,
      reason:
          'Relative time renders through formatRelative / '
          'formatRelativeCompact (shared/l10n/relative_time.dart) or the '
          'RelativeTimestamp widget, all of which are handed the active '
          'language. A literal "ago" is English under every locale.',
    );
  });

  test('no one-sided borders outside the reviewed allowlist', () {
    final List<String> violations = <String>[];
    for (final File f in sources) {
      if (_oneSidedBorderAllowlist.contains(
        f.path.split(Platform.pathSeparator).last,
      )) {
        continue;
      }
      int n = 0;
      for (final String line in f.readAsLinesSync()) {
        n++;
        if (line.contains('Border(left:') ||
            line.contains('Border(right:') ||
            line.contains('Border(top:') ||
            line.contains('Border(bottom:')) {
          violations.add('${f.path}:$n');
        }
      }
    }
    expect(
      violations,
      isEmpty,
      reason:
          'Full hairline Border.all or surface separation — status '
          'by icon + text, never a one-sided color bar.',
    );
  });

  test('zero emoji in sources', () {
    final List<String> violations = <String>[];
    for (final File f in sources) {
      int n = 0;
      for (final String line in f.readAsLinesSync()) {
        n++;
        if (_emoji.hasMatch(line)) {
          violations.add('${f.path}:$n');
        }
      }
    }
    expect(
      violations,
      isEmpty,
      reason:
          'Icons are IconData, never emoji (the doctrine\'s '
          'number-one generated-work tell).',
    );
  });

  test(
    'fontSize literals outside the token files never grow (the ratchet)',
    () {
      int count = 0;
      final List<String> firstHits = <String>[];
      for (final File f in sources) {
        if (_tokenFiles.contains(f.path.split(Platform.pathSeparator).last)) {
          continue;
        }
        int n = 0;
        for (final String line in f.readAsLinesSync()) {
          n++;
          // Comment-only lines are excluded, and occurrences are counted
          // rather than lines. Both mattered: prose in a doc comment that
          // *names* the pattern it is deprecating ("the raw fontSize: 8 this
          // replaces") was counted as debt, so writing down a migration made
          // the debt look bigger — and `dart format` splitting one long
          // `TextStyle(...)` across lines moved the number without any code
          // changing. A ratchet that moves when you document it, or when the
          // formatter runs, is not measuring code.
          final String t = line.trim();
          if (t.startsWith('//') || t.startsWith('*')) {
            continue;
          }
          final int hits = 'fontSize:'.allMatches(line).length;
          if (hits > 0) {
            count += hits;
            if (firstHits.length < 5) firstHits.add('${f.path}:$n');
          }
        }
      }
      // The pre-token UI's debt, held not grown. When a migration lowers
      // the real count, lower _maxFontSizeLiterals with it; at zero,
      // replace this with expect(count, 0).
      expect(
        count,
        lessThanOrEqualTo(_maxFontSizeLiterals),
        reason:
            'New UI composes HyfaeText styles; a raw fontSize: is '
            'legacy debt (currently ${firstHits.join(', ')}, ...). Either '
            'use the token styles or lower the ratchet only ever '
            'downward.',
      );
    },
  );

  test('HyfaeText styles carry no off-scale overrides in their own file', () {
    // The token file's own sizes are the scale: 22/16/14/13/12/11. This
    // pins it, so a new "just one more size" needs a token decision,
    // not a drive-by.
    final Set<double> scale = <double>{};
    final File tokens = File('lib/shared/theme/hyfae_tokens.dart');
    final RegExp fontSize = RegExp(r'fontSize:\s*(\d+)');
    for (final String line in tokens.readAsLinesSync()) {
      final RegExpMatch? m = fontSize.firstMatch(line);
      if (m != null) {
        scale.add(double.parse(m.group(1)!));
      }
    }
    expect(scale, <double>{11, 12, 13, 14, 16, 22});
  });

  test('the theme file obeys the same 11px floor as every other file', () {
    // The floor is stated as "no copy below 11px" and guarded by the
    // ratchet — which SKIPS the token files. That exclusion is right for
    // colors and was a hole for sizes: the one file allowed to set a size
    // was the one file with no floor, and it used the gap. `bodySmall` and
    // `labelSmall` shipped at 10px in app_theme.dart, uncaught by any gate,
    // and bodySmall is the style Material renders its own helper text with
    // — text the framework writes for the user, under the floor the app
    // claims for itself. A floor the size-authoring file does not have is
    // not a floor.
    final File themeFile = File('lib/shared/theme/app_theme.dart');
    final Map<String, int> tooSmall = <String, int>{};
    int line = 0;
    for (final String text in themeFile.readAsLinesSync()) {
      line++;
      final String t = text.trim();
      if (t.startsWith('//') || t.startsWith('*')) {
        continue;
      }
      for (final RegExpMatch m in _fontSizePx.allMatches(t)) {
        final int px = int.parse(m.group(1)!);
        if (px < 11) {
          tooSmall['app_theme.dart:$line'] = px;
        }
      }
    }
    expect(
      tooSmall,
      isEmpty,
      reason:
          'the smallest size this app ships copy at is 11 (HyfaeText '
          'pins the scale); found $tooSmall in the theme itself, where '
          'the ratchet cannot see it.',
    );
  });
}
