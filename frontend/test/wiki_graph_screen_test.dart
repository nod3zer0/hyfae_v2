import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/wiki/wiki_article_screen.dart';
import 'package:frontend/modules/wiki/wiki_graph_screen.dart';
import 'package:frontend/modules/wiki/wiki_providers.dart';
import 'package:frontend/modules/wiki/wiki_revision_screen.dart';

import 'package:shared_preferences/shared_preferences.dart';
import 'localized_app_harness.dart';

/// The local graph's fork handling (live-testing audit): a fork KEEPS
/// the target's d-tag, so keying backlink nodes by d-tag alone merged
/// the fork into the center node and its backlink edge became a
/// self-loop. Backlink nodes are keyed "author/dTag" now — the fork
/// renders as its own node, its label never overwrites the center's,
/// and tapping it opens that article directly (a backlink knows its
/// author, unlike an outbound wikilink).
void main() {
  setUp(() {
    SharedPreferences.setMockInitialValues(<String, Object>{});
  });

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
        article: WikiArticleRef(authorPubkey: author, dTag: 'mycology-101'),
      ),
      responses: responses(),
    );
    await tester.pumpAndSettle();
  }

  testWidgets('a same-d-tag fork renders as its own node, not a self-loop', (
    WidgetTester tester,
  ) async {
    await pumpGraph(tester);

    // The center keeps its own label; the fork's label does not
    // overwrite it (the old dTag-only keying let the fork win).
    expect(find.text('Mycology 101'), findsOneWidget);
    // The fork's title renders as its own node.
    expect(find.text('A fork under the same d-tag'), findsOneWidget);
    // The outbound wikilink renders too.
    expect(find.text('linked-page'), findsOneWidget);
  });

  testWidgets('tapping a backlink node opens that article directly', (
    WidgetTester tester,
  ) async {
    await pumpGraph(tester);

    await tester.tap(find.text('A fork under the same d-tag'));
    await tester.pumpAndSettle();

    // WikiArticleScreen for the fork's author/dTag — not the d-tag
    // search screen a link (authorless) node opens.
    expect(find.byType(WikiArticleScreen), findsOneWidget);
  });

  testWidgets('the DAG continuation button fetches and appends the next page', (
    WidgetTester tester,
  ) async {
    final article = WikiArticleRef(authorPubkey: author, dTag: 'mycology-101');
    Map<String, Object?> dagNode(String id, {int createdAt = 1770000000}) =>
        <String, Object?>{
          'revision': <String, Object?>{
            'id': id,
            'dTag': 'mycology-101',
            'title': id,
            'content': id,
            'authorPubkey': author,
            'createdAt': createdAt,
          },
          'wotScore': 0,
          'endorseCount': 0,
          'debunkCount': 0,
        };
    final offsets = <int>[];
    final pagedResponses = <String, Map<String, Object?>>{
      'wiki.listRevisions': responses()['wiki.listRevisions']!,
      'wiki.dag': <String, Object?>{
        'nodes': <Object?>[dagNode('rev-new')],
        'edges': <Object?>[],
        'resolutions': <Object?>[],
        'revisionCount': 1,
        'forkCount': 0,
        'hasMoreRevisions': true,
      },
    };
    await pumpLocalizedApp(
      tester,
      WikiRevisionScreen(article: article),
      responses: pagedResponses,
      onSend: (request) {
        if (request.operation != 'dag') return;
        final offset = request.payload['revisionOffset'] as int? ?? 0;
        offsets.add(offset);
        if (offset == 1) {
          pagedResponses['wiki.dag'] = <String, Object?>{
            'nodes': <Object?>[dagNode('rev-old', createdAt: 1769999999)],
            'edges': <Object?>[
              <String, Object?>{
                'from': 'rev-old',
                'to': 'rev-new',
                'kind': 'revision',
              },
            ],
            'resolutions': <Object?>[],
            'revisionCount': 1,
            'forkCount': 0,
            'hasMoreRevisions': false,
          };
        }
      },
    );
    await tester.pumpAndSettle();

    expect(find.text('Load more'), findsOneWidget);
    await tester.tap(find.text('Load more'));
    await tester.pumpAndSettle();

    expect(offsets, <int>[0, 1]);
    expect(find.text('Load more'), findsNothing);
    expect(find.text('2 revisions for mycology-101'), findsOneWidget);
  });
}
