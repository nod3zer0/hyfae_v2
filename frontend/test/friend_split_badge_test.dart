import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/twitter/widgets/friend_split_badge.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

/// The friend-split badge (subjective-logic ticket 09). The backend
/// arithmetic — the fusion, the dependence discount, the floors — is
/// pinned in Go; this test pins the SURFACE promises the ticket's UI
/// section makes: all three states render distinguishably, the
/// (self, rater) flavor line renders and pluralizes, and a response
/// without a badge renders nothing rather than an error the reader
/// cannot act on.
void main() {
  Widget harness(MockHyfaeEngine engine, {Locale? locale}) {
    return ProviderScope(
      // A fresh key per harness: re-pumping a same-type ProviderScope
      // would update the element in place, and Riverpod captures a
      // scope's overrides at creation - the second state's engine
      // would silently never be seen and the first state's badge would
      // stick.
      key: UniqueKey(),
      overrides: [engineProvider.overrideWithValue(engine)],
      child: MaterialApp(
        locale: locale,
        supportedLocales: AppLocalizations.supportedLocales,
        localizationsDelegates: const <LocalizationsDelegate<dynamic>>[
          AppLocalizations.delegate,
          ...GlobalMaterialLocalizations.delegates,
        ],
        home: const Scaffold(body: FriendSplitBadge(postId: 'p1')),
      ),
    );
  }

  MockHyfaeEngine engineWith({
    required String state,
    List<String> dissenters = const <String>[],
  }) {
    return MockHyfaeEngine(
      responses: <String, Map<String, Object?>>{
        'rating.followedAgreements': <String, Object?>{
          'agreements': <Object?>[],
          'split': <String, Object?>{
            'state': state,
            'belief': 0.2,
            'disbelief': 0.2,
            'uncertainty': 0.6,
            'dissentersApproving': dissenters,
          },
        },
      },
    );
  }

  testWidgets('split state renders as disagreement, told apart from '
      'consensus and thin', (WidgetTester tester) async {
    await tester.pumpWidget(harness(engineWith(state: 'split')));
    await tester.pumpAndSettle();
    expect(
      find.text('People you follow disagree on this post'),
      findsOneWidget,
    );
    expect(
      find.text('People you follow lean one way on this post'),
      findsNothing,
    );
    expect(find.text('Nobody you follow has rated this yet'), findsNothing);

    await tester.pumpWidget(harness(engineWith(state: 'consensus')));
    await tester.pumpAndSettle();
    expect(
      find.text('People you follow lean one way on this post'),
      findsOneWidget,
    );
    expect(find.text('People you follow disagree on this post'), findsNothing);

    await tester.pumpWidget(harness(engineWith(state: 'thin')));
    await tester.pumpAndSettle();
    expect(find.text('Nobody you follow has rated this yet'), findsOneWidget);
    expect(
      find.text('People you follow lean one way on this post'),
      findsNothing,
    );
  });

  testWidgets('the usual-dissenter flavor line renders and pluralizes', (
    WidgetTester tester,
  ) async {
    await tester.pumpWidget(
      harness(engineWith(state: 'consensus', dissenters: <String>['guy'])),
    );
    await tester.pumpAndSettle();
    expect(
      find.text(
        'One person you follow who usually disagrees with you agrees with you '
        'here',
      ),
      findsOneWidget,
    );

    await tester.pumpWidget(
      harness(
        engineWith(state: 'consensus', dissenters: <String>['guy', 'hera']),
      ),
    );
    await tester.pumpAndSettle();
    expect(
      find.text(
        '2 people you follow who usually disagree with you agree with you here',
      ),
      findsOneWidget,
    );

    // No flavor line without dissenters.
    await tester.pumpWidget(harness(engineWith(state: 'consensus')));
    await tester.pumpAndSettle();
    expect(find.textContaining('usually disagree'), findsNothing);
  });

  testWidgets('a response without a badge renders nothing', (
    WidgetTester tester,
  ) async {
    final MockHyfaeEngine engine = MockHyfaeEngine(
      responses: <String, Map<String, Object?>>{
        'rating.followedAgreements': <String, Object?>{'agreements': <Object?>[]},
      },
    );
    await tester.pumpWidget(harness(engine));
    await tester.pumpAndSettle();
    expect(find.text('People you follow disagree on this post'), findsNothing);
    expect(
      find.text('People you follow lean one way on this post'),
      findsNothing,
    );
    expect(find.text('Nobody you follow has rated this yet'), findsNothing);
  });

  testWidgets('czech: the split line and the flavor line localize, with '
      'the few-plural form', (WidgetTester tester) async {
    await tester.pumpWidget(
      harness(
        engineWith(state: 'split', dissenters: <String>['a', 'b', 'c']),
        locale: const Locale('cs'),
      ),
    );
    await tester.pumpAndSettle();
    expect(
      find.text('Lidé, které sleduješ, se u tohoto příspěvku neshodnou'),
      findsOneWidget,
    );
    expect(
      find.text(
        '3 lidé, které sleduješ a kteří se s tebou obvykle neshodnou, se tu s tebou '
        'shodují',
      ),
      findsOneWidget,
    );
  });
}
