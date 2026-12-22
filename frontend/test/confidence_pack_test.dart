import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/notifications/notification_center_screen.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';
import 'package:frontend/shared/widgets/compass_education.dart';
import 'package:frontend/shared/widgets/compass_rating_sheet.dart';
import 'package:frontend/shared/widgets/content_rating_mixin.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'localized_app_harness.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  SharedPreferences.setMockInitialValues(<String, Object>{});

  testWidgets('rating sheet states who sees the rating and what it changes', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: CompassRatingSheet(
          targetId: 'post-1',
          targetNickname: 'Alice',
          targetContent: 'A tagged observation',
          onSubmit: (_) {},
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(
      find.text(
        'This judgment is public on the network. Quality contributes '
        'topic-scoped trust evidence; Agreement remains your stated position.',
      ),
      findsOneWidget,
    );
    expect(find.text('Agreement: did they convince you?'), findsOneWidget);
    expect(find.text('Quality: was it well made?'), findsOneWidget);
  });

  testWidgets('rating confirmation names sorted tags returned by the backend', (
    WidgetTester tester,
  ) async {
    final hostKey = GlobalKey<_RatingHostState>();
    await pumpLocalizedApp(
      tester,
      _RatingHost(key: hostKey),
      responses: <String, Map<String, Object?>>{
        'rating.rate': <String, Object?>{
          'updatedTrust': <String, Object?>{'fungi': 0.8, 'botany': 0.7},
        },
      },
    );

    await hostKey.currentState!.submitCompassRating(0.5, 0.5);
    await tester.pump();

    expect(
      find.text('Updated your trust in Alice under #botany, #fungi'),
      findsOneWidget,
    );
  });

  testWidgets('trust confirmation preserves the reply nudge', (
    WidgetTester tester,
  ) async {
    final hostKey = GlobalKey<_RatingHostState>();
    await pumpLocalizedApp(tester, _RatingHost(key: hostKey));

    hostKey.currentState!.showNudge(
      weight: 0.1,
      agreement: -0.7,
      updatedTags: <String>['fungi', 'botany'],
    );
    await tester.pump();

    // The causality line is additional context, not a replacement for the
    // reply explanation. (The improve nudge rode the wiki module's sheet —
    // retired; the reply nudge is the one that remains.)
    final finder = find.textContaining(
      'Updated your trust in Alice under #botany, #fungi\n',
    );
    expect(finder, findsOneWidget);
    final text = tester.widget<Text>(finder).data!;
    expect(text, contains('Low quality & disagree'));
    expect(find.text('Reply'), findsOneWidget);
  });

  testWidgets('compass education does not return when first open was closed', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    await pumpLocalizedApp(tester, const Scaffold(body: CompassEducation()));
    await tester.pumpAndSettle();
    expect(find.text('Got it'), findsOneWidget);
    expect(
      find.text(
        'A careful argument can be high Quality even when you disagree with it.',
      ),
      findsOneWidget,
    );

    // Unmount without pressing Got it: the first open itself has already
    // persisted the flag, so dismissal is not the only way to stop repeats.
    await pumpLocalizedApp(
      tester,
      const Scaffold(
        body: CompassEducation(key: ValueKey<String>('second-open')),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('Got it'), findsNothing);
    expect(find.byType(SizedBox), findsOneWidget);
  });

  testWidgets('impact adoption is a private digest row with a people count', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const NotificationCenterScreen(),
      responses: <String, Map<String, Object?>>{
        'notification.list': <String, Object?>{
          'items': <Object>[
            <String, Object?>{
              'id': 'impact-1',
              'module': 'notification',
              'type': 'impact.adopted',
              'payload': <String, Object?>{
                'kind': 'post',
                'targetId': 'post-1',
                'trustedAdopters': 2,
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

    expect(find.text('Your contribution was adopted'), findsOneWidget);
    expect(
      find.text('2 people you trust made the same contribution'),
      findsOneWidget,
    );
  });

  testWidgets(
    'contribution served digest row shows both directions, counts only',
    (WidgetTester tester) async {
      await pumpLocalizedApp(
        tester,
        const NotificationCenterScreen(),
        responses: <String, Map<String, Object?>>{
          'notification.list': <String, Object?>{
            'items': <Object>[
              <String, Object?>{
                'id': 'serving-1',
                'module': 'notification',
                'type': 'contribution.served',
                'payload': <String, Object?>{
                  'servedPeers': 2,
                  'servedItems': 3,
                  'servedByPeers': 1,
                  'servedByItems': 5,
                },
                'createdAt': 300,
                'read': false,
              },
            ],
            'unreadCount': 1,
          },
        },
      );
      await tester.pumpAndSettle();

      expect(find.text('Your sharing this week'), findsOneWidget);
      expect(
        find.text('You served 2 peers (3); 1 peers served you (5)'),
        findsOneWidget,
      );
    },
  );
}

class _RatingHost extends ConsumerStatefulWidget {
  const _RatingHost({super.key});

  @override
  ConsumerState<_RatingHost> createState() => _RatingHostState();
}

class _RatingHostState extends ConsumerState<_RatingHost>
    with ContentRatingMixin<_RatingHost> {
  @override
  Post get ratingSubject => Post(
    id: 'post-1',
    author: const Profile(pubkey: 'alice-key', nickname: 'Alice'),
    content: 'A rating target',
    timestamp: DateTime.utc(2026),
  );

  void showNudge({
    required double weight,
    required double agreement,
    required List<String> updatedTags,
  }) {
    showRatingNudges(
      weight: weight,
      agreement: agreement,
      updatedTags: updatedTags,
    );
  }

  @override
  Widget build(BuildContext context) =>
      const Scaffold(body: Text('Rating host'));
}
