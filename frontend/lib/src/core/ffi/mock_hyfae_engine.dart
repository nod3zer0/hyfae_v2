import 'dart:async';

import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';

class MockHyfaeEngine implements HyfaeEngine {
  MockHyfaeEngine({
    Map<String, Map<String, Object?>>? responses,
    void Function(EngineRequest request)? onSend,
  })  : _responses = responses ?? const {},
        _onSend = onSend;

  final Map<String, Map<String, Object?>> _responses;
  final void Function(EngineRequest request)? _onSend;

  final StreamController<EngineEvent> _controller =
      StreamController<EngineEvent>.broadcast();

  @override
  Stream<EngineEvent> get events => _controller.stream;

  /// Injects an engine-initiated event (a `notification`, in practice) as
  /// if the FFI callback had delivered it — the test-side stand-in for
  /// the push path built in ticket 32.
  void emit(EngineEvent event) => _controller.add(event);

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
    _onSend?.call(request);
    final key = '${request.module}.${request.operation}';
    final response = _responses[key];

    if (response != null) {
      _controller.add(
        EngineEvent(
          type: 'result',
          module: request.module,
          operation: request.operation,
          requestId: request.requestId,
          payload: response,
        ),
      );
    } else {
      _controller.add(
        EngineEvent(
          type: 'ack',
          module: request.module,
          operation: request.operation,
          requestId: request.requestId,
          payload: request.payload,
        ),
      );
    }
    return 0;
  }

  @override
  Future<void> shutdown() async {
    await _controller.close();
  }
}
