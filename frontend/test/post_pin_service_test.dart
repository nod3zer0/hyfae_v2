import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/trust/rating_service.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

// Pin-then-act (implicit-endorsement ticket 08): the rating op pins the
// target with one fetchById before it rates, so a discovery-ring sample
// trimmed between card and press cannot fail the op as "post does not
// exist". A failed pin is not a gate: the rate still runs.
void main() {
  test('rate pins the target post before the rating op', () async {
    final List<String> order = <String>[];
    final MockHyfaeEngine engine = MockHyfaeEngine(
      responses: <String, Map<String, Object?>>{
        'rating.rate': <String, Object?>{
          'updatedTrust': <String, Object?>{},
        },
      },
      onSend: (EngineRequest request) {
        order.add('${request.module}.${request.operation}');
      },
    );
    await engine.initialize();
    addTearDown(engine.shutdown);

    await RatingService.rate(
      engine: engine,
      postId: 'discovery-post-1',
      agreement: 0.5,
      quality: 0.8,
    );

    expect(order, <String>['post.fetchById', 'rating.rate'],
        reason: 'the pin must precede the op it protects');
  });

  test('a failed pin does not block the rating', () async {
    final List<String> order = <String>[];
    final MockHyfaeEngine engine = MockHyfaeEngine(
      responses: <String, Map<String, Object?>>{
        'rating.rate': <String, Object?>{
          'updatedTrust': <String, Object?>{},
        },
      },
      // The pin's round trip fails (engine down mid-call); the rate op
      // still fires — the pin is a preflight, not a gate.
      failures: <String, Map<String, Object?>>{
        'post.fetchById': <String, Object?>{'message': 'engine closed'},
      },
      onSend: (EngineRequest request) {
        order.add('${request.module}.${request.operation}');
      },
    );
    await engine.initialize();
    addTearDown(engine.shutdown);

    final updated = await RatingService.rate(
      engine: engine,
      postId: 'discovery-post-2',
      agreement: 0.5,
      quality: 0.8,
    );

    expect(updated, isEmpty);
    expect(order, <String>['post.fetchById', 'rating.rate'],
        reason: 'a failed preflight must not swallow the op');
  });
}
