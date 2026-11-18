// The design doctrine, enforced Dart-side (docs/agents/design-doctrine.md
// is the mapping; this is its teeth). The plugin kit's gates are
// browser/CSS based and blind to Flutter's canvas rendering, so the rules
// that can be checked statically are checked here, over the real sources:
//
// * no raw Color(0x...) outside the token files (lint_hardcodes)
// * no Material `Colors.<name>` at a call site either — the same second theme
//   reached through the framework instead of a hex literal, invisible to the
//   rule above and to the contrast test (its own ratchet, its own count)
// * no deprecated .withOpacity(
// * no one-sided STATUS bar on a card (the kit's slop tell) — read from
//   whole sources, so a line break cannot hide one, and by the color it
//   wears, so a neutral hairline separator is not mistaken for it
// * zero emoji in sources (check_no_emoji, ported to scan .dart)
// * fontSize: literals outside the token files never GROW (the ratchet —
//   the pre-token UI is ~330 strong; it burns down, never up)
// * and the 11px floor, both halves of it: inside the token files the ratchet
//   SKIPS (an exact assertion — that file has no excuse), and outside them
//   (a second ratchet — 59 sites predate the check and cannot migrate inside
//   a design pass, so the number may only fall until it becomes the exact
//   assertion the prose always claimed to be)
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

/// One `Border(...)` call, INCLUDING the newlines `dart format` puts
/// between its arguments.
///
/// The guard's first version searched each line for the literal
/// `Border(left:`, which meant the rule it enforces could be evaded by a
/// line break — and it was: the profile's correction cards carry a 3px
/// amber left bar written as `border: Border(` + `left: …` on the next
/// line (`profile_screen.dart:1021-1022`), the exact accent-bar tell this
/// test exists to catch, unflagged for as long as the file has existed.
/// Scanning whole sources instead of lines is also what lets the check
/// count the SIDES a call declares, which the line form could not see.
final RegExp _borderCall = RegExp(r'Border\(((?:[^()]|\([^()]*\))*)\)');
final RegExp _borderSide = RegExp(
  r'\b(left|right|top|bottom):\s*(?:const\s+)?BorderSide\(([^)]*)\)',
);

/// A hue that MEANS something in this app's vocabulary (status, verdict,
/// destructive) — as opposed to `border`/`outline`, which is the neutral
/// hairline color. A one-sided rule drawn in one of these is the slop tell;
/// the same geometry in the hairline color is a separator or a depth cue.
final RegExp _statusHue = RegExp(
  r'\b(?:HyfaeColors|HyfaeTokens|Colors)\.'
  r'(accent|amber|red|green|orange|blue|yellow|error)[A-Za-z]*',
);

/// The ratchet: fontSize: literals outside the token files, as of the
/// guard's introduction. May only shrink — every migration lowers this
/// to the then-current count; at zero it becomes an assertion of zero.
///
/// Lowered 333 -> 302 -> 300 -> 297 (the post card's `fontSize: 8` language
/// flag and its `fontSize: 10` edition count, then the backfill bar's three
/// status lines: all under the 11px floor, all carrying information, now the
/// caption token) -> 291 (the profile pass: the correction card's verdict
/// label, the agreement readout's magnitude, the "rest of tags" heading and
/// the radar's axis legend — four literals at 10px, all of them carrying the
/// information that made them necessary, none of them able to survive a
/// reader who needs 11px to see it) -> 290 (the same pass, second look: the
/// tag line under each rating-history row, 10px monospace — the PNG showed it
/// was the smallest text on a card whose only job is saying which topic a
/// rating belongs to).
///
/// Re-measured with the one-liner below rather than computed as 297 - 4, and
/// the measurement disagreed with the arithmetic: the tree under the previous
/// constant held 295, not 297. Two literals of slack, i.e. the same failure as
/// the 29 above, just younger — someone lowered the number by what a migration
/// removed instead of by what the tree contained. The constant below is a
/// measurement taken today, not an account of what this pass deleted — though
/// for once the two agree, which is what a healthy instrument looks like: 291
/// before this pass's one migration, 290 after, constant moved by exactly one.
///
/// The 333 had drifted 29 above the tree it guards — an upper bound nobody
/// re-measures stops being a ratchet and becomes a 29-literal allowance —
/// and the old count included comment prose and formatter line-wraps, so
/// documenting a migration registered as new debt. Re-measure rather than
/// guess (same rule the test applies: occurrences on non-comment lines):
/// `grep -rn --include='*.dart' --exclude=hyfae_tokens.dart \`
///  `--exclude=app_theme.dart 'fontSize:' lib | sed 's/^[^:]*:[0-9]*://' \`
///  `| grep -vE '^[[:space:]]*(//|\*)' | grep -o 'fontSize:' | wc -l`
// 286, measured by the command above after the first-run tour pass renamed
// the boot gate (`onboarding_screen.dart` → `boot_waiting_screen.dart`) and
// moved its heading off `fontSize: 32` onto `HyfaeText.display`. Re-measured
// rather than computed as 287 - 1, and for the second time the two agree,
// which is what a healthy instrument looks like.
const int _maxFontSizeLiterals = 286;

