import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:visibility_detector/visibility_detector.dart';

import 'package:frontend/modules/feed/feed_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';

import 'localized_app_harness.dart';

const String _authorPubkey =
    'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';

Map<String, Object?> _postRow(String id, String content) {
  return <String, Object?>{
    'note': <String, Object?>{
      'ID': id,
      'Content': content,
      'Author': <String, Object?>{
        'Node': <String, Object?>{
          'Pubkey': _authorPubkey,
          'Name': 'Impression Author',
        },
      },
      'Timestamp': '2026-01-01T00:00:00Z',
    },
    'repostCount': 0,
    'repostedBySelf': false,
    'numRaters': 0,
    'avgQuality': 0,
    'avgAgreement': 0,
  };
}

Future<void> _pumpFeed(
  WidgetTester tester,
  List<EngineRequest> requests,
) async {
  await tester.binding.setSurfaceSize(const Size(400, 2000));
  await pumpLocalizedApp(
    tester,
    FeedScreen(),
    onSend: requests.add,
    responses: <String, Map<String, Object?>>{
      'identity.whoami': <String, Object?>{
        'success': true,
        'pubkey': 'localkey',
        'npub': 'npub1localidentity0000000000000000000000',
      },
      'follow.list': <String, Object?>{
        'success': true,
        'pubkeys': <String>[_authorPubkey],
      },
      'post.feed': <String, Object?>{
        'posts': <Object>[
          _postRow('rated-post', 'the already rated post'),
          _postRow('other-post', 'another fully visible post'),
        ],
      },
      'post.markRead': <String, Object?>{'marked': 2},
    },
  );
  // The gathering affordance keeps a spinner alive, so bounded pumps are
  // required. These also pass the impression reporter's 500ms dwell.
  for (var i = 0; i < 8; i++) {
    await tester.pump(const Duration(milliseconds: 100));
  }
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  testWidgets(
    'fully seen cards report one batched impression without duplicates',
    (WidgetTester tester) async {
      SharedPreferences.setMockInitialValues(<String, Object>{});
      VisibilityDetectorController.instance.updateInterval = Duration.zero;
      addTearDown(() {
        VisibilityDetectorController.instance.updateInterval = const Duration(
          milliseconds: 500,
        );
      });
      final requests = <EngineRequest>[];
      await _pumpFeed(tester, requests);
      expect(find.text('the already rated post'), findsOneWidget);
      expect(find.text('another fully visible post'), findsOneWidget);

      List<EngineRequest> impressions() => requests
          .where(
            (request) =>
                request.module == BackendEndpoints.postModule &&
                request.operation == BackendEndpoints.postMarkRead,
          )
          .toList(growable: false);

      expect(impressions(), hasLength(1));
      expect(
        impressions().single.payload['postIds'],
        unorderedEquals(<String>['rated-post', 'other-post']),
      );

      await tester.pump(const Duration(milliseconds: 600));
      expect(impressions(), hasLength(1));
    },
  );
}
