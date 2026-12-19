import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/notifications/notification_center_screen.dart';
import 'package:frontend/modules/profile/profile_screen.dart';
import 'package:frontend/modules/feed/post_screen.dart';
import 'package:frontend/modules/events/event_details_screen.dart';
import 'package:frontend/shared/theme/hyfae_tokens.dart';
import 'package:frontend/shared/widgets/relative_timestamp.dart';

import 'package:shared_preferences/shared_preferences.dart';
import 'localized_app_harness.dart';

/// A pubkey the npub encoder accepts (64 hex chars).
const String _hexPubkey =
    'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';

/// The comment-notification tap-through (live-testing audit): a
/// "comment on your post" row must open the post it names. The comment
/// module's payload carries `commentId`/`rootId` — the commented-on post
/// is the rootId — while the old reader looked for `postId`, so the tap
/// was a dead InkWell. This drives the real screen: the row renders,
/// the tap pushes PostScreen with the ROOT id, and a
/// post.rated row (which does use postId) still works beside it.
void main() {
  setUp(() {
    SharedPreferences.setMockInitialValues(<String, Object>{});
  });

  testWidgets('tapping a comment notification opens the commented-on post', (
    WidgetTester tester,
  ) async {
    final List<Map<String, Object?>> postGetRequests = <Map<String, Object?>>[];
    final List<Map<String, Object?>> markReads = <Map<String, Object?>>[];
    await pumpLocalizedApp(
      tester,
      const NotificationCenterScreen(),
      responses: <String, Map<String, Object?>>{
        'notification.list': <String, Object?>{
          'items': <Object>[
            <String, Object?>{
              'id': 'n1',
              'module': 'comment',
              'type': 'post.commented',
              'payload': <String, Object?>{
                'commentId': 'comment-1',
                'rootId': 'root-post-1',
                'author': ' commenter-key ',
                'excerpt': 'nice post',
              },
              'createdAt': 200,
              'read': false,
            },
            <String, Object?>{
              'id': 'n2',
              'module': 'rating',
              'type': 'post.rated',
              'payload': <String, Object?>{
                'postId': 'rated-post-1',
                'quality': 0.8,
              },
              'createdAt': 100,
              'read': true,
            },
          ],
          'unreadCount': 1,
        },
        'post.get': <String, Object?>{
          'note': <String, Object?>{
            'ID': 'root-post-1',
            'Content': 'the commented-on post',
            'Author': <String, Object?>{
              'Node': <String, Object?>{'Pubkey': 'author-key'},
            },
            'Timestamp': '2026-01-01T00:00:00Z',
          },
          'repostCount': 0,
          'repostedBySelf': false,
          'numRaters': 0,
          'avgQuality': 0,
          'avgAgreement': 0,
        },
        'comment.list': <String, Object?>{'comments': <Object>[]},
        'rating.disputesFor': <String, Object?>{'disputes': <Object>[]},
      },
      onSend: (request) {
        if (request.module == 'post' && request.operation == 'get') {
          postGetRequests.add(request.payload);
        }
        if (request.module == 'notification' &&
            request.operation == 'markRead') {
          markReads.add(request.payload);
        }
      },
    );
    await tester.pumpAndSettle();

    // Both rows render their history titles.
    expect(find.text('comment on your post'), findsOneWidget);
    expect(find.text('rating on your post'), findsOneWidget);
    expect(markReads, isEmpty);

    // Tap the comment row: the thread opens on the ROOT post —
    // the payload's rootId, not the old postId read (which never
    // existed on a comment notification and left the tap inert).
    // The tap is also the read: markRead(names THIS row) rides the
    // same gesture (the report: clicking a notification did not
    // remove it — the row stayed unread and the bell badge held).
    await tester.tap(find.text('comment on your post'));
    await tester.pumpAndSettle();

    expect(find.byType(PostScreen), findsOneWidget);
    expect(postGetRequests, hasLength(1));
    expect(postGetRequests.single['postId'], 'root-post-1');
    // The visited row is the one marked read, by id — not the whole
    // list, not nothing.
    expect(markReads, hasLength(1));
    expect(markReads.single['ids'], <String>['n1']);

    // The rating row uses postId as its own emitter does; tap it too.
    await tester.pageBack();
    await tester.pumpAndSettle();
    await tester.tap(find.text('rating on your post'));
    await tester.pumpAndSettle();

    expect(find.byType(PostScreen), findsOneWidget);
    expect(postGetRequests, hasLength(2));
    expect(postGetRequests.last['postId'], 'rated-post-1');
  });

  testWidgets('rows render through the shared display seams, not local ones', (
    WidgetTester tester,
  ) async {
    // Two renderings this screen used to invent for itself, both found
    // by the screenshot pass: a private `_relativeTime` that printed
    // `3h` in the Czech build too (exactly the failure
    // relative_time.dart exists to prevent - text no ARB key covers),
    // and a `substring(0, 8)` of a pubkey that printed raw hex where
    // every other surface shows `npub15sc…44pm`. A gate cannot see
    // either class of bug, so the seam itself gets pinned.
    final int threeHoursAgo =
        DateTime.now().millisecondsSinceEpoch ~/ 1000 - 3 * 60 * 60;
    await pumpLocalizedApp(
      tester,
      const NotificationCenterScreen(),
      responses: <String, Map<String, Object?>>{
        'notification.list': <String, Object?>{
          'items': <Object>[
            <String, Object?>{
              'id': 'n1',
              'module': 'post',
              'type': 'post.mentioned',
              'payload': <String, Object?>{
                'postId': 'p1',
                'by': _hexPubkey,
                'excerpt': 'the moisture rule matches my blocks',
              },
              'createdAt': threeHoursAgo,
              'read': false,
            },
          ],
          'unreadCount': 1,
        },
      },
    );
    await tester.pumpAndSettle();

    expect(
      find.byType(RelativeTimestamp),
      findsOneWidget,
      reason:
          'a timestamp must render through the widget that hands the '
          'formatter the active language; a registered locale that is '
          'never passed over is as broken as an unregistered one',
    );
    // And the old abbreviation must be gone, so a regression cannot
    // keep the widget while bypassing it.
    expect(find.text('3h'), findsNothing);

    final Text preview = tester
        .widgetList<Text>(find.byType(Text))
        .firstWhere((Text t) => (t.data ?? '').contains('moisture rule'));
    expect(
      preview.data,
      startsWith('npub1'),
      reason:
          'the mentioner is named in the identity form every other '
          'surface renders, not in raw hex',
    );
    expect(
      preview.style?.color,
      HyfaeTokens.textSecondary,
      reason:
          'the preview IS the notification, so it is content, and '
          'content does not wear the decoration tier (theme_contrast_'
          'test.dart measures textTertiary at 1.84:1 on the row this '
          'call site used to add an accentGlow band over)',
    );
  });

  testWidgets('follow.received names the follower and opens their profile', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const NotificationCenterScreen(),
      responses: <String, Map<String, Object?>>{
        'notification.list': <String, Object?>{
          'items': <Object>[
            <String, Object?>{
              'id': 'follow-1',
              'module': 'follow',
              'type': 'follow.received',
              'payload': <String, Object?>{
                'pubkey': _hexPubkey,
                'name': 'Marta',
              },
              'createdAt': 200,
              'read': false,
            },
          ],
          'unreadCount': 1,
        },
        'social.follows': <String, Object?>{'pubkeys': <String>[]},
        'moderation.mutes': <String, Object?>{'pubkeys': <String>[]},
        'identity.get': <String, Object?>{'pubkey': 'local-user'},
      },
    );
    await tester.pumpAndSettle();

    expect(find.text('followed you'), findsOneWidget);
    expect(find.text('Marta'), findsOneWidget);
    await tester.tap(find.text('followed you'));
    await tester.pumpAndSettle();

    final ProfileScreen profile = tester.widget(find.byType(ProfileScreen));
    expect(profile.authorPubkey, _hexPubkey);
  });

  testWidgets('a subscription notice row opens the post it names', (
    WidgetTester tester,
  ) async {
    final List<Map<String, Object?>> postGetRequests = <Map<String, Object?>>[];
    await pumpLocalizedApp(
      tester,
      const NotificationCenterScreen(),
      responses: <String, Map<String, Object?>>{
        'notification.list': <String, Object?>{
          'items': <Object>[
            <String, Object?>{
              'id': 'n1',
              'module': 'noticetrust',
              'type': 'notice.post',
              'payload': <String, Object?>{
                'author': _hexPubkey,
                'postId': 'subscribed-post-1',
                'forwarder': 'forwarder-key',
              },
              'createdAt': 200,
              'read': false,
            },
          ],
          'unreadCount': 1,
        },
        'post.get': <String, Object?>{
          'note': <String, Object?>{
            'ID': 'subscribed-post-1',
            'Content': 'the post the subscription notice named',
            'Author': <String, Object?>{
              'Node': <String, Object?>{'Pubkey': _hexPubkey},
            },
            'Timestamp': '2026-01-01T00:00:00Z',
          },
          'repostCount': 0,
          'repostedBySelf': false,
          'numRaters': 0,
          'avgQuality': 0,
          'avgAgreement': 0,
        },
        'comment.list': <String, Object?>{'comments': <Object>[]},
        'rating.disputesFor': <String, Object?>{'disputes': <Object>[]},
      },
      onSend: (request) {
        if (request.module == 'post' && request.operation == 'get') {
          postGetRequests.add(request.payload);
        }
      },
    );
    await tester.pumpAndSettle();

    // The row renders its own title (never the raw module.type default).
    expect(find.text('new post from a subscription'), findsOneWidget);

    // The tap opens the named post - the backend emitted the notice only
    // after the post passed ordinary ingest, so the navigation never
    // opens an empty surface.
    await tester.tap(find.text('new post from a subscription'));
    await tester.pumpAndSettle();

    expect(find.byType(PostScreen), findsOneWidget);
    expect(
      postGetRequests.any(
        (payload) => payload['postId'] == 'subscribed-post-1',
      ),
      isTrue,
      reason:
          'the screen asked the backend for exactly the post the notice named',
    );
  });

  testWidgets('proximity alert notification opens the matching event', (
    WidgetTester tester,
  ) async {
    final eventRequests = <Map<String, Object?>>[];
    await pumpLocalizedApp(
      tester,
      const NotificationCenterScreen(),
      responses: <String, Map<String, Object?>>{
        'notification.list': <String, Object?>{
          'items': <Object>[
            <String, Object?>{
              'id': 'near-1',
              'module': 'calendar',
              'type': 'calendar.proximity',
              'payload': <String, Object?>{
                'alertId': 'alert-1',
                'alertName': 'Prague',
                'eventId': 'event-1',
                'title': 'Nearby concert',
                'distanceMeters': 1200,
              },
              'createdAt': 200,
              'read': false,
            },
          ],
          'unreadCount': 1,
        },
        'calendar.get': <String, Object?>{
          'event': <String, Object?>{
            'id': 'event-1',
            'coordinate': '31923:author:concert',
            'author': 'author',
            'title': 'Nearby concert',
            'start': 2000000000,
            'createdAt': 100,
            'attending': 0,
            'tentative': 0,
            'tags': <Object>[],
            'locations': <Object>[],
          },
        },
        'calendar.attendees': <String, Object?>{'attendees': <Object>[]},
      },
      onSend: (request) {
        if (request.module == 'calendar' && request.operation == 'get') {
          eventRequests.add(request.payload);
        }
      },
    );
    await tester.pumpAndSettle();
    expect(find.text('New event near your alert'), findsOneWidget);
    expect(find.textContaining('Nearby concert'), findsWidgets);

    await tester.tap(find.text('New event near your alert'));
    await tester.pumpAndSettle();
    expect(find.byType(EventDetailsScreen), findsOneWidget);
    expect(eventRequests.single['eventId'], 'event-1');
  });
}
