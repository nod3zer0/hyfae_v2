import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/trust/rating_service.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';

/// Answers rating.history with a scripted payload and records the request
/// it served (lvp-finishing ticket 03) — the same fake-engine shape the
/// notification suite uses.
class _RatingEngine implements HyfaeEngine {
  _RatingEngine({this.historyPayload});

  final Map<String, Object?>? historyPayload;
  EngineRequest? lastRequest;
  final _controller = StreamController<EngineEvent>.broadcast();

  @override
  Stream<EngineEvent> get events => _controller.stream;

  @override
  Future<void> initialize() async {}

  @override
  Future<void> shutdown() async => _controller.close();

  @override
  Future<int> send(EngineRequest request) async {
    lastRequest = request;
    final payload =
        historyPayload ??
        const <String, Object?>{
          'ratings': <Object>[
            <String, Object?>{
              'postId': 'p1',
              'raterPubkey': 'self',
              'authorPubkey': 'author',
              'agreement': -0.5,
              'quality': 0.9,
              'createdAt': 200,
              'excerpt': 'a rated post',
              'tags': <String>['golang', 'mycology'],
            },
          ],
        };
    _controller.add(
      EngineEvent(
        type: 'result',
        module: request.module,
        operation: request.operation,
        requestId: request.requestId,
        payload: payload,
      ),
    );
    return 0;
  }
}

void main() {
  test(
    'RatingService.history queries the history op and parses rows',
    () async {
      final engine = _RatingEngine();

      final items = await RatingService.history(engine: engine);

      expect(engine.lastRequest!.module, BackendEndpoints.ratingModule);
      expect(engine.lastRequest!.operation, BackendEndpoints.ratingHistory);
      expect(engine.lastRequest!.payload['person'], '');
      expect(engine.lastRequest!.payload['limit'], 200);

      expect(items, hasLength(1));
      final item = items.single;
      expect(item.postId, 'p1');
      expect(item.authorPubkey, 'author');
      expect(item.agreement, -0.5);
      expect(item.quality, 0.9);
      expect(item.createdAt, 200);
      expect(item.excerpt, 'a rated post');
      expect(item.tags, <String>['golang', 'mycology']);
    },
  );

  test('RatingService.history forwards the person filter and limit', () async {
    final engine = _RatingEngine();

    await RatingService.history(
      engine: engine,
      person: 'some-pubkey',
      limit: 5,
    );

    expect(engine.lastRequest!.payload['person'], 'some-pubkey');
    expect(engine.lastRequest!.payload['limit'], 5);
  });

  test('RatingService.history tolerates an empty ratings list', () async {
    final engine = _RatingEngine(
      historyPayload: const <String, Object?>{'ratings': <Object>[]},
    );

    final items = await RatingService.history(engine: engine);

    expect(items, isEmpty);
  });
}