/// The floor, as a ratchet: `fontSize:` literals below 11px outside the token
/// files. May only shrink.
///
/// Why this exists as a separate instrument when the doctrine states the rule
/// in prose ("no copy below 11px") and a floor test already lives in this file:
/// the existing floor test reads the THEME file, because the pass that wrote it
/// found `bodySmall`/`labelSmall` under the floor and said — correctly — "a
/// floor the size-authoring file does not have is not a floor". The other half
/// was never done: everywhere OUTSIDE the token files, the 11px floor has been
/// prose-only, enforced by nothing but the count ratchet above, which counts
/// literals and is indifferent to their value. So `fontSize: 8` in any ordinary
/// widget passes this guard as long as it is the only new one. That is exactly
/// how the reputation tab's tag line shipped at 10px while the guard was green.
///
/// 59, measured: 51 at 10px and 8 at 9px, across 25 files. Worst first:
/// `wiki_revision_screen.dart` (7), `wot_history_screen.dart` (5),
/// `twitter_post_card.dart` (5), `feed_video_player.dart` (4).
///
/// The 9s deserve naming, because they are two defects standing on each other:
/// all eight are overlay text on a video frame, three of them visible here —
/// `feed_video_player.dart:255` and `:282` are `Colors.white` at 9px on pixels
/// no token owns, and `:213` is `textMuted`, the decoration tier, at the
/// smallest size in the app. Under the doctrine that is the composite-surface
/// rule (measure against what is actually on screen: a video has no `surface`
/// token, so a passing contrast test here is measuring a card that isn't
/// there) plus the floor plus the tier rule, in one file, with no gate able to
/// see any of it — the reason this constant exists.
///
/// Not migrated here — this pass owns the profile
/// surface, and a 26-file type-scale migration smuggled into a design pass is a
/// diff nobody can review. So the count is pinned where it stands and every
/// future migration lowers it, which is the same shape as the ratchet above and
/// reaches zero eventually, at which point it becomes the assertion the prose
/// always claimed to be.
///
/// Re-measure rather than subtract:
/// `grep -rn --include='*.dart' --exclude=hyfae_tokens.dart \`
///  `--exclude=app_theme.dart -E 'fontSize: *(0?[0-9]|10)([.,][0-9])?[,)]' lib \`
///  `| grep -vE ':[0-9]+: *(//|\*)' | wc -l`
///
/// The regex stops at 10 by construction (`0?[0-9]|10`), so it cannot silently
/// widen to 11px copy; if the scale's floor ever moves, this constant and the
/// alternation move together.
/// 58, measured the same day as the fontSize count below it: the
/// map's 10px relay-host word was the one site this pass removed.
const int _maxSubFloorFontSizeSites = 58;

