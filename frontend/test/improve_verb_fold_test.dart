import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/twitter/post_wiki_context_provider.dart';
import 'package:frontend/modules/twitter/widgets/twitter_post_card.dart';
import 'package:frontend/modules/wiki/models/wiki_block.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';
import 'package:frontend/shared/widgets/compass_rating_sheet.dart';
import 'package:frontend/shared/widgets/content_rating_mixin.dart';
// ignore: depend_on_referenced_packages
import 'package:riverpod/misc.dart' show Override;

import 'localized_app_harness.dart';

/// Post-improve-flow ticket 05 (the verb fold): the post card carries
/// ONE Improve verb that opens the 03 sheet, and the low-rating
/// escapes that used to roll their own wiki branch - the rating
/// nudge's Improve and the compass sheet's attach button - route to
/// the same sheet. The old Add Context surface is deleted, so these
/// assertions are about what the remaining verbs reach.
const String mePubkey = 'mememememe-mememememe-mememememe';

Post _post() => Post(
  id: 'post-1',
  author: Profile(pubkey: 'a' * 64, nickname: 'alice'),
  content: 'the claim under review',
  timestamp: DateTime.fromMillisecondsSinceEpoch(0),
);

Future<void> _pumpHost(WidgetTester tester, Widget host) async {
  tester.view.physicalSize = const Size(900, 2400);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);

  await pumpLocalizedApp(
    tester,
    host,
    appTheme: true,
    responses: <String, Map<String, Object?>>{
      'identity.whoami': <String, Object?>{
        'pubkey': mePubkey,
        'npub': 'npub1mememememe',
      },
    },
    overrides: <Override>[
      postWikiContextProvider(
        'post-1',
      ).overrideWith((_) async => const <WikiBlock>[]),
    ],
  );
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 400));
}

/// Bounded pumps for sheet routes, never pumpAndSettle: a modal's
/// unanswered engine ops spin forever (the harness's lying-spinner
/// rule), and a snackbar's lifetime timer does the same.
Future<void> _settleSheets(WidgetTester tester) async {
  for (int i = 0; i < 10; i++) {
    await tester.pump(const Duration(milliseconds: 120));
  }
}

class _NudgeHost extends ConsumerStatefulWidget {
  const _NudgeHost();

  @override
  ConsumerState<_NudgeHost> createState() => _NudgeHostState();
}

class _NudgeHostState extends ConsumerState<_NudgeHost>
    with ContentRatingMixin<_NudgeHost> {
  @override
  Post get ratingSubject => _post();

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: Center(
        child: FilledButton(
          // The low-quality nudge with no disagreement: exactly one
          // action, the Improve one.
          onPressed: () => showRatingNudges(weight: 0.1, agreement: 1.0),
          child: const Text('rate low'),
        ),
      ),
    );
  }
}

void main() {
  testWidgets('the card offers one Improve verb and no separate Context verb', (
    tester,
  ) async {
    await _pumpHost(
      tester,
      Scaffold(
        body: SingleChildScrollView(child: TwitterPostCard(post: _post())),
      ),
    );

    expect(
      find.text('Improve'),
      findsOneWidget,
      reason: 'the one verb survives the fold',
    );
    expect(
      find.text('Context'),
      findsNothing,
      reason: 'the second verb died with its sheet',
    );
  });

  testWidgets("the card's Improve verb opens the Improve sheet", (
    tester,
  ) async {
    await _pumpHost(
      tester,
      Scaffold(
        body: SingleChildScrollView(child: TwitterPostCard(post: _post())),
      ),
    );

    await tester.tap(find.text('Improve'));
    await _settleSheets(tester);

    expect(find.text('Improve this post'), findsOneWidget);
    expect(
      find.text('the claim under review'),
      findsWidgets,
      reason: 'the sheet previews the post it escalates',
    );
  });

  testWidgets("the low-rating nudge's Improve opens the Improve sheet", (
    tester,
  ) async {
    await _pumpHost(tester, const _NudgeHost());

    await tester.tap(find.text('rate low'));
    await _settleSheets(tester);

    await tester.tap(find.text('Improve'));
    await _settleSheets(tester);

    expect(
      find.text('Improve this post'),
      findsOneWidget,
      reason: 'the nudge routes to the same sheet, not a special branch',
    );
  });

  testWidgets("the rating sheet's escape opens the Improve sheet", (
    tester,
  ) async {
    await _pumpHost(
      tester,
      Builder(
        builder: (BuildContext context) => Scaffold(
          body: Center(
            child: FilledButton(
              onPressed: () => CompassRatingSheet.show(
                context,
                targetId: 'post-1',
                targetNickname: 'alice',
                targetContent: 'the claim under review',
              ),
              child: const Text('open'),
            ),
          ),
        ),
      ),
    );

    await tester.tap(find.text('open'));
    await _settleSheets(tester);

    await tester.tap(find.text('Improve'));
    await _settleSheets(tester);

    expect(find.text('Improve this post'), findsOneWidget);
  });
}
