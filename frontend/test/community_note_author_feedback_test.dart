import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/community/widgets/community_note_card.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

/// The author's feedback line on their own check (subjective-logic
/// ticket 10): "people who usually disagree with you back this". The
/// tiers and the (author, rater) arithmetic are pinned in Go; this
/// test pins the surface promise — the line renders when the backend
/// names approving dissenters and is silent otherwise (the backend
/// fills the field for the author alone, so "the author only" holds
/// by construction and needs no widget-side case).
void main() {
  MockHyfaeEngine engineWith({List<String> dissenters = const <String>[]}) {
    return MockHyfaeEngine(
      responses: <String, Map<String, Object?>>{
        'community.list': <String, Object?>{
          'notes': <Object?>[
            <String, Object?>{
              'note': <String, Object?>{
                'postId': 'p1',
                'authorPubkey': 'self-pubkey',
                'content': 'the claim misstates the study',
                'createdAt': 1700000000,
              },
              'tally': 0.9,
              'tier': 'prominent',
              'dissentersApproving': dissenters,
            },
          ],
        },
      },
    );
  }

  Widget harness(MockHyfaeEngine engine) {
    return ProviderScope(
      key: UniqueKey(),
      overrides: [engineProvider.overrideWithValue(engine)],
      child: MaterialApp(
        supportedLocales: AppLocalizations.supportedLocales,
        localizationsDelegates: const <LocalizationsDelegate<dynamic>>[
          AppLocalizations.delegate,
          ...GlobalMaterialLocalizations.delegates,
        ],
        home: const Scaffold(
          body: CommunityNoteCard(
            postId: 'p1',
            postContent: 'a claim that needs checking',
            postAuthorNickname: 'alice',
          ),
        ),
      ),
    );
  }

  Future<void> openDetail(WidgetTester tester, MockHyfaeEngine engine) async {
    await tester.pumpWidget(harness(engine));
    await tester.pumpAndSettle();
    await tester.tap(find.text('the claim misstates the study'));
    await tester.pumpAndSettle();
  }

  testWidgets('the dissenters-approving line renders for the author',
      (WidgetTester tester) async {
    await openDetail(tester, engineWith(dissenters: <String>['kate']));
    expect(
      find.text('One person who usually disagrees with you backs this check'),
      findsOneWidget,
    );
  });

  testWidgets('no dissenters, no line', (WidgetTester tester) async {
    await openDetail(tester, engineWith());
    expect(find.textContaining('usually disagrees with you'), findsNothing);
  });
}
