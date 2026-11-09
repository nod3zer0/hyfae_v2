import 'dart:async';

import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';

class MockHyfaeEngine implements HyfaeEngine {
  MockHyfaeEngine({
    Map<String, Map<String, Object?>>? responses,
    Map<String, Map<String, Object?>>? failures,
    void Function(EngineRequest request)? onSend,
    List<String> activeInterests = const <String>[],
  })  : _responses = responses ?? const {},
        _failures = failures ?? const {},
        _onSend = onSend,
        _activeInterests = List<String>.of(activeInterests);

  final Map<String, Map<String, Object?>> _responses;
  final List<String> _activeInterests;

  /// Persisted only by this fake backend instance. Reusing the instance across
  /// provider containers models an application restart without making
  /// SharedPreferences a second subscription store.
  List<String> get activeInterests => List<String>.unmodifiable(_activeInterests);

  /// Requests to fail: keyed `'module.operation'`, the value is the
  /// error event's payload. Without this the mock could only ever
  /// answer success, leaving every failure path in the providers
  /// (optimistic reverts, load-failure fallbacks) untestable.
  final Map<String, Map<String, Object?>> _failures;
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

    // Failures take precedence over responses: a request both mapped
    // would otherwise answer whichever the map lookup found first, and
    // the failure contract is what the tests keyed on.
    final Map<String, Object?>? failure = _failures[key];
    if (failure != null) {
      _controller.add(
        EngineEvent(
          type: 'error',
          module: request.module,
          operation: request.operation,
          requestId: request.requestId,
          payload: failure,
        ),
      );
      return 0;
    }

    Map<String, Object?>? response = _responses[key];
    if (key == 'retention.interest.set') {
      _activeInterests
        ..clear()
        ..addAll(List<Object?>.from(request.payload['tags'] as List<Object?>? ?? const <Object?>[])
            .map((Object? tag) => tag.toString()));
      response ??= <String, Object?>{
        'tags': activeInterests,
        'planId': 'mock-retention-plan',
      };
    } else if (key == 'retention.interest.get') {
      response ??= <String, Object?>{
        'rows': _activeInterests
            .map((String tag) => <String, Object?>{
                  'scope': 'exact-tag:$tag',
                  'kind': 'exact-tag',
                  'value': tag,
                  'subscribed': true,
                  'updatedAt': 1,
                  'lastActivity': 1,
                })
            .toList(growable: false),
        'sources': 'mock backend active-interest registry',
      };
    }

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
