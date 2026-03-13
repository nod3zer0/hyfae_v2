import 'dart:async';

import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';

class MockHyfaeEngine implements HyfaeEngine {
  final StreamController<EngineEvent> _controller =
      StreamController<EngineEvent>.broadcast();

  @override
  Stream<EngineEvent> get events => _controller.stream;

  @override
  Future<void> initialize() async {
    _controller.add(
      const EngineEvent(
        type: 'engine_ready',
        module: 'core',
        operation: 'initialize',
        payload: <String, Object?>{'mode': 'mock'},
      ),
    );
  }

  @override
  Future<int> send(EngineRequest request) async {
    _controller.add(
      EngineEvent(
        type: 'ack',
        module: request.module,
        operation: request.operation,
        requestId: request.requestId,
        payload: request.payload,
      ),
    );
    return 0;
  }

  @override
  Future<void> shutdown() async {
    await _controller.close();
  }
}
