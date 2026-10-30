import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/providers/media_provider.dart';
import 'package:frontend/shared/providers/swarm_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';

/// live-app-fixes ticket 03: "I post an image, the cached-media list does
/// not show it until I restart the app." The backend emits no push event
/// when the media cache changes, so the mutation itself must invalidate
/// the list provider. This pins that wiring: a successful media.put
/// triggers one new swarm.media.cached fetch whose result is observable.
void main() {
  test('a successful media.put refetches the cached-media list', () async {
    final engine = _PutThenListEngine();
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    // Keep the list provider alive across the put, like the open
    // cached-media screen does (autoDispose would otherwise drop it
    // between reads and any refetch would look like a fresh build).
    final sub = container.listen(swarmCachedMediaProvider, (_, _) {});
    addTearDown(sub.close);

    final first = await container.read(swarmCachedMediaProvider.future);
    expect(first, isEmpty);
    expect(engine.mediaCachedCalls, 1);

    await container.read(mediaPlaneProvider).put('/tmp/photo.png');

    // The invalidation schedules the refetch; wait for it to settle.
    for (var i = 0; i < 40 && engine.mediaCachedCalls < 2; i++) {
      await Future<void>.delayed(const Duration(milliseconds: 25));
    }
    expect(engine.mediaCachedCalls, 2);
    expect(
      container.read(swarmCachedMediaProvider).value,
      contains(isA<CachedMediaItem>()
          .having((m) => m.sha256, 'sha256', 'deadbeef')),
    );
  });

  test('a failed media.put does not invalidate the list', () async {
    final engine = _PutThenListEngine()..failsPut = true;
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    final sub = container.listen(swarmCachedMediaProvider, (_, _) {});
    addTearDown(sub.close);
    await container.read(swarmCachedMediaProvider.future);

    await expectLater(
      container.read(mediaPlaneProvider).put('/tmp/photo.png'),
      throwsA(isA<Exception>()),
    );

    for (var i = 0; i < 8; i++) {
      await Future<void>.delayed(const Duration(milliseconds: 25));
    }
    expect(engine.mediaCachedCalls, 1);
  });
}

/// Answers media.put with an attachment identity (or an error), and
/// swarm.media.cached with an empty list until a put has landed — after
/// which the posted blob is cached, mirroring the backend.
class _PutThenListEngine implements HyfaeEngine {
  final _controller = StreamController<EngineEvent>.broadcast();
  bool failsPut = false;
  var mediaCachedCalls = 0;
  var _putLanded = false;

  @override
  Stream<EngineEvent> get events => _controller.stream;

  @override
  Future<void> initialize() async {}

  @override
  Future<int> send(EngineRequest request) async {
    final EngineEvent event;
    if (request.operation == 'put') {
      event = failsPut
          ? EngineEvent(
              type: 'error',
              module: request.module,
              operation: request.operation,
              requestId: request.requestId,
              payload: const {'message': 'hashing failed'},
            )
          : () {
              _putLanded = true;
              return EngineEvent(
                type: 'result',
                module: request.module,
                operation: request.operation,
                requestId: request.requestId,
                payload: const {'cid': 'bafy-posted', 'sha256': 'deadbeef'},
              );
            }();
    } else {
      mediaCachedCalls++;
      event = EngineEvent(
        type: 'result',
        module: request.module,
        operation: request.operation,
        requestId: request.requestId,
        payload: {
          'result': _putLanded
              ? [
                  {
                    'cid': 'bafy-posted',
                    'sha256': 'deadbeef',
                    'sizeBytes': 1234,
                    'pinned': true,
                    'createdAt': 1700000000,
                  },
                ]
              : <Object?>[],
        },
      );
    }
    // The real engine delivers results on a later turn, never inside send.
    scheduleMicrotask(() => _controller.add(event));
    return 0;
  }

  @override
  Future<void> shutdown() => _controller.close();
}
