import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/shared/utils/wiki_diff.dart';

void main() {
  group('computeWikiDiffHunks', () {
    test('identical texts produce a single same hunk', () {
      const text = 'line one\nline two\nline three';
      final hunks = computeWikiDiffHunks(text, text);
      expect(hunks, hasLength(1));
      expect(hunks.single.kind, WikiDiffHunkKind.same);
      expect(hunks.single.mineLines, ['line one', 'line two', 'line three']);
    });

    test('a changed line produces a changed hunk with both sides', () {
      const mine = 'intro\nBitcoin is a currency.\noutro';
      const theirs = 'intro\nBitcoin is a decentralized currency.\noutro';
      final hunks = computeWikiDiffHunks(mine, theirs);

      final changed = hunks
          .where((h) => h.kind == WikiDiffHunkKind.changed)
          .toList();
      expect(changed, hasLength(1));
      expect(changed.single.mineLines, ['Bitcoin is a currency.']);
      expect(changed.single.theirsLines, [
        'Bitcoin is a decentralized currency.',
      ]);

      // surrounding unchanged lines are preserved as same-hunks
      final same = hunks.where((h) => h.kind == WikiDiffHunkKind.same).toList();
      expect(same.expand((h) => h.mineLines), containsAll(['intro', 'outro']));
    });

    test('an added line produces an added hunk with only theirsLines', () {
      const mine = 'a\nc';
      const theirs = 'a\nb\nc';
      final hunks = computeWikiDiffHunks(mine, theirs);

      final added = hunks
          .where((h) => h.kind == WikiDiffHunkKind.added)
          .toList();
      expect(added, hasLength(1));
      expect(added.single.mineLines, isEmpty);
      expect(added.single.theirsLines, ['b']);
    });

    test('a removed line produces a removed hunk with only mineLines', () {
      const mine = 'a\nb\nc';
      const theirs = 'a\nc';
      final hunks = computeWikiDiffHunks(mine, theirs);

      final removed = hunks
          .where((h) => h.kind == WikiDiffHunkKind.removed)
          .toList();
      expect(removed, hasLength(1));
      expect(removed.single.mineLines, ['b']);
      expect(removed.single.theirsLines, isEmpty);
    });

    test('empty vs non-empty text is a single added hunk', () {
      final hunks = computeWikiDiffHunks('', 'brand new content');
      expect(hunks, hasLength(1));
      expect(hunks.single.kind, WikiDiffHunkKind.added);
      expect(hunks.single.theirsLines, ['brand new content']);
    });

    test('preserves blank lines within otherwise-equal text', () {
      const text = 'a\n\nb';
      final hunks = computeWikiDiffHunks(text, text);
      expect(hunks.single.mineLines, ['a', '', 'b']);
    });
  });
}
