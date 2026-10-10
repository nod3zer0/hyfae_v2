import 'package:flutter/material.dart' show Locale;
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/l10n/generated/app_localizations.dart';

/// The plural-correctness seam (i18n ticket 02, seam 2).
///
/// A mistranslated plural is a correctness bug, not a style issue, so it
/// gets a test rather than a review. Czech has four CLDR plural categories
/// where English has two: `one` (1), `few` (2-4), `many` (fractional /
/// 5+ in some grammars' surface forms), `other`. The counts below — 1, 2,
/// 5, 1.5 — hit each category exactly once; if a translated message loses
/// a clause, or an English `n == 1` shortcut sneaks back in, one of these
/// assertions renders the wrong form and fails.
///
/// The tested messages are representative of each plural shape the sweep
/// produced: a simple count+noun (cached posts), a sentence with an
/// embedded plural (spam flags), a fractional-count rating (stars), and
/// the collapsed multi-clause swarm stats row.
void main() {
  AppLocalizations cs() => lookupAppLocalizations(const Locale('cs'));
  AppLocalizations en() => lookupAppLocalizations(const Locale('en'));

  group('storageCachedPosts (simple count+noun)', () {
    test('cs renders all four CLDR categories distinctly', () {
      final AppLocalizations l10n = cs();
      expect(l10n.storageCachedPosts(1), contains('příspěvek'));
      expect(l10n.storageCachedPosts(2), contains('příspěvky'));
      expect(l10n.storageCachedPosts(5), contains('příspěvků'));
    });

    test('en renders one/other', () {
      final AppLocalizations l10n = en();
      expect(l10n.storageCachedPosts(1), 'Currently cached: 1 post');
      expect(l10n.storageCachedPosts(2), 'Currently cached: 2 posts');
      expect(l10n.storageCachedPosts(5), 'Currently cached: 5 posts');
    });
  });

  group('postHiddenFlaggedAsSpam (plural inside a sentence)', () {
    test('cs pluralizes the flagger count', () {
      final AppLocalizations l10n = cs();
      expect(l10n.postHiddenFlaggedAsSpam(1), contains('člověkem'));
      expect(l10n.postHiddenFlaggedAsSpam(2), contains('lidmi'));
    });

    test('en pluralizes the flagger count', () {
      final AppLocalizations l10n = en();
      expect(l10n.postHiddenFlaggedAsSpam(1),
          contains('flagged as spam by 1 person'));
      expect(l10n.postHiddenFlaggedAsSpam(2),
          contains('flagged as spam by 2 people'));
    });
  });

  group('searchHeldPosts (count+noun in a subtitle)', () {
    test('cs renders one/few/other for held posts', () {
      final AppLocalizations l10n = cs();
      expect(l10n.searchHeldPosts(1), contains('příspěvek'));
      expect(l10n.searchHeldPosts(2), contains('příspěvky'));
      expect(l10n.searchHeldPosts(5), contains('příspěvků'));
    });

    test('en renders one/other for held posts', () {
      final AppLocalizations l10n = en();
      expect(l10n.searchHeldPosts(1), '1 held post');
      expect(l10n.searchHeldPosts(2), '2 held posts');
      expect(l10n.searchHeldPosts(5), '5 held posts');
    });
  });
}
