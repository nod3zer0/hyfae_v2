import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/wiki/wiki_article_screen.dart';
import 'package:frontend/modules/wiki/wiki_diff_screen.dart';
import 'package:frontend/modules/wiki/wiki_providers.dart';

import 'package:shared_preferences/shared_preferences.dart';
import 'localized_app_harness.dart';

void main() {
  setUp(() {
    SharedPreferences.setMockInitialValues(<String, Object>{});
  });

  final String author = 'a' * 64;
  final String rivalAuthor = 'b' * 64;
  final WikiArticleRef article = WikiArticleRef(
    authorPubkey: author,
    dTag: 'mycology-101',
  );

  Map<String, Object?> revision(
    String id, {
    required String authorPubkey,
    required String content,
    required int createdAt,
  }) => <String, Object?>{
    'id': id,
    'dTag': article.dTag,
    'title': 'Mycology 101',
    'content': content,
    'authorPubkey': authorPubkey,
    'createdAt': createdAt,
  };

  Map<String, Map<String, Object?>> responses({bool withRival = true}) {
    final Map<String, Object?> current = revision(
      'rev-current',
      authorPubkey: author,
      content: 'The current account.',
      createdAt: 1770000100,
    );
    final Map<String, Object?> rival = revision(
      'rev-rival',
      authorPubkey: rivalAuthor,
      content: 'The rival account.',
      createdAt: 1770000000,
    );
    return <String, Map<String, Object?>>{
      'comment.list': <String, Object?>{'comments': <Object?>[]},
      'moderation.postLabels': <String, Object?>{
        'trusted': <Object?>[],
        'untrusted': <Object?>[],
      },
      'wiki.backlinks': <String, Object?>{'backlinks': <Object?>[]},
      'wiki.listRevisions': <String, Object?>{
        'revisions': <Object?>[rival, current],
      },
      'wiki.resolveCurrent': <String, Object?>{
        'revision': current,
        'basis': 'contested',
        if (withRival) 'contestedWith': rival,
      },
    };
  }

  Future<void> pumpArticle(WidgetTester tester, {bool withRival = true}) async {
    await pumpLocalizedApp(
      tester,
      WikiArticleScreen(article: article),
      responses: responses(withRival: withRival),
    );
    await tester.pumpAndSettle();
  }

  testWidgets('a contested resolution links to a diff against its rival', (
    WidgetTester tester,
  ) async {
    await pumpArticle(tester);

    expect(
      find.text('Sources you trust disagree between these two revisions'),
      findsOneWidget,
    );

    await tester.tap(find.text('Compare revisions'));
    await tester.pumpAndSettle();

    final WikiDiffScreen diff = tester.widget(find.byType(WikiDiffScreen));
    expect(diff.primaryContent, 'The current account.');
    expect(diff.primaryLabel, contains('(current)'));
    expect(diff.alternateContent, 'The rival account.');
    expect(diff.alternateLabel, 'bbbbbbbb');
  });

  testWidgets('a contested resolution without a rival stays informative', (
    WidgetTester tester,
  ) async {
    await pumpArticle(tester, withRival: false);

    expect(
      find.text('Sources you trust disagree between these two revisions'),
      findsOneWidget,
    );
    expect(find.text('Compare revisions'), findsNothing);
    expect(find.byType(WikiDiffScreen), findsNothing);
  });
}
