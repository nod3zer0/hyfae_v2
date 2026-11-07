import "package:flutter/rendering.dart" show TextRange;
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/shared/utils/wikilink_parser.dart';

void main() {
  group('preprocessWikilinks', () {
    test('rewrites a wikilink into a markdown link with a wiki:// href', () {
      final result = preprocessWikilinks('See [[Bitcoin Mining]] for details.');
      expect(
        result,
        'See [Bitcoin Mining](wiki://bitcoin-mining) for details.',
      );
    });

    test('leaves ordinary markdown links untouched', () {
      const md = 'See [Bitcoin](https://bitcoin.org) for details.';
      expect(preprocessWikilinks(md), md);
    });

    test('handles multiple wikilinks in one string', () {
      final result = preprocessWikilinks('[[A]] and [[B]]');
      expect(result, '[A](wiki://a) and [B](wiki://b)');
    });

    test('rewrites an id wikilink into the wiki://id/ href form', () {
      final id = 'a' * 64;
      final result = preprocessWikilinks('See [[Bitcoin@$id]] here.');
      expect(result, 'See [Bitcoin](wiki://id/$id?dTag=bitcoin) here.');
    });

    test('trims whitespace around the id separator', () {
      final id = 'b' * 64;
      final result = preprocessWikilinks('[[Bitcoin @ $id]]');
      expect(result, '[Bitcoin](wiki://id/$id?dTag=bitcoin)');
    });

    test('accepts only a full 64-hex event id', () {
      final id = 'e' * 64;
      final target = parseWikilinkBody('Title@$id');
      expect(target.label, 'Title');
      expect(target.targetId, id);

      for (final String candidate in <String>[
        'a' * 16,
        'a' * 65,
        '${'a' * 63}g',
      ]) {
        final parts = parseWikilinkBody('Title@$candidate');
        expect(parts.label, 'Title@$candidate');
        expect(parts.targetId, isNull);
      }
    });

    test('a label containing @ without a hex tail stays a bare link', () {
      // An email address in a title must not parse as an id link.
      final result = preprocessWikilinks('[[Contact admin@example.com]]');
      expect(
        result,
        '[Contact admin@example.com](wiki://contact-admin-example-com)',
      );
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

    test('returns null for the id form (wikiLinkTargetId owns that)', () {
      expect(wikiLinkArticleId('wiki://id/${'a' * 64}'), isNull);
    });
  });

  group('wikiLinkTargetId', () {
    test('extracts the revision id from a wiki://id/ href', () {
      final id = 'c' * 64;
      expect(wikiLinkTargetId('wiki://id/$id'), id);
      expect(wikiLinkTargetId('wiki://id/$id?dTag=bitcoin'), id);
      expect(wikiLinkFallbackDTag('wiki://id/$id?dTag=bitcoin'), 'bitcoin');
    });

    test('returns null for slug and non-wiki hrefs and empty ids', () {
      expect(wikiLinkTargetId('wiki://bitcoin-mining'), isNull);
      expect(wikiLinkTargetId('https://example.com'), isNull);
      expect(wikiLinkTargetId('wiki://id/'), isNull);
      expect(wikiLinkTargetId(null), isNull);
    });
  });

  group('extractWikilinks', () {
    test(
      'returns distinct targets with original labels, in first-seen order',
      () {
        final targets = extractWikilinks(
          '[[Bitcoin]] vs [[Ethereum]] vs [[Bitcoin]] again',
        );
        expect(targets, hasLength(2));
        expect(targets[0].dTag, 'bitcoin');
        expect(targets[0].label, 'Bitcoin');
        expect(targets[1].dTag, 'ethereum');
      },
    );

    test('returns an empty list when there are no wikilinks', () {
      expect(extractWikilinks('just plain text'), isEmpty);
    });

    test('carries the id form\'s revision id through', () {
      final id = 'd' * 64;
      final targets = extractWikilinks('[[Bitcoin@$id]] and [[Bitcoin]]');
      // Same d-tag: first-seen wins, so the id form's target survives.
      expect(targets, hasLength(1));
      expect(targets[0].targetId, id);
      expect(targets[0].label, 'Bitcoin');
    });
  });

  group('activeWikilinkAt', () {
    test('finds the open span containing the caret at end of text', () {
      final span = activeWikilinkAt('see [[Bit', 9);
      expect(span, isNotNull);
      expect(span!.span, const TextRange(start: 4, end: 9));
      expect(span.query, 'Bit');
    });

    test('finds a span mid-text while still typing', () {
      final span = activeWikilinkAt('see [[Bit]] and more', 9);
      expect(span, isNotNull);
      expect(span!.query, 'Bit');
    });

    test('returns null when the caret is outside any span', () {
      expect(activeWikilinkAt('plain text', 5), isNull);
      expect(activeWikilinkAt('see [[Bit]] tail', 15), isNull);
    });

    test('an id tail in the span is committed text, not query', () {
      final String id = 'a' * 64;
      final span = activeWikilinkAt('see [[Title@$id', 8);
      expect(span, isNotNull);
      expect(span!.query, 'Title');
    });

    test('the span covers the brackets for replacement', () {
      final span = activeWikilinkAt('a [[X]] b', 5);
      expect(span!.span, const TextRange(start: 2, end: 7));
    });
  });
}
