// The network expertise matrix (ticket 09 finding 7): people down the
// rows, every tag anyone is trusted under across the columns, a /5
// figure per stated cell and NOTHING where nothing was stated. Built
// from NetworkGraphPerson rows directly - the widget has no engine
// read of its own (the networkGraphProvider fetches one op up the
// tree), so the test needs no mock engine.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/profile/network_expertise_matrix.dart';
import 'package:frontend/modules/profile/network_graph_provider.dart';

import 'localized_app_harness.dart';

NetworkGraphPerson _person(
  String name, {
  bool followed = false,
  String friend = '',
  Map<String, double> trustTags = const <String, double>{},
}) {
  return NetworkGraphPerson(
    pubkey: 'a' * 64,
    name: name,
    followed: followed,
    follower: false,
    friend: friend,
    trust: 0,
    trustFound: false,
    trustTags: trustTags,
    agreement: 0,
    agreementFound: false,
  );
}

void main() {
  testWidgets('rows and columns come from the tag union, empty cells absent', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: NetworkExpertiseMatrix(
          people: <NetworkGraphPerson>[
            _person(
              'dee',
              followed: true,
              trustTags: const <String, double>{'foraging': 0.82},
            ),
            _person(
              'fay',
              trustTags: const <String, double>{'cultivation': 0.46},
            ),
          ],
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('person'), findsOneWidget);
    expect(find.text('#cultivation'), findsOneWidget);
    expect(find.text('#foraging'), findsOneWidget);
    expect(find.text('dee'), findsWidgets);
    expect(find.text('fay'), findsWidgets);
    expect(
      find.text('4.1'),
      findsOneWidget,
      reason: 'dee/foraging at 0.82 reads on the /5 scale',
    );
    expect(
      find.text('2.3'),
      findsOneWidget,
      reason: 'fay/cultivation at 0.46 reads on the /5 scale',
    );
    // dee/cultivation and fay/foraging were never stated: each row
    // prints only its ONE cell, so each figure appears exactly once.
    expect(find.text('0.0'), findsNothing);
  });

  testWidgets('no per-tag trust anywhere is one sentence, never zeros', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: NetworkExpertiseMatrix(people: <NetworkGraphPerson>[_person('dee')]),
      ),
    );
    await tester.pumpAndSettle();
    expect(
      find.textContaining('No per-tag trust to chart yet'),
      findsOneWidget,
    );
    expect(find.text('0.0'), findsNothing);
  });

  testWidgets('a zero-stated trust still prints - absent is not zero', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: NetworkExpertiseMatrix(
          people: <NetworkGraphPerson>[
            _person('dee', trustTags: const <String, double>{'foraging': 0}),
          ],
        ),
      ),
    );
    await tester.pumpAndSettle();
    expect(
      find.text('0.0'),
      findsOneWidget,
      reason: 'a STATED zero is evidence, the map vs trust rule, and prints',
    );
  });
}
