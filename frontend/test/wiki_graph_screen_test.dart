import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/wiki/wiki_article_screen.dart';
import 'package:frontend/modules/wiki/wiki_graph_screen.dart';
import 'package:frontend/modules/wiki/wiki_providers.dart';

import 'localized_app_harness.dart';

/// The local graph's fork handling (live-testing audit): a fork KEEPS
/// the target's d-tag, so keying backlink nodes by d-tag alone merged
/// the fork into the center node and its backlink edge became a
/// self-loop. Backlink nodes are keyed "author/dTag" now — the fork
/// renders as its own node, its label never overwrites the center's,
/// and tapping it opens that article directly (a backlink knows its
/// author, unlike an outbound wikilink).
void main() {
  final String author = 'a' * 64;
  final String other = 'b' * 64;

  Map<String, Map<String, Object?>> responses() =>
      <String, Map<String, Object?>>{
        'wiki.listRevisions': <String, Object?>{
          'revisions': <Object?>[
            <String, Object?>{
              'id': 'rev-1',
              'dTag': 'mycology-101',
              'title': 'Mycology 101',
              'content': 'the article, with a [[linked-page]]',
              'authorPubkey': author,
              'createdAt': 1770000000,
            },
          ],
        },
        'wiki.backlinks': <String, Object?>{
          'backlinks': <Object?>[
            <String, Object?>{
              'authorPubkey': other,
              'dTag': 'mycology-101',
              'title': 'A fork under the same d-tag',
              'kind': 'fork',
            },
          ],
        },
      };

  Future<void> pumpGraph(WidgetTester tester) async {
    await pumpLocalizedApp(
      tester,
      WikiGraphScreen(
        article: WikiArticleRef(
          authorPubkey: author,
          dTag: 'mycology-101',
        ),
      ),
      responses: responses(),
    );
    await tester.pumpAndSettle();
  }

  testWidgets('a same-d-tag fork renders as its own node, not a self-loop',
      (WidgetTester tester) async {
    await pumpGraph(tester);

    // The center keeps its own label; the fork's label does not
    // overwrite it (the old dTag-only keying let the fork win).
    expect(find.text('Mycology 101'), findsOneWidget);
    // The fork's title renders as its own node.
    expect(find.text('A fork under the same d-tag'), findsOneWidget);
    // The outbound wikilink renders too.
    expect(find.text('linked-page'), findsOneWidget);
  });

  testWidgets('tapping a backlink node opens that article directly',
      (WidgetTester tester) async {
    await pumpGraph(tester);

    await tester.tap(find.text('A fork under the same d-tag'));
    await tester.pumpAndSettle();

    // WikiArticleScreen for the fork's author/dTag — not the d-tag
    // search screen a link (authorless) node opens.
    expect(find.byType(WikiArticleScreen), findsOneWidget);
  });
}
