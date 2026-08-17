import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/shared/utils/wikilink_parser.dart';

void main() {
  group('preprocessWikilinks', () {
    test('rewrites a wikilink into a markdown link with a wiki:// href', () {
      final result = preprocessWikilinks('See [[Bitcoin Mining]] for details.');
      expect(result, 'See [Bitcoin Mining](wiki://bitcoin-mining) for details.');
    });

    test('leaves ordinary markdown links untouched', () {
      const md = 'See [Bitcoin](https://bitcoin.org) for details.';
      expect(preprocessWikilinks(md), md);
    });

    test('handles multiple wikilinks in one string', () {
      final result = preprocessWikilinks('[[A]] and [[B]]');
      expect(result, '[A](wiki://a) and [B](wiki://b)');
    });
  });

  group('wikiLinkArticleId', () {
    test('extracts the article id from a wiki:// href', () {
      expect(wikiLinkArticleId('wiki://bitcoin-mining'), 'bitcoin-mining');
    });

    test('returns null for a non-wiki href', () {
      expect(wikiLinkArticleId('https://example.com'), isNull);
      expect(wikiLinkArticleId(null), isNull);
    });
  });

  group('extractWikilinks', () {
    test('returns distinct targets with original labels, in first-seen order', () {
      final targets = extractWikilinks('[[Bitcoin]] vs [[Ethereum]] vs [[Bitcoin]] again');
      expect(targets, hasLength(2));
      expect(targets[0].dTag, 'bitcoin');
      expect(targets[0].label, 'Bitcoin');
      expect(targets[1].dTag, 'ethereum');
    });

    test('returns an empty list when there are no wikilinks', () {
      expect(extractWikilinks('just plain text'), isEmpty);
    });
  });
}
