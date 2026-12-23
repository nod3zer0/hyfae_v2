// The composer's intent compass: with a mention set, the compass is an
// evaluation of the mentioned post (the thread screen's reply rule,
// applied to the composer's own target) — the submit must send
// rating.rate for the mentioned id. Without a mention, the compass
// control is absent entirely (there is nothing for it to rate; the old
// shape rendered a control whose state the submit discarded).
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/modules/feed/compose_screen.dart';
import 'package:frontend/shared/widgets/compass_grid.dart';

import 'localized_app_harness.dart';

const _mentionedPubkey =
    'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';

void main() {
  testWidgets('a mention with the compass set rates the mentioned post '
      'on submit', (WidgetTester tester) async {
    tester.view.physicalSize = const Size(1200, 2000);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    SharedPreferences.setMockInitialValues(<String, Object>{});
    final List<EngineRequest> sent = <EngineRequest>[];

    await pumpLocalizedApp(
      tester,
      const ComposeScreen(),
      responses: const <String, Map<String, Object?>>{
        'post.suggestTags': <String, Object?>{'suggestions': <Object>[]},
      },
      onSend: (EngineRequest request) => sent.add(request),
    );
    await tester.pumpAndSettle();

    // Without a mention the compass toggle is absent — the control only
    // exists when there is a mention for it to rate.
    expect(find.text('Add intent'), findsNothing);

    // Open the mention row, enter a post id.
    await tester.tap(find.text('Mention a post'));
    await tester.pumpAndSettle();
    final mentionField = find.byWidgetPredicate(
      (widget) =>
          widget is TextField &&
          widget.decoration?.hintText == 'paste the post ID to mention…',
    );
    await tester.enterText(mentionField, 'mentioned-post-id');
    await tester.pumpAndSettle();

    // Now the compass toggle exists; open it.
    expect(find.text('Add intent'), findsOneWidget);
    await tester.tap(find.text('Add intent'));
    await tester.pumpAndSettle();

    // Set the compass off-center so the rating is non-neutral. A tap,
    // not a drag: the composer is a vertical scrollable and a drag
    // gesture gets claimed by the scroll — the compass's own onTapDown
    // handler takes the position and moves the marker just the same.
    await tester.ensureVisible(find.byType(CompassGrid));
    await tester.pumpAndSettle();
    final Offset center = tester.getCenter(find.byType(CompassGrid));
    await tester.tapAt(center + const Offset(50, -50));
    await tester.pumpAndSettle();

    // ADR 0029: untagged submits are answered by the composer itself,
    // so this test tags before it can reach the wire.
    await composerAddTag(tester, 'intent');
    // Submit (scrolled into view first: the compass opened above
    // pushed the submit row below the fold).
    await tester.enterText(find.byType(TextField).first, 'a post with intent');
    await tester.pumpAndSettle();
    await tester.ensureVisible(find.text('Sprout'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Sprout'));
    await tester.pumpAndSettle(const Duration(seconds: 1));

    // The rating rode the submit: rating.rate for the mentioned id,
    // with the compass's (x, y) mapped onto agreement/quality.
    final EngineRequest rate = sent.firstWhere(
      (EngineRequest r) => r.module == 'rating' && r.operation == 'rate',
      orElse: () => fail('no rating.rate was sent on submit'),
    );
    expect(rate.payload['postId'], 'mentioned-post-id');
    expect(rate.payload['agreement'], greaterThan(0));
    expect(rate.payload['quality'], greaterThan(0.5));
  });

  testWidgets('a selected person is sent with the post', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1200, 2000);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    SharedPreferences.setMockInitialValues(<String, Object>{});
    final sent = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const ComposeScreen(),
      responses: <String, Map<String, Object?>>{
        'post.suggestTags': <String, Object?>{'suggestions': <Object>[]},
        'follow.list': <String, Object?>{'pubkeys': <String>[]},
        'search.query': <String, Object?>{
          'people': <Object>[
            <String, Object?>{
              'pubkey': _mentionedPubkey,
              'name': 'Alice',
              'avatarUrl': '',
            },
          ],
          'posts': <Object>[],
          'tags': <Object>[],
          'articles': <Object>[],
        },
      },
      onSend: sent.add,
    );
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Mention someone'));
    await tester.pumpAndSettle();
    await tester.enterText(
      find.byKey(const ValueKey<String>('person-mention-search')),
      'Alice',
    );
    await tester.pump(const Duration(milliseconds: 350));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(ListTile, 'Alice'));
    await tester.pumpAndSettle();

    await tester.enterText(find.byType(TextField).first, 'A useful reply');
    await composerAddTag(tester, 'intent');
    await tester.ensureVisible(find.text('Sprout'));
    await tester.tap(find.text('Sprout'));
    await tester.pumpAndSettle(const Duration(seconds: 1));

    final create = sent.firstWhere(
      (request) => request.module == 'post' && request.operation == 'create',
      orElse: () => fail('post.create was not sent'),
    );
    expect(create.payload['mentionPubkeys'], <String>[_mentionedPubkey]);
    expect(create.payload['content'], 'A useful reply');
  });

  testWidgets('without a mention there is no compass to set', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1200, 2000);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    SharedPreferences.setMockInitialValues(<String, Object>{});
    await pumpLocalizedApp(
      tester,
      const ComposeScreen(),
      responses: const <String, Map<String, Object?>>{
        'post.suggestTags': <String, Object?>{'suggestions': <Object>[]},
      },
    );
    await tester.pumpAndSettle();

    // The mention row is closed; the compass toggle must not render.
    expect(find.text('Add intent'), findsNothing);
    expect(find.byType(CompassGrid), findsNothing);
  });
}
