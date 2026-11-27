// The Objects screen (the objects feature): the census renders
// busiest-first with the subscribed section leading, the subscribe
// toggle writes the object interest through interest.set, a tap
// pushes the object's feed slice, and the blocked section offers the
// undo. The wire assertions pin the interest.set objects payload —
// the tags controller must never see it.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/twitter/objects_screen.dart';
import 'dart:convert';

import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';

import 'localized_app_harness.dart';

Future<AppLocalizations> _pumpObjects(
  WidgetTester tester, {
  void Function(EngineRequest request)? onSend,
}) async {
  final AppLocalizations l10n =
      await AppLocalizations.delegate.load(const Locale('en'));
  await pumpLocalizedApp(
    tester,
    const ObjectsScreen(),
    responses: <String, Map<String, Object?>>{
      'post.trendingObjects': <String, Object?>{
        'objects': <Object?>[
          <String, Object?>{
            'ref': <String, Object?>{'kind': 'url', 'value': 'https://a.example/x'},
            'count': 3,
            'blocked': false,
          },
          <String, Object?>{
            'ref': <String, Object?>{'kind': 'sha256', 'value': 'beef' * 16},
            'count': 1,
            'blocked': false,
          },
          <String, Object?>{
            'ref': <String, Object?>{'kind': 'url', 'value': 'https://spam.example/'},
            'count': 9,
            'blocked': true,
          },
        ],
      },
      'post.blockedObjects': <String, Object?>{
        'objects': <Object?>[
          <String, Object?>{
            'kind': 'url',
            'value': 'https://spam.example/',
            'blockedAt': 1730000000,
          },
        ],
      },
      'retention.interest.get': <String, Object?>{
        'rows': <Object?>[],
      },
    },
    onSend: onSend,
    appTheme: true,
  );
  // The census is a FutureProvider: one pump lands the Future, the
  // settle walks it to data.
  await tester.pumpAndSettle();
  return l10n;
}

void main() {
  testWidgets('census renders busiest-first, blocked struck, blocked undoable', (
    WidgetTester tester,
  ) async {
    final AppLocalizations l10n = await _pumpObjects(tester);

    // The census rows: the blocked URL is struck from the sections
    // but lives in the blocked section with its undo.
    expect(find.text('a.example/x'), findsOneWidget);
    expect(find.text('beef' * 16), findsNothing,
        reason: 'a hash longer than 12 chars renders shortened');
    expect(find.text('beefbeefbe…'), findsOneWidget);
    expect(find.text(l10n.objectHeldPosts(3)), findsOneWidget);
    expect(find.text(l10n.objectHeldPosts(9)), findsNothing,
        reason: 'the blocked row is struck from the census sections');
    expect(find.text(l10n.objectsBlockedSection), findsOneWidget);
    expect(find.text('spam.example'), findsOneWidget,
        reason: 'the blocked section keeps the row visible for its undo');
  });

  testWidgets('the subscribe toggle writes the objects interest set', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> requests = <EngineRequest>[];
    final AppLocalizations l10n = await _pumpObjects(
      tester,
      onSend: requests.add,
    );
    await tester.tap(
      find.widgetWithIcon(IconButton, Icons.bookmark_border).first,
    );
    await tester.pumpAndSettle();
    final EngineRequest set = requests.firstWhere(
      (EngineRequest r) => r.operation == BackendEndpoints.retentionInterestSet,
    );
    final dynamic payload =
        set.payload is String ? jsonDecode(set.payload as String) : set.payload;
    expect(payload.containsKey('tags'), isFalse,
        reason: 'the object controller never clobbers the tag interests');
    expect(payload['objects'], hasLength(1));
    expect(payload['objects'][0]['kind'], 'url');
    expect(payload['objects'][0]['value'], 'https://a.example/x');
    // The labeled effect names what fired — no relay leg, no relay
    // sentence.
    expect(find.text(l10n.objectsSubscribedEffects), findsOneWidget);
  });
}
