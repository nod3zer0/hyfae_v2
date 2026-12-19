import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/dm/dm_chat_screen.dart';
import 'package:frontend/modules/feed/widgets/post_card.dart';
import 'package:frontend/modules/feed/widgets/post_share_sheet.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';
import 'package:frontend/shared/utils/nostr_event_link.dart';
import 'package:frontend/shared/utils/shared_event_uri.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

import 'localized_app_harness.dart';

const eventId =
    '0102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f20';
const author =
    '3bf0c63fcb93463407af97a5e5ee64fa883d107ef9e558472c4eb9aaaefa459d';

Post sharedPost() => Post(
  id: eventId,
  author: const Profile(pubkey: author, nickname: 'Artist'),
  content: 'A panel from my new comic',
  timestamp: DateTime.utc(2026, 12, 19),
  tags: const ['comics'],
  media: const [
    MediaAttachment(
      url: 'https://media.example/panel.jpg',
      mimeType: 'image/jpeg',
    ),
  ],
);

void main() {
  test(
    'share link carries only substantiated relay hints and share text is complete',
    () async {
      final engine = MockHyfaeEngine(
        responses: {
          'relay.map': {
            'self': {
              'pubkey': author,
              'publishTargets': ['wss://outbox.example'],
              'pins': ['wss://pinned.example'],
            },
            'relays': <Object?>[],
            'tags': [
              {
                'tag': 'comics',
                'sources': [
                  {'relay': 'wss://comics.example', 'kind': 'observed'},
                ],
              },
              {
                'tag': 'unrelated',
                'sources': [
                  {'relay': 'wss://unrelated.example', 'kind': 'observed'},
                ],
              },
            ],
          },
        },
      );
      addTearDown(engine.shutdown);
      final link = await createPostShareLink(engine, sharedPost());
      final decoded = decodeNevent(link)!;
      expect(decoded.id, eventId);
      expect(decoded.author, author);
      expect(
        decoded.relays,
        containsAll([
          'wss://outbox.example',
          'wss://pinned.example',
          'wss://comics.example',
        ]),
      );
      expect(decoded.relays, isNot(contains('wss://unrelated.example')));
      final text = buildPostShareText(sharedPost(), link);
      expect(text, contains('A panel from my new comic'));
      expect(text, contains('#comics'));
      expect(text, contains(publicEventLocation(link) ?? 'nostr:$link'));
    },
  );

  testWidgets('post options opens all outbound share destinations', (
    tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      Scaffold(body: PostCard(post: sharedPost())),
      responses: {
        'relay.map': {
          'self': {'publishTargets': <Object?>[], 'pins': <Object?>[]},
          'relays': <Object?>[],
          'tags': <Object?>[],
        },
      },
    );
    await tester.pumpAndSettle();
    await tester.tap(find.byIcon(Icons.more_vert));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Send / share…'));
    await tester.pumpAndSettle();
    expect(find.text('Send in a Hyfae message'), findsOneWidget);
    expect(find.text('Copy post link'), findsOneWidget);
    expect(find.text('Copy author npub'), findsOneWidget);
    expect(find.text('Share to another app'), findsOneWidget);
    expect(find.text('Save media 1'), findsOneWidget);
  });

  testWidgets('DM composer sends its staged post reference', (tester) async {
    final requests = <EngineRequest>[];
    final link = encodeNevent(eventId, author: author)!;
    await pumpLocalizedApp(
      tester,
      DmChatScreen(peerPubkey: author, shareRef: link),
      responses: {
        'identity.whoami': {'pubkey': 'self', 'npub': 'npub1self'},
        'dm.history': {'messages': <Object?>[]},
      },
      onSend: requests.add,
    );
    await tester.pumpAndSettle();
    await tester.tap(find.byIcon(Icons.send));
    await tester.pumpAndSettle();
    final sent = requests.singleWhere((request) => request.operation == 'send');
    expect(sent.module, 'dm');
    expect(sent.payload['content'], 'Shared a post');
    expect(sent.payload['refs'], [link]);
  });
}
