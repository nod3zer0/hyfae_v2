import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/engine/engine_helper.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

void main() {
  test('sendQuery does not lose a response emitted synchronously within send()', () async {
    // engine.events is a broadcast stream, which never buffers for late
    // subscribers — MockHyfaeEngine.send() emits its response event
    // synchronously, so a helper that awaits send() before subscribing
    // would race the very event it's waiting for.
    final engine = MockHyfaeEngine(responses: {
      'identity.whoami': {'pubkey': 'abc', 'npub': 'npub1abc'},
    });

    final payload = await EngineHelper.sendQuery(
      engine: engine,
      module: BackendEndpoints.identityModule,
      operation: BackendEndpoints.identityWhoami,
    ).timeout(const Duration(seconds: 1));

    expect(payload, {'pubkey': 'abc', 'npub': 'npub1abc'});
  });

  test('sendQuery throws on an ack/empty response instead of returning empty data', () async {
    final engine = MockHyfaeEngine(responses: {});
    // No response registered for this key means MockHyfaeEngine's
    // fallback fires — 'ack' echoing the request's own empty payload.
    // sendQuery must reject that shape (ticket 35): handing callers an
    // empty map for a query turned the mock fallback into null-cast
    // crashes far from the real cause ("Null is not a subtype of type
    // String").
    await expectLater(
      EngineHelper.sendQuery(
        engine: engine,
        module: 'unknown',
        operation: 'op',
      ).timeout(const Duration(seconds: 1)),
      throwsA(isA<Exception>()),
    );
  });
}
