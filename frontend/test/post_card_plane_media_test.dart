// The media plane's render arms (ADR 0038, ticket 02).
//
// What `flutter test` can honestly gate here, and what it can't: the VM
// compiles the media-bytes seam to its native tier, so the web tier's
// bridge call is never executed on this runtime — the byte arm of the
// render widgets is reached here through MediaPlane.readMedia, the
// injectable reader standing in for the seam. The bridge JS pair, the
// structured clone and the real hy_read_blob are gated only by
// `flutter build web --wasm` compiling them plus the manual Chrome
// check recorded (or pending) in ticket 02. This file says which arm
// gets picked and what a miss renders; it does not pretend to prove the
// door works.
import 'dart:async';
import 'dart:typed_data';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/feed/widgets/post_card.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';
import 'package:frontend/shared/providers/media_provider.dart';
import 'package:frontend/src/core/ffi/media_bytes_seam.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

import 'localized_app_harness.dart';

/// The 1x1 transparent PNG, spelled in bytes: Image.memory decodes it
/// for real under flutter_test (this Flutter's flutter_test exports no
/// kTransparentImage, and no repo test carried a PNG fixture before).
final Uint8List _png = Uint8List.fromList(<int>[
  137, 80, 78, 71, 13, 10, 26, 10, 0, 0, 0, 13, 73, 72, 68, 82, //
  0, 0, 0, 1, 0, 0, 0, 1, 8, 6, 0, 0, 0, 31, 21, 196, 137, //
  0, 0, 0, 13, 73, 68, 65, 84, 120, 156, 99, 250, 81, 0, 0, 0, //
  8, 0, 1, 232, 100, 152, 97, 0, 0, 0, 0, 73, 69, 78, 68, //
  174, 66, 96, 130, //
]);

Post _planePost(MediaAttachment media) {
  return Post(
    id: 'planepost',
    author: const Profile(pubkey: 'authorpk', nickname: 'author'),
    content: 'an attachment with no url',
    timestamp: DateTime.now(),
    media: <MediaAttachment>[media],
  );
}

const MediaAttachment _planeAttachment = MediaAttachment(
  cid: 'bafyplane',
  sha256: 'aa11',
);

/// The engine half of the walk answers with a resolved path; the bytes
/// (or their absence) are the injected reader's answer from there.
const Map<String, Map<String, Object?>> _resolves =
    <String, Map<String, Object?>>{
      'media.get': <String, Object?>{'path': '/engine/blob', 'source': 'local'},
    };

