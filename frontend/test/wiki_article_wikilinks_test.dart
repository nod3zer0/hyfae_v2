import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/wiki/wiki_article_screen.dart';
import 'package:frontend/modules/wiki/wiki_providers.dart';

import 'localized_app_harness.dart';

/// The reading path's wikilink rendering (the forward-links fix):
/// preprocessWikilinks used to run only in the editor preview, so a
/// published article displayed the literal `[[Target]]` brackets and
/// onTapLink never fired. It now runs in _markedContent, and the two
/// href forms route differently: a bare slug link opens the by-d-tag
/// search screen; an id link ([[Title@<hex>]]) resolves wiki.get and
/// opens the named article directly.
void main() {
  final String author = 'a' * 64;
  final String targetId = 'c' * 64;

  Map<String, Map<String, Object?>> responses() =>
      <String, Map<String, Object?>>{
        'comment.list': <String, Object?>{'comments': <Object?>[]},
        'moderation.postLabels': <String, Object?>{
          'trusted': <Object?>[],
          'untrusted': <Object?>[],
        },
        'wiki.backlinks': <String, Object?>{'backlinks': <Object?>[]},
        'wiki.listRevisions': <String, Object?>{
          'revisions': <Object?>[
            <String, Object?>{
              'id': 'rev-1',
              'dTag': 'mycology-101',
              'title': 'Mycology 101',
              'content':
                  'intro text, see [[Mushroom Identification]], '
                  'and the pinned one [[Mushroom Identification@$targetId]].',
              'authorPubkey': author,
              'createdAt': 1770000000,
            },
          ],
        },
        'wiki.byDTag': <String, Object?>{
          'revisions': <Object?>[],
        },
        'wiki.get': <String, Object?>{
          'revision': <String, Object?>{
            'id': targetId,
            'dTag': 'mushroom-identification',
            'title': 'Mushroom Identification',
            'content': 'the target article',
            'authorPubkey': 'b' * 64,
            'createdAt': 1770000001,
          },
        },
      };

  Future<void> pumpArticle(WidgetTester tester) async {
    await pumpLocalizedApp(
      tester,
      WikiArticleScreen(
        article: WikiArticleRef(
          authorPubkey: author,
          dTag: 'mycology-101',
        ),
      ),
      responses: responses(),
    );
    await tester.pumpAndSettle();
  }

  /// Taps the link span starting at the [needle]'s first "Mushroom"
  /// occurrence (or the second with [second]). Markdown paragraphs are
  /// RichText, invisible to find.text(); the span's tap zone is reached
  /// by resolving the caret offset for the link text's start through
  /// the RenderParagraph and tapping 30px into the word.
  Future<void> _tapWikilinkSpan(WidgetTester tester,
      {bool second = false}) async {
    for (final RenderObject r in tester.allRenderObjects) {
      if (r is! RenderParagraph) continue;
      final String plain = r.text.toPlainText();
      final int first = plain.indexOf('Mushroom');
      if (first < 0) continue;
      final int at = second ? plain.indexOf('Mushroom', first + 5) : first;
      if (at < 0) continue;
      final Offset local =
          r.getOffsetForCaret(TextPosition(offset: at), Rect.zero);
      await tester.tapAt(r.localToGlobal(local + const Offset(30, 8)));
      await tester.pumpAndSettle();
      return;
    }
    fail('no RenderParagraph containing a wikilink');
  }

  testWidgets('a published wikilink renders as a link, not literal brackets',
      (WidgetTester tester) async {
    await pumpArticle(tester);

    // The paragraph renders as a RichText whose plain text carries the
    // link labels — and no literal [[ ]] bracket text anywhere.
    final Finder prose = find.byWidgetPredicate((Widget w) =>
        w is RichText &&
        (w.text.toPlainText().contains('Mushroom Identification')));
    expect(prose, findsOneWidget);
    expect(find.textContaining('[['), findsNothing);
  });

  testWidgets('tapping a bare slug wikilink opens the d-tag search screen',
      (WidgetTester tester) async {
    await pumpArticle(tester);

    await _tapWikilinkSpan(tester);
    await tester.pumpAndSettle();

    // The search screen's empty state (wiki.byDTag returned nothing)
    // shows the d-tag as its title.
    expect(find.byType(WikiDTagSearchScreen), findsOneWidget);
    expect(find.text('mushroom-identification'), findsOneWidget);
  });

  testWidgets('tapping an id wikilink resolves wiki.get and opens the article',
      (WidgetTester tester) async {
    await pumpArticle(tester);

    await _tapWikilinkSpan(tester, second: true);
    await tester.pumpAndSettle();

    // Not the search screen — the article screen for the link's named
    // revision, resolved via wiki.get: (author, dTag) read off the
    // revision, the screen's identity pair. (The mock answers every
    // wiki.listRevisions with the same rev-1 row, so the content check
    // is the identity pair, not the body.)
    expect(find.byType(WikiDTagSearchScreen), findsNothing);
    final List<WikiArticleRef> articles = <WikiArticleRef>[
      for (final Element e in find.byType(WikiArticleScreen).evaluate())
        (e.widget as WikiArticleScreen).article,
    ];
    // Only the target is on the navigator (the source was the harness's
    // home screen, not a pushed WikiArticleScreen).
    expect(articles, hasLength(1));
    expect(articles.single.authorPubkey, 'b' * 64);
    expect(articles.single.dTag, 'mushroom-identification');
  });
}
