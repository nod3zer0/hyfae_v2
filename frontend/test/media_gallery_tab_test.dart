import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/profile/media_gallery_tab.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

void main() {
  testWidgets('media tab queries hasMedia and renders attachment tiles', (
    tester,
  ) async {
    final requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const Scaffold(body: MediaGalleryTab(authorPubkey: 'artist-key')),
      responses: {
        'identity.whoami': {'pubkey': 'self', 'npub': 'npub1self'},
        'post.feed': {
          'posts': [
            {
              'note': {
                'ID': 'panel-1',
                'Content': 'A panel',
                'Author': {
                  'Node': {'Pubkey': 'artist-key'},
                },
                'Timestamp': '2026-12-19T00:00:00Z',
                'Tags': ['art'],
                'Media': [
                  {
                    'url': 'https://img.example/panel.jpg',
                    'cid': 'bafypanel',
                    'sha256': 'abc',
                    'mimeType': 'image/jpeg',
                  },
                ],
              },
            },
          ],
          'hasMore': false,
        },
      },
      onSend: requests.add,
    );
    await tester.pumpAndSettle();
    final feed = requests.firstWhere((r) => r.operation == 'feed');
    expect(feed.module, 'post');
    expect(feed.payload['authors'], ['artist-key']);
    expect(feed.payload['hasMedia'], true);
    expect(feed.payload['includeRead'], true);
    expect(find.byType(SliverGrid), findsOneWidget);
    expect(find.byIcon(Icons.image_outlined), findsOneWidget);
  });
}
