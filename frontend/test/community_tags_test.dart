import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/twitter/widgets/twitter_post_card.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';
import 'package:frontend/shared/models/serializers/post_serializer.dart';
import 'package:frontend/shared/widgets/tag_chip.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

const _contributor =
    '1111111111111111111111111111111111111111111111111111111111111111';

Post _post() => Post(
  id: 'post-1',
  author: const Profile(pubkey: 'author-pubkey', nickname: 'Author'),
  content: 'A post',
  timestamp: DateTime.utc(2026),
  tags: const <String>['author-tag'],
  communityTags: const <CommunityTag>[
    CommunityTag(tag: 'community-tag', addedBy: _contributor),
  ],
);

void main() {
  test('community tags deserialize separately from author tags', () {
    final post = PostSerializer.fromEngagement(
      <String, Object?>{
        'ID': 'post-1',
        'Author': <String, Object?>{
          'Node': <String, Object?>{'Pubkey': 'author-pubkey'},
        },
        'Tags': <String>['author-tag'],
      },
      <String, Object?>{
        'communityTags': <Object?>[
          <String, Object?>{'tag': 'go', 'addedBy': _contributor},
        ],
      },
    );
    expect(post.tags, <String>['author-tag']);
    expect(post.communityTags.single.tag, 'go');
    expect(post.communityTags.single.addedBy, _contributor);
  });

  testWidgets('community chips are distinct and reveal trusted contributor', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      Scaffold(body: TwitterPostCard(post: _post())),
      responses: <String, Map<String, Object?>>{
        'profile.get': <String, Object?>{'name': 'Trusted Friend'},
      },
    );
    await tester.pumpAndSettle();

    final author = tester.widget<TagChip>(
      find.widgetWithText(TagChip, '#author-tag'),
    );
    final community = tester.widget<TagChip>(
      find.widgetWithText(TagChip, '#community-tag'),
    );
    expect(author.community, isFalse);
    expect(community.community, isTrue);

    await tester.tap(find.text('#community-tag'));
    await tester.pumpAndSettle();
    expect(find.text('#community-tag added by Trusted Friend'), findsOneWidget);
  });

  testWidgets('post menu submits a normalized community tag and refreshes', (
    WidgetTester tester,
  ) async {
    final requests = <EngineRequest>[];
    var refreshed = false;
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: TwitterPostCard(
          post: _post().copyWith(communityTags: const <CommunityTag>[]),
          onRated: () => refreshed = true,
        ),
      ),
      onSend: requests.add,
    );
    await tester.pumpAndSettle();

    await tester.tap(find.byIcon(Icons.more_vert));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Suggest a community tag'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField), '  GO  ');
    await tester.pump();
    await tester.tap(find.text('Suggest tag'));
    await tester.pumpAndSettle();

    final writes = requests
        .where((request) => request.operation == 'tagPost')
        .toList(growable: false);
    expect(writes, hasLength(1));
    expect(writes.single.module, 'moderation');
    expect(writes.single.payload, <String, Object?>{
      'postId': 'post-1',
      'tag': 'go',
    });
    expect(refreshed, isTrue);
    expect(find.text('Community tag suggested'), findsOneWidget);
  });
}