void main() {
  late Future<Uint8List?> Function(String path) originalReader;

  setUp(() {
    originalReader = MediaPlane.readMedia;
  });
  tearDown(() {
    MediaPlane.readMedia = originalReader;
  });

  Future<void> pumpCard(
    WidgetTester tester, {
    Map<String, Map<String, Object?>> responses = _resolves,
    MediaAttachment media = _planeAttachment,
  }) async {
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: ListView(children: <Widget>[PostCard(post: _planePost(media))]),
      ),
      responses: responses,
    );
    await tester.pumpAndSettle();
  }

  Image firstImage(WidgetTester tester) =>
      tester.widget<Image>(find.byType(Image).first);

  testWidgets('bytes from the plane render through Image.memory', (
    WidgetTester tester,
  ) async {
    int reads = 0;
    MediaPlane.readMedia = (String path) async {
      reads++;
      expect(path, '/engine/blob');
      return _png;
    };

    await pumpCard(tester);

    expect(firstImage(tester).image, isA<MemoryImage>());
    expect(reads, 1);
  });

  testWidgets('the native tier keeps rendering resolved paths from the file', (
    WidgetTester tester,
  ) async {
    // The seam's native answer is null bytes — Image.file must still be
    // the arm chosen, byte-identical to before the seam existed. (The
    // named file does not exist in a test, which is fine: the provider
    // is picked at build time, before any decode error routes to the
    // placeholder.)
    MediaPlane.readMedia = (String path) async => null;

    await pumpCard(tester);

    expect(firstImage(tester).image, isA<FileImage>());
  });

  testWidgets('an unresolvable attachment is the placeholder, and the byte '
      'door is never knocked on', (WidgetTester tester) async {
    int reads = 0;
    MediaPlane.readMedia = (String path) async {
      reads++;
      return _png;
    };

    await pumpCard(tester, responses: const <String, Map<String, Object?>>{});

    expect(reads, 0);
    expect(find.byIcon(Icons.cloud_off_outlined), findsOneWidget);
  });

  testWidgets('video bytes get the honest placeholder, not a player without '
      'a streamable url', (WidgetTester tester) async {
    // The blob: URL arm is the recorded follow-up; until it lands this
    // arm must not pretend the player has something to stream.
    MediaPlane.readMedia = (String path) async => _png;

    await pumpCard(
      tester,
      media: const MediaAttachment(
        cid: 'bafyplane',
        sha256: 'bb22',
        mimeType: 'video/mp4',
      ),
    );

    expect(find.byIcon(Icons.cloud_off_outlined), findsOneWidget);
    expect(find.byType(Image), findsNothing);
  });

  testWidgets('single-image frame is stable and contains the whole image', (
    WidgetTester tester,
  ) async {
    final bytes = Completer<Uint8List?>();
    MediaPlane.readMedia = (String path) => bytes.future;
    const media = MediaAttachment(
      cid: 'bafyplane',
      sha256: 'aa11',
      width: 400,
      height: 200,
    );
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: SizedBox(width: 400, child: PostCard(post: _planePost(media))),
      ),
      responses: _resolves,
    );
    await tester.pump();
    final frame = find.byKey(const ValueKey('post-single-media-planepost'));
    expect(tester.getSize(frame).height, tester.getSize(frame).width / 2);

    bytes.complete(_png);
    await tester.pumpAndSettle();

    expect(tester.getSize(frame).height, tester.getSize(frame).width / 2);
    expect(firstImage(tester).fit, BoxFit.contain);
  });

  test('a resolved attachment asks the backend for its post author as the '
      'P2P holder hint', () async {
    final List<EngineRequest> sent = <EngineRequest>[];
    final MockHyfaeEngine engine = MockHyfaeEngine(
      responses: _resolves,
      onSend: sent.add,
    );
    await engine.initialize();
    addTearDown(engine.shutdown);
    MediaPlane.readMedia = (String path) async => _png;

    final MediaPlane plane = MediaPlane(engine);
    await plane.resolveRenderable(_planeAttachment, author: 'authorpk');

    expect(sent, hasLength(1));
    expect(sent.single.payload['author'], 'authorpk');
  });

  test('a newly available blob exposes its key so the matching failed '
      'tile can retry', () async {
    final Map<String, Map<String, Object?>> responses =
        <String, Map<String, Object?>>{
          'media.get': <String, Object?>{'error': 'not held yet'},
        };
    final MockHyfaeEngine engine = MockHyfaeEngine(responses: responses);
    await engine.initialize();
    addTearDown(engine.shutdown);
    MediaPlane.readMedia = (String path) async => _png;

    final MediaPlane plane = MediaPlane(engine);
    addTearDown(plane.dispose);
    expect(plane.lastResolvedKey.value, isNull);
    expect(await plane.resolveRenderable(_planeAttachment), isNull);
    expect(plane.lastResolvedKey.value, isNull);

    responses['media.get'] = _resolves['media.get']!;
    expect(await plane.resolveRenderable(_planeAttachment), isNotNull);
    expect(plane.lastResolvedKey.value, 'bafyplane');
  });

  test(
    'the memo hands one ResolvedMedia per blob — MemoryImage keys on '
    'byte identity, so a second copy would re-decode on every rebuild',
    () async {
      final MockHyfaeEngine engine = MockHyfaeEngine(responses: _resolves);
      await engine.initialize();
      addTearDown(engine.shutdown);
      int reads = 0;
      MediaPlane.readMedia = (String path) async {
        reads++;
        return _png;
      };

      final MediaPlane plane = MediaPlane(engine);
      final ResolvedMedia first = (await plane.resolveRenderable(
        _planeAttachment,
      ))!;
      final ResolvedMedia again = (await plane.resolveRenderable(
        _planeAttachment,
      ))!;

      expect(identical(first, again), isTrue);
      expect(identical(first.bytes, again.bytes), isTrue);
      expect(reads, 1);
    },
  );

  test('the memo evicts oldest-first past its ceiling — a bounded feed '
      'session, not an OOM the tab pays for', () async {
    // Two blobs at ~20 MiB each over a 32 MiB ceiling: the first must
    // be gone by the third read, which re-reads (and gets a fresh
    // instance) rather than serving stale-but-evicted bytes.
    final MockHyfaeEngine engine = MockHyfaeEngine(responses: _resolves);
    await engine.initialize();
    addTearDown(engine.shutdown);
    final List<String> read = <String>[];
    MediaPlane.readMedia = (String path) async {
      read.add(path);
      return Uint8List(20 << 20);
    };

    final MediaPlane plane = MediaPlane(engine);
    const MediaAttachment older = MediaAttachment(
      cid: 'bafyolder',
      sha256: 'cc33',
    );
    const MediaAttachment newer = MediaAttachment(
      cid: 'bafynewer',
      sha256: 'dd44',
    );

    final ResolvedMedia first = (await plane.resolveRenderable(older))!;
    await plane.resolveRenderable(newer); // pushes the memo over the cap
    final ResolvedMedia reread = (await plane.resolveRenderable(older))!;

    expect(read.length, 3);
    expect(identical(first, reread), isFalse);
  });

  test('resolve failure is a null resolve, not a thrown render', () async {
    final MockHyfaeEngine engine = MockHyfaeEngine(
      failures: <String, Map<String, Object?>>{
        'media.get': <String, Object?>{'error': 'engine offline'},
      },
    );
    await engine.initialize();
    addTearDown(engine.shutdown);
    int reads = 0;
    MediaPlane.readMedia = (String path) async {
      reads++;
      return _png;
    };

    final MediaPlane plane = MediaPlane(engine);
    expect(await plane.resolveRenderable(_planeAttachment), isNull);
    expect(reads, 0);
  });
}