/// The second ratchet: Material `Colors.<name>` call sites outside the token
/// files, `Colors.transparent` excepted. See the test for why a class-scoped
/// color needs its own counter — the hex guard cannot see it and neither can
/// the contrast test, because there is no token pair to measure.
///
/// 72, measured after the network-map pass took the self node's
/// `Colors.white` onto the accent-fill token rule. The first
/// measurement said 79 and was wrong by the six occurrences living in
/// comment prose — the same mistake that let the fontSize constant
/// drift 29 above its tree, caught here by making the documented
/// command skip comment lines exactly like the test does, so the
/// number in the constant and the number the test prints are the
/// same measurement.
///
/// 68, re-measured by that same command after the first-run tour pass renamed
/// the boot gate (`onboarding_screen.dart` → `boot_waiting_screen.dart`) and put
/// its four raw hues — black page, greenAccent hub glyph, white wordmark,
/// greenAccent spinner — onto `HyfaeTokens`. The measurement and the arithmetic
/// agree here, which is the point: a constant moved by what the tree holds, not
/// by what the pass remembers deleting.
const int _maxMaterialPaletteUses = 68;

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

  test('no one-sided status bar on a card (the slop tell)', () {
    // What the doctrine forbids is the DECORATIVE ACCENT BAR: a rule on one
    // edge in a hue that carries meaning, standing in for a status the UI
    // should state with an icon and words. A one-sided hairline in the
    // NEUTRAL border color is a different object — it is a separator (the
    // rule above a post's action row) or a depth cue (nested replies) — and
    // saying so keeps this check honest instead of merely strict. The
    // previous version banned the shape and missed the meaning: it would
    // have failed four legitimate separators had they been written on one
    // line, while missing an amber 3px bar that was not.
    final List<String> violations = <String>[];
    for (final File f in sources) {
      final String src = f.readAsStringSync();
      // Ranges of every `Border(...)` call, then the sides matched against
      // the WHOLE source and assigned to a call by position. Matching sides
      // inside a captured group would be shorter but reports the group's
      // offsets, i.e. line 1 for every violation — a finding nobody can
      // open is not a finding.
      final List<List<int>> calls = <List<int>>[
        for (final RegExpMatch call in _borderCall.allMatches(src))
          <int>[call.start, call.end],
      ];
      for (final RegExpMatch side in _borderSide.allMatches(src)) {
        if (!calls.any(
          (List<int> r) => side.start >= r[0] && side.start < r[1],
        )) {
          continue; // a loose `BorderSide` (an InputBorder's side, etc.)
        }
        final String decl = side.group(2)!;
        final RegExpMatch? width = RegExp(
          r'width:\s*([\d.]+)',
        ).firstMatch(decl);
        final double px = width == null ? 1.0 : double.parse(width.group(1)!);
        final bool statusHue = _statusHue.hasMatch(decl);
        if (statusHue || px >= 2) {
          final int line =
              '\n'.allMatches(src.substring(0, side.start)).length + 1;
          violations.add('$line ${side.group(1)}: ${decl.trim()}');
        }
      }
    }
    expect(
      violations,
      isEmpty,
      reason:
          'One edge in a status hue, or a rule 2px and up, is the '
          'accent-bar tell: state the status with icon + text and use a '
          'full hairline Border.all. Found $violations',
    );
  });

  test('Material palette literals outside the token files never grow', () {
    // The raw-hex rule has an exploitable neighbour: `Color(0xFFB85050)` is
    // banned, `Colors.redAccent` is not, and both are a second theme wearing
    // the framework's name. The profile pass put three of them on screen at
    // once — a Follow button in Material white on an accent fill (2.91:1,
    // measured), the same "Unfollow" word in `redAccent` in one row and
    // `HyfaeColors.red` in the next, and a FAB whose pairing no gate had ever
    // seen. Neither the hex guard nor the contrast test could see it: the
    // colors come from a class, not a literal, and `theme_contrast_test.dart`
    // measures the TOKEN pairs — a Material color at a call site is invisible
    // to both by construction.
    //
    // 73 is not a clean bill, it is the standing debt, measured rather than
    // guessed (the same discipline that caught the fontSize ratchet drifting
    // 29 above the tree it guards). The command has to skip comment lines and
    // count OCCURRENCES, i.e. do what this test does, or the two numbers
    // disagree and one of them is fiction:
    //
    // `grep -rn --include='*.dart' --exclude=hyfae_tokens.dart \`
    //  `--exclude=app_theme.dart '[^a-zA-Z]Colors\.' lib \`
    //  `| sed 's/^[^:]*:[0-9]*://' | grep -vE '^[[:space:]]*(//|\*)' \`
    //  `| grep -o '[^a-zA-Z]Colors\.[A-Za-z0-9_]*' | grep -v '\.transparent' | wc -l`
    //
    // The `[^a-zA-Z]` guard is load-bearing: without it every `HyfaeColors.x`
    // in the tree matches too, and the "debt" reads 944 instead of 73 — a
    // number so wrong it would have been reported as a win.
    //
    // `Colors.transparent` is excluded on purpose: it is not a color choice,
    // it is the absence of one ("the sheet paints its own container"), and
    // counting it would push the next session toward `withValues(alpha: 0)` to
    // satisfy a number. Everything else here — white, black, greenAccent,
    // white54 — is a hue the palette does not own.
    final RegExp materialColor = RegExp(r'[^A-Za-z]Colors\.([A-Za-z0-9_]+)');
    int count = 0;
    final List<String> firstHits = <String>[];
    for (final File f in sources) {
      if (_tokenFiles.contains(f.path.split(Platform.pathSeparator).last)) {
        continue;
      }
      int n = 0;
      for (final String line in f.readAsLinesSync()) {
        n++;
        final String t = line.trim();
        if (t.startsWith('//') || t.startsWith('*')) {
          continue;
        }
        for (final RegExpMatch m in materialColor.allMatches(line)) {
          if (m.group(1) == 'transparent') {
            continue;
          }
          count++;
          if (firstHits.length < 5) {
            firstHits.add('${f.path}:$n Colors.${m.group(1)}');
          }
        }
      }
    }
    // ignore: avoid_print
    print('Material `Colors.` uses outside the token files: $count');
    expect(
      count,
      lessThanOrEqualTo(_maxMaterialPaletteUses),
      reason:
          'A Material color is a second theme: HyfaeTokens owns this app\'s '
          'hues, and a call-site color is one no contrast gate can see. '
          'Currently ${firstHits.join(', ')} ... — migrate it, or if it is '
          'genuinely outside the palette, say so in the doctrine ledger and '
          'lower this number with the migration, never above it.',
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

  test(
    'the 11px floor holds outside the token files too (the other ratchet)',
    () {
      // The test above closes the theme file. This one is the other half of the
      // same sentence, and it was never closed: for every ordinary widget, "no
      // copy below 11px" lived in prose only, while the ratchet that guards
      // ordinary files counts `fontSize:` literals and does not read their
      // value. A literal at 9px therefore passes while the file's own comment
      // explains why 11 is the floor.
      //
      // The count is the debt, not a verdict — see `_maxSubFloorFontSizeSites`
      // for what is in it and why it is not being migrated inside a design pass.
      // What this test buys is direction: the number cannot go up, so the next
      // sub-floor literal has to be a migration elsewhere, and the 26 files that
      // already hold one are on the record instead of in a grep nobody runs.
      final Map<String, int> byFile = <String, int>{};
      final List<String> worst = <String>[];
      int count = 0;
      for (final File f in sources) {
        if (_tokenFiles.contains(f.path.split(Platform.pathSeparator).last)) {
          continue;
        }
        int n = 0;
        int inThisFile = 0;
        for (final String text in f.readAsLinesSync()) {
          n++;
          final String t = text.trim();
          if (t.startsWith('//') || t.startsWith('*')) {
            continue;
          }
          for (final RegExpMatch m in _fontSizePx.allMatches(t)) {
            final int px = int.parse(m.group(1)!);
            if (px >= 11) {
              continue;
            }
            count++;
            inThisFile++;
            if (worst.length < 5) {
              worst.add('${f.path}:$n ${px}px');
            }
          }
        }
        if (inThisFile > 0) {
          byFile[f.path] = inThisFile;
        }
      }
      // ignore: avoid_print
      print(
        'sub-11px fontSize sites outside the token files: $count in '
        '${byFile.length} files',
      );
      expect(
        count,
        lessThanOrEqualTo(_maxSubFloorFontSizeSites),
        reason:
            'Below 11px is below this app\'s own floor, whatever the size is '
            'for. Currently ${worst.join(', ')} ... across ${byFile.length} '
            'files — migrate to a HyfaeText style, or if this site truly is '
            'not copy (a glyph, an icon-sized numeral), lower the constant and '
            'say what it is. Never raise it.',
      );
    },
  );

  test('every sized style the theme declares names the font family', () {
    // `ThemeData(fontFamily: 'Inter')` seeds `textTheme` and NOTHING else. A
    // component theme's text style is applied by its widget AS the style, so
    // an entry that declares a size with no family REPLACES the
    // Inter-carrying default with the embedder's fallback face. Measured on
    // the linux embed rather than recalled (`Corrections` at 12px: 62.0 in the
    // fallback, 66.3 in Inter — 7%): FilledButton, TextButton, OutlinedButton
    // and Chip labels — the most common text in the app — were all drawn in
    // the fallback, while `InputDecoration`, `SearchBar` and `ListTile`, which
    // merge instead of replace, kept Inter. The profile's tab labels carried
    // the same defect and were the only ones that announced itself, because a
    // "Correction" clipped at 280dp is what 7% of width looks like when the
    // label was already at the edge.
    //
    // Nothing can SEE this by looking: the fallback face is a plausible
    // sans-serif, so every screen of it reads as "the app". It is a scan or
    // nothing.
    //
    // The rule is scoped to the token files, and that scoping is a measurement
    // too. 294 `TextStyle`s in lib/ declare a size with no family and NOT ONE
    // is a defect — `Text(style: …)` merges with the inherited
    // DefaultTextStyle and keeps its family (verified: merged family = Inter).
    // A guard that fired 294 times would be deleted within a week; this one
    // fires only when a theme entry opts the app out of its own typeface.
    final RegExp sizedStyle = RegExp(r'TextStyle\(((?:[^()]|\([^()]*\))*)\)');
    final List<String> offenders = <String>[];
    int sized = 0;
    for (final String name in _tokenFiles) {
      final File file = File('lib/shared/theme/$name');
      // Comment lines are blanked, not dropped: the line number in the
      // failure message has to still point at the right line.
      final String src = file
          .readAsLinesSync()
          .map(
            (String l) =>
                l.trimLeft().startsWith('//') || l.trimLeft().startsWith('*')
                ? ''
                : l,
          )
          .join('\n');
      for (final RegExpMatch m in sizedStyle.allMatches(src)) {
        final String body = m.group(1)!;
        if (!body.contains('fontSize')) continue;
        sized++;
        if (body.contains('fontFamily')) continue;
        final int at = '\n'.allMatches(src.substring(0, m.start)).length + 1;
        offenders.add('$name:$at');
      }
    }
    // ignore: avoid_print
    print(
      'sized styles declared in the token files: $sized, without a '
      'family: ${offenders.length}',
    );
    expect(
      offenders,
      isEmpty,
      reason:
          'a sized style with no family draws in the embedder\'s fallback, '
          'not Inter — the app declares Inter once at ThemeData and that '
          'reaches textTheme only. Found $offenders. Fix: name the family '
          '(or take a HyfaeText style, which already does).',
    );
  });

  test('the app has one avatar, so a person has one face', () {
    // The profile pass found the same human being rendered nine different ways
    // depending on where you met them: two characters of their name in the feed,
    // one in the editor, a person glyph in the profile header (a hand-rolled
    // `Container`, because the header did not use the avatar widget at all), the
    // literal 'U' in search, a fragment of their public key in the DM list,
    // the WHOLE nickname in the wiki header, and a Material `CircleAvatar` with
    // its own fill token and its own fallback letter in the author trust sheet.
    //
    // `AvatarWidget(name:)` owns the derivation now (see
    // test/avatar_fallback_mark_test.dart), which handles the call sites that
    // exist. This scan handles the ninth one: an app can always grow a second
    // avatar component, and Material ships one, so "one dialect" is only a rule
    // if something counts.
    final RegExp secondDialect = RegExp(r'\bCircleAvatar\b|\bAvatar\(');
    final List<String> offenders = <String>[];
    for (final File f in _dartSources()) {
      final List<String> lines = f.readAsLinesSync();
      for (int i = 0; i < lines.length; i++) {
        final String l = lines[i];
        if (l.trimLeft().startsWith('//') || l.trimLeft().startsWith('*')) {
          continue;
        }
        if (secondDialect.hasMatch(l)) {
          offenders.add('${f.path}:${i + 1}');
        }
      }
    }
    // ignore: avoid_print
    print('second-dialect avatar call sites: ${offenders.length}');
    expect(
      offenders,
      isEmpty,
      reason:
          'a second avatar component is a second opinion on what a person '
          'looks like — different fill, ring, size scale and fallback letter, '
          'so the same identity reads differently per screen. Use '
          'AvatarWidget(url:, radius:, name:) and extend IT if this site '
          'needs something the widget does not do.',
    );
  });
}
