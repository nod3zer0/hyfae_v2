import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/circles/circle_detail_screen.dart';
import 'package:frontend/modules/circles/circle_models.dart';
import 'package:frontend/modules/circles/circles_home_view.dart';
import 'package:frontend/modules/feed/compose_screen.dart';
import 'package:frontend/modules/feed/widgets/tag_subscriptions_sheet.dart';
import 'package:frontend/modules/notifications/notification_center_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

import 'localized_app_harness.dart';

const selfKey =
    'a4311d4f4a2f1c9e8b7d6c5a4e3f2d1c0b9a8f7e6d5c4b3a2918f7e6d5c4b3a2';

Map<String, Object?> circleInfo() => {
  'circleId': 'circle-1',
  'name': 'Board friends',
  'publicMailbox': true,
  'outboundSharing': 'circles',
  'founder': selfKey,
  'members': [
    {'pubkey': selfKey, 'role': 'manager', 'addedSeq': 1},
  ],
  'membershipEpoch': 1,
  'keyEpoch': 1,
};

Map<String, Object?> circlePost(
  String id,
  String body, {
  String parentId = '',
}) => {
  'id': id,
  'groupId': 'circle-1',
  'author': selfKey,
  'body': body,
  'createdAt': 1700000000,
  'eventId': id,
  'keyEpoch': 1,
  'parentId': parentId,
  'tags': <Object>[],
  'media': <Object>[],
};

Map<String, Map<String, Object?>> baseResponses() => {
  'circle.list': {
    'circles': [circleInfo()],
  },
  'circle.feed': {
    'posts': [
      circlePost('root', 'Shared encrypted root'),
      circlePost('reply', 'Shared encrypted reply', parentId: 'root'),
    ],
  },
  'sync.list': {'records': <Object>[], 'conflicts': <Object>[]},
  'identity.whoami': {'pubkey': selfKey, 'npub': 'npub1self'},
};

