import 'package:flutter/painting.dart' show TextRange;
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/wiki/wiki_anchors.dart';

const String _content =
    'Fungi are the kingdom of spore-producing organisms. '
    'Mycorrhizal networks connect trees. '
    'The fruiting bodies are what most people notice.';

void main() {
  group('buildAnchor', () {
    test('carries the quote verbatim with ~32-char context window', () {
      final WikiAnchor a = buildAnchor(_content, 54, 65); // 'networks c'
      expect(a.quote, _content.substring(54, 65));
      expect(a.prefix.length, 32);
      expect(a.suffix.length, 32);
      // The triple reassembles into the source contiguously.
      expect(_content.indexOf('${a.prefix}${a.quote}${a.suffix}'), 54 - 32);
    });

    test('clamps the window at the text edges', () {
      final WikiAnchor a = buildAnchor(_content, 0, 5);
      expect(a.prefix, '');
      expect(a.suffix.length, 32);
      final WikiAnchor z = buildAnchor(
        _content,
        _content.length - 3,
        _content.length,
      );
      expect(z.suffix, '');
      expect(z.prefix.length, 32);
    });
  });

  group('findSelectionRange', () {
    test('exact selection matches directly', () {
      final TextRange r = findSelectionRange('kingdom of spore', _content)!;
      expect(_content.substring(r.start, r.end), 'kingdom of spore');
    });

    test('skips == highlight wrappers the renderer hides', () {
      const String marked =
          'Fungi are ==the kingdom== of spore-producing organisms.';
      final TextRange r = findSelectionRange('the kingdom', marked)!;
      // The span covers the visible text the reader selected — the
      // wrappers sit just outside it, so an anchor quote built from
      // this range is exactly the text the renderer shows and the
      // re-anchor ladder matches.
      expect(marked.substring(r.start, r.end), 'the kingdom');
      expect(marked[r.start - 1], '=');
      expect(marked[r.end], '=');
    });

    test('skips emphasis markers', () {
      const String source = 'Some *emphasised* text here.';
      final TextRange r = findSelectionRange('emphasised', source)!;
      expect(source.substring(r.start, r.end), 'emphasised');
      expect(source[r.start - 1], '*');
      expect(source[r.end], '*');
    });

    test('cross-selection whitespace tolerance between paragraphs', () {
      // Selection across paragraph-wrapped Text spans joins with a
      // newline the markdown source also carries — exact match handles it.
      const String twoParas = 'first line\n\nsecond line';
      final TextRange r = findSelectionRange('first line\n\nsecond', twoParas)!;
      expect(r.start, 0);
    });

    test('unmatchable selection returns null (honest failure)', () {
      expect(findSelectionRange('not in the text', _content), isNull);
    });

    test('empty selection returns null', () {
      expect(findSelectionRange('', _content), isNull);
    });
  });

  group('selection round-trip', () {
    test('a built anchor re-anchors against its own revision', () {
      final WikiAnchor a = buildAnchor(_content, 54, 75);
      final List<AnchoredNote> notes = <AnchoredNote>[
        AnchoredNote(
          authorPubkey: 'a' * 64,
          authorNickname: 'alice',
          content: 'needs a source',
          createdAt: DateTime.fromMillisecondsSinceEpoch(0),
          anchor: a,
        ),
      ];
      final List<AnchoredNote> reAnchored = reAnchorNotes(notes, _content);
      expect(reAnchored.single.isStale, isFalse);
      expect(reAnchored.single.range!.start, 54);
    });
  });
}
