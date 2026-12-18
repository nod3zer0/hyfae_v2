import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/serializers/post_serializer.dart';
import 'package:frontend/shared/providers/media_provider.dart';
import 'package:frontend/shared/utils/media_sources.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

void main() {
  test(
    'mirror input accepts http(s), deduplicates, and rejects bad sources',
    () {
      expect(
        parseMediaFallbackInput(
          'https://one.example/a, https://two.example/a\nhttps://one.example/a',
        ),
        ['https://one.example/a', 'https://two.example/a'],
      );
      expect(
        () => parseMediaFallbackInput('file:///etc/passwd'),
        throwsA(isA<MediaMirrorInputException>()),
      );
      expect(
        () => parseMediaFallbackInput(
          List.generate(5, (i) => 'https://$i.example/blob').join(' '),
        ),
        throwsA(isA<MediaMirrorInputException>()),
      );
    },
  );

  test('post serializer preserves the ordered fallback list', () {
    final post = PostSerializer.fromJson({
      'note': {
        'ID': 'post',
        'Content': 'picture',
        'Author': {
          'Node': {'Pubkey': 'artist'},
        },
        'Timestamp': '2026-01-01T00:00:00Z',
        'Media': [
          {
            'url': 'https://primary.example/blob',
            'cid': 'bafyimage',
            'fallbackUrls': [
              'https://one.example/blob',
              'https://two.example/blob',
            ],
            'sha256': 'abc',
          },
        ],
      },
    });
    expect(post.media.single.fallbackUrls, [
      'https://one.example/blob',
      'https://two.example/blob',
    ]);
    expect(post.media.single.primaryHttpUrl, 'https://primary.example/blob');
    expect(post.media.single.toJson()['fallbackUrls'], hasLength(2));
  });

  test('media.get sends every fallback, not one legacy scalar', () async {
    final requests = <EngineRequest>[];
    final engine = MockHyfaeEngine(
      responses: {
        'media.get': {'path': '/tmp/verified', 'kept': true},
      },
      onSend: requests.add,
    );
    addTearDown(engine.shutdown);
    final plane = MediaPlane(engine);
    addTearDown(plane.dispose);
    final path = await plane.resolve(
      const MediaAttachment(
        cid: 'bafyimage',
        sha256: 'abc',
        url: 'https://primary.example/blob',
        fallbackUrls: ['https://one.example/blob', 'https://two.example/blob'],
      ),
      author: 'artist',
    );
    expect(path, '/tmp/verified');
    final request = requests.singleWhere((r) => r.operation == 'get');
    expect(request.payload['fallbacks'], [
      'https://one.example/blob',
      'https://two.example/blob',
    ]);
    expect(request.payload, isNot(contains('fallback')));
  });
}