void main() {
  setUp(() => SharedPreferences.setMockInitialValues(<String, Object>{}));

  testWidgets('Circles overview opens shared conversation and clears unread', (
    tester,
  ) async {
    final l10n = await AppLocalizations.delegate.load(const Locale('en'));
    await pumpLocalizedApp(
      tester,
      const CirclesHomeView(),
      responses: baseResponses(),
    );
    await tester.pumpAndSettle();
    expect(find.text(l10n.circlesUnreadCount(2)), findsOneWidget);

    await tester.tap(find.text('Board friends'));
    await tester.pumpAndSettle();
    expect(find.text('Shared encrypted root'), findsOneWidget);
    await tester.tap(find.text(l10n.circlesBackToAll));
    await tester.pumpAndSettle();
    expect(find.text(l10n.circlesUnreadCount(2)), findsNothing);
  });

  testWidgets('composer explains the public audience', (tester) async {
    final l10n = await AppLocalizations.delegate.load(const Locale('en'));
    await pumpLocalizedApp(
      tester,
      const ComposeScreen(),
      responses: baseResponses(),
    );
    await tester.pumpAndSettle();
    expect(find.text(l10n.circlesAudiencePublicHint), findsOneWidget);
  });

  testWidgets('composer explains a members-only circle audience', (
    tester,
  ) async {
    final l10n = await AppLocalizations.delegate.load(const Locale('en'));
    await pumpLocalizedApp(
      tester,
      const ComposeScreen(
        initialCircleId: 'circle-1',
        initialCircleName: 'Board friends',
      ),
      responses: baseResponses(),
    );
    await tester.pumpAndSettle();
    expect(find.text(l10n.circlesAudiencePrivateHint), findsOneWidget);
  });

  testWidgets(
    'unified composer publishes encrypted circle original and translation',
    (tester) async {
      final requests = <EngineRequest>[];
      await pumpLocalizedApp(
        tester,
        const ComposeScreen(
          initialCircleId: 'circle-1',
          initialCircleName: 'Board friends',
        ),
        responses: {
          ...baseResponses(),
          'circle.post': {'post': circlePost('new', 'Circle original')},
        },
        onSend: requests.add,
      );
      await tester.pumpAndSettle();
      await tester.enterText(find.byType(TextField).first, 'Circle original');
      await tester.pumpAndSettle();
      await composerAddTag(tester, 'gardening');
      await tester.tap(find.text('add translation'));
      await tester.pumpAndSettle();
      await tester.enterText(find.byType(TextField).first, 'Kroužek originál');
      await tester.ensureVisible(find.text('Sprout'));
      await tester.tap(find.text('Sprout'));
      await tester.pump(const Duration(seconds: 1));
      await tester.pump();

      final post = requests.singleWhere(
        (request) => request.module == 'circle' && request.operation == 'post',
      );
      expect(post.payload['content'], 'Circle original');
      expect(post.payload['tags'], ['gardening']);
      expect(post.payload['translations'], hasLength(1));
      expect(
        requests.where(
          (request) =>
              request.module == 'post' && request.operation == 'create',
        ),
        isEmpty,
      );
      expect(
        requests.where(
          (request) =>
              request.module == 'sync' && request.payload['stream'] == 'drafts',
        ),
        isEmpty,
      );
    },
  );

  for (final kind in ['reply', 'boost']) {
    testWidgets('unified composer pins circle $kind audience and operation', (
      tester,
    ) async {
      final requests = <EngineRequest>[];
      const target = CirclePost(
        id: 'root',
        groupId: 'circle-1',
        author: 'peer',
        body: 'root',
        createdAt: 1,
      );
      final operation = kind == 'reply' ? 'comment' : 'boost';
      await pumpLocalizedApp(
        tester,
        ComposeScreen(
          initialCircleId: 'circle-1',
          initialCircleName: 'Board friends',
          circleParentPost: kind == 'reply' ? target : null,
          circleBoostPost: kind == 'boost' ? target : null,
        ),
        responses: {
          ...baseResponses(),
          'circle.$operation': {'post': circlePost('new', 'Circle $kind')},
        },
        onSend: requests.add,
      );
      await tester.pumpAndSettle();
      expect(find.text('To Board friends'), findsOneWidget);
      expect(find.byType(DropdownButtonFormField<String>), findsNothing);
      await tester.enterText(find.byType(TextField).first, 'Circle $kind');
      await tester.pumpAndSettle();
      await composerAddTag(tester, 'gardening');
      await tester.ensureVisible(find.text('Sprout'));
      await tester.tap(find.text('Sprout'));
      await tester.pump(const Duration(seconds: 1));
      await tester.pump();

      final request = requests.singleWhere(
        (row) => row.module == 'circle' && row.operation == operation,
      );
      expect(request.payload['circleId'], 'circle-1');
      expect(request.payload['content'], 'Circle $kind');
      expect(request.payload[kind == 'reply' ? 'parentId' : 'postId'], 'root');
      expect(
        requests.where(
          (row) => row.module == 'sync' && row.payload['stream'] == 'drafts',
        ),
        isEmpty,
      );
      expect(
        requests.where(
          (row) => row.module == 'post' && row.operation == 'create',
        ),
        isEmpty,
      );
    });
  }

  testWidgets('circle subscription replies mode writes both retention scopes', (
    tester,
  ) async {
    final engine = MockHyfaeEngine(responses: baseResponses());
    await pumpLocalizedApp(
      tester,
      TagSubscriptionsSheet(
        onOpenTag: (_) {},
        onOpenAggregate: (_) {},
        onOpenCircle: (_) {},
      ),
      engine: engine,
    );
    await tester.pumpAndSettle();
    expect(find.text('Circle subscriptions'), findsOneWidget);
    await tester.tap(find.text('Home digest'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Replies and mentions'));
    await tester.pumpAndSettle();
    expect(
      engine.noticeSubscriptions.any(
        (row) => row['kind'] == 'circle-notice' && row['value'] == 'circle-1',
      ),
      isTrue,
    );
    expect(
      engine.noticeSubscriptions.any(
        (row) =>
            row['kind'] == 'circle-replies-notice' &&
            row['value'] == 'circle-1',
      ),
      isTrue,
    );
  });

  testWidgets('circle reply notification opens its conversation', (
    tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const NotificationCenterScreen(),
      responses: {
        ...baseResponses(),
        'notification.list': {
          'items': [
            {
              'id': 'n1',
              'module': 'circle',
              'type': 'circle.comment',
              'payload': {
                'circleId': 'circle-1',
                'circleName': 'Board friends',
                'postId': 'reply',
                'parentId': 'root',
                'author': 'peer',
                'excerpt': 'Shared encrypted reply',
              },
              'createdAt': 200,
              'read': false,
            },
          ],
          'unreadCount': 1,
        },
      },
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('commented in Board friends'));
    await tester.pumpAndSettle();
    expect(find.byType(CircleDetailScreen), findsOneWidget);
  });
}
