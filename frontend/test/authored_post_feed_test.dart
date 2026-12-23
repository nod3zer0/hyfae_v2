import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/feed_screen.dart';
import 'package:frontend/shared/providers/authored_delivery_provider.dart';

import 'localized_app_harness.dart';

void main() {
  testWidgets('an authored post enters the matching feed before reload', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(500, 700));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    await pumpLocalizedApp(
      tester,
      const FeedScreen(initialTag: 'golang'),
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{'pubkey': 'self'},
        'follow.list': <String, Object?>{'pubkeys': <String>[]},
        'calendar.feed': <String, Object?>{'events': <Object?>[]},
        'post.feed': <String, Object?>{'posts': <Object?>[]},
        'post.create': <String, Object?>{
          'note': <String, Object?>{
            'ID': 'signed-own-post',
            'Content': 'my post appears now',
            'Timestamp': '2026-12-23T12:00:00Z',
            'Author': <String, Object?>{
              'Node': <String, Object?>{'Pubkey': 'self'},
            },
            'Tags': <String>['golang'],
          },
          'published': false,
        },
      },
    );
    await tester.pumpAndSettle();
    final container = ProviderScope.containerOf(
      tester.element(find.byType(FeedScreen)),
    );

    unawaited(
      container
          .read(authoredDeliveryProvider.notifier)
          .publishPost(
            content: 'my post appears now',
            tags: const <String>['golang'],
          ),
    );
    await tester.pump();
    expect(find.text('my post appears now'), findsOneWidget);

    await tester.pumpAndSettle();
    expect(find.text('my post appears now'), findsOneWidget);
    expect(find.text('Not sent · Retry'), findsOneWidget);
    final action = container.read(authoredDeliveryProvider).values.single;
    expect(action.post!.id, 'signed-own-post');
    expect(action.status, AuthoredDeliveryStatus.failed);
  });
}
