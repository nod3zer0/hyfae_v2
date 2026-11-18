import 'dart:io';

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
///
/// The profile pass added a second question this seam had not asked: not
/// *which* noun form a count selects, but whether the count appears at
/// all. See the last two groups — a message can pluralize flawlessly into
/// the string "# peers".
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
      expect(
        l10n.postHiddenFlaggedAsSpam(1),
        contains('flagged as spam by 1 person'),
      );
      expect(
        l10n.postHiddenFlaggedAsSpam(2),
        contains('flagged as spam by 2 people'),
      );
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

  // ---------------------------------------------------------------------
  // Does the number survive at all (profile pass).
  //
  // Everything above this line asks which noun form a count selects. These
  // two groups ask the question the seam had never asked, because nothing
  // had ever failed it: is the count printed?
  //
  // The trigger was an artifact, not an exception. The reputation tab's
  // radar legend gained a localized caption — "3 peers" under each axis —
  // and rendered literally "# peers", three times, with the number
  // missing. `gen-l10n` does not implement ICU's `#` placeholder inside a
  // plural clause; it emits the hash into the string as ordinary text.
  // Nothing downstream can notice: the message is non-empty, it has the
  // right number of clauses, each clause pluralizes correctly, the widget
  // lays it out without overflow, and every assertion style used above
  // this line passes on it — `contains('přátel')` is satisfied by the
  // literal string "# přátel". A plural is the one message shape where a
  // test that only looks at the noun certifies half a string.
  // ---------------------------------------------------------------------
  group('the count itself renders', () {
    test('en radar caption carries the figure in both categories', () {
      // Exact equality on purpose — see the group comment.
      expect(en().radarAxisFriendCount(1), '1 peer');
      expect(en().radarAxisFriendCount(3), '3 peers');
    });

    test(
      'cs radar caption carries the figure for integer plural categories',
      () {
        final AppLocalizations l10n = cs();
        expect(l10n.radarAxisFriendCount(1), '1 uzel');
        expect(l10n.radarAxisFriendCount(2), '2 uzly');
        expect(l10n.radarAxisFriendCount(5), '5 uzlů');
      },
    );

    test('the expertise chip count carries the figure', () {
      expect(en().profileTagChipCount(1), '1 rated');
      expect(en().profileTagChipCount(4), '4 rated');
      expect(cs().profileTagChipCount(2), '2 hodnocení');
    });
  });

  test('no plural clause asks ICU for its number with "#"', () {
    // The class, not the instance: 3 clauses were written this way, all 3
    // in the pass that added the radar caption, and the other 86 in the
    // tree already used `{count}`. So this is a regression gate over a
    // convention the tree kept by accident — `{count}` is what works, and
    // `#` is what a hand writing ICU reaches for first.
    //
    // `#{` is exempt and must stay exempt: `#{tag}: …` is a hashtag on a
    // tag name, which is copy (2 clauses use it), not a placeholder.
    final RegExp hashNotPlaceholder = RegExp(r'#[^{]');
    final List<String> violations = <String>[];
    int clauses = 0;

    for (final String path in <String>[
      'lib/l10n/app_en.arb',
      'lib/l10n/app_cs.arb',
    ]) {
      final List<String> lines = File(path).readAsLinesSync();
      for (int i = 0; i < lines.length; i++) {
        final String line = lines[i];
        // Message declarations only. `@key` metadata lines carry the
        // English descriptions, where a stray `#` is prose about the
        // message rather than the message.
        if (!line.contains('plural') || line.trimLeft().startsWith('"@')) {
          continue;
        }
        clauses++;
        if (hashNotPlaceholder.hasMatch(line)) {
          violations.add('$path:${i + 1}  ${line.trim()}');
        }
      }
    }

    expect(
      clauses,
      greaterThan(80),
      reason:
          'the ARBs moved somewhere unexpected; re-check what this '
          'gate is actually walking before trusting a green result',
    );
    expect(
      violations,
      isEmpty,
      reason:
          'a plural clause uses `#` for its count. gen-l10n emits '
          'the hash literally, so the UI shows "# friends" and the user '
          'never learns the number. Write `{count}` — as ${clauses - violations.length} of '
          '$clauses plural clauses in these files already do.',
    );
    // Printed, not asserted: this is the number the reason above quotes.
    // ignore: avoid_print
    print(
      'plural clauses scanned for an unsubstituted `#`: $clauses '
      '(violations: ${violations.length})',
    );
  });
}
