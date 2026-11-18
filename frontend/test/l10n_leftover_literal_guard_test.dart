import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

/// The leftover-literal guard (i18n ticket 02, seam 1).
///
/// The full string sweep is "done" only when this test passes: no raw
/// user-facing string literal may appear in `lib/` outside the allowlist
/// below. Without it the sweep silently rots — a new screen can always add
/// one more hardcoded `Text('Save')`, and nothing would notice.
///
/// What counts as user-facing here, and why the patterns are shaped the way
/// they are:
///
/// * `Text('...')` whose literal starts with a letter — a `Text('#$tag')`
///   chip starts with `#`, a `Text('$_error')` passthrough starts with the
///   interpolation, and both are *data*, deliberately not translated (the
///   ticket's "Deliberately not translated" section: translating a tag name
///   breaks the tag).
/// * The named-argument sites Flutter renders directly: `hintText`,
///   `labelText`, `tooltip`, `semanticLabel`, `label`, `title`,
///   `subtitle` with a literal value.
/// * `Text('...')` — the literal ellipsis is itself copy.
///
/// The allowlist is for genuinely non-translatable things only (protocol
/// identifiers, version strings, unit glyphs). Anything added here should
/// carry a reason, because this list is exactly the set of strings that will
/// never be localized.
void main() {
  test('no raw user-facing string literals left in lib/', () {
    final List<String> allowlist = <String>[
      // Version string — rendered verbatim, not translated.
      "lib/modules/settings/settings_screen.dart: 'v0.2.0-alpha'",
      // Example relay URL hint — a URL is data; localizing it would point
      // at a host that does not exist in that locale's convention.
      "lib/modules/settings/node_status_screen.dart: 'wss://relay.example.com'",
      // The app's own name is a brand identifier, shown identically in
      // every language (MaterialApp.title and the menu sheet header).
      "lib/app.dart: 'hyfae'",
      "lib/shared/widgets/menu_sheet.dart: 'hyfae'",
      // Protocol field names in the raw-event debug screen — these are
      // the JSON payload's own keys, translated nowhere.
      "lib/modules/twitter/post_debug_screen.dart: 'sha256'",
      "lib/modules/twitter/post_debug_screen.dart: 'cid'",
      "lib/modules/twitter/post_debug_screen.dart: 'mime'",
      "lib/modules/twitter/post_debug_screen.dart: 'url'",
      // Markdown heading glyphs on the editor toolbar; the tooltip (what
      // screen readers and long-press reveal) is localized instead.
      "lib/modules/wiki/wiki_edit_screen.dart: 'H1'",
      "lib/modules/wiki/wiki_edit_screen.dart: 'H2'",
      "lib/modules/wiki/wiki_edit_screen.dart: 'H3'",
      // Compact duration abbreviations are unit glyphs ('5m', '3h'), not
      // sentences; the localized relative rendering is RelativeTimestamp.
    ];

    // ' or " quoting both count; a leading letter is what makes a literal
    // copy rather than data (tags start with #, passthroughs with $, unit
    // glyphs with a digit).
    final List<RegExp> patterns = <RegExp>[
      RegExp(r"""Text\(\s*['"][A-Za-z]"""),
      RegExp(r"""Text\(\s*['"]\.\.\.['"]"""),
      RegExp(
        r"""(hintText|labelText|tooltip|semanticLabel|label)\s*:\s*['"][A-Za-z]""",
      ),
      RegExp(r"""(title|subtitle)\s*:\s*['"][A-Za-z]"""),
    ];

    final List<String> violations = <String>[];
    final Directory libDir = Directory('lib');
    for (final FileSystemEntity entity in libDir.listSync(recursive: true)) {
      if (entity is! File || !entity.path.endsWith('.dart')) continue;
      // Generated code is regenerated from the ARB files; it is not
      // hand-written and never part of the sweep.
      if (entity.path.startsWith('lib/l10n/generated')) continue;
      final String source = entity.readAsStringSync();
      for (final RegExp pattern in patterns) {
        for (final RegExpMatch match in pattern.allMatches(source)) {
          final int line = source.substring(0, match.start).split('\n').length;
          final String contextLine = source
              .split('\n')[line - 1]
              .trim()
              .replaceAll("'", '"');
          final String location = '${entity.path}:$line: $contextLine';
          // The allowlist entries are quoted with single quotes (as the
          // source reads); contextLine above had its quotes normalized to
          // double, so normalize the needle the same way before matching.
          if (!allowlist.any(
            (String entry) =>
                location.contains(entry.split(': ')[1].replaceAll("'", '"')),
          )) {
            violations.add(location);
          }
        }
      }
    }
    violations.sort();

    expect(
      violations,
      isEmpty,
      reason:
          'Raw user-facing string literals remain in lib/ (or the allowlist '
          'matcher needs fixing). Each entry below must either be extracted '
          'into AppLocalizations or, if genuinely non-translatable, be added '
          'to the allowlist with a reason:\n${violations.join('\n')}',
    );
  });
}
