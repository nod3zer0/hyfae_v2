import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/widgets/tag_activity_card.dart';

import 'localized_app_harness.dart';

void main() {
  testWidgets('joined activity card stays with go-to and unsubscribe', (
    tester,
  ) async {
    var followed = false;
    String? opened;
    await pumpLocalizedApp(
      tester,
      StatefulBuilder(
        builder: (context, setState) => Scaffold(
          body: TagActivityCard(
            tag: 'mycology',
            count: 4,
            followed: followed,
            onOpenTag: (tag) => opened = tag,
            onFollow: (_) => setState(() => followed = true),
            onUnfollow: (_) => setState(() => followed = false),
          ),
        ),
      ),
    );

    await tester.tap(find.text('Join'));
    await tester.pump();
    expect(find.text('#mycology'), findsOneWidget);
    expect(find.text('Go to'), findsOneWidget);
    expect(find.text('Unsubscribe'), findsOneWidget);
    expect(find.text('Join'), findsNothing);

    await tester.tap(find.text('Go to'));
    expect(opened, 'mycology');
    await tester.tap(find.text('Unsubscribe'));
    await tester.pump();
    expect(find.text('Join'), findsOneWidget);
    expect(find.text('Go to'), findsNothing);
    expect(find.text('Unsubscribe'), findsNothing);
  });
}
