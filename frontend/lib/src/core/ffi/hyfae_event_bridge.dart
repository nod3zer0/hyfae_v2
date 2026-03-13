import 'dart:async';
import 'dart:convert';

import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/hyfae_bindings.dart';

class HyfaeEventBridge {
  HyfaeEventBridge(
    this._bindings, {
    Duration pollInterval = const Duration(milliseconds: 120),
    int maxEventsPerTick = 64,
  }) : _pollInterval = pollInterval,
       _maxEventsPerTick = maxEventsPerTick;

  final HyfaeBindings _bindings;
  final Duration _pollInterval;
  final int _maxEventsPerTick;
  final StreamController<EngineEvent> _controller =
      StreamController<EngineEvent>.broadcast();
  Timer? _timer;
  bool _draining = false;

  Stream<EngineEvent> get stream => _controller.stream;

  void start() {
    _timer ??= Timer.periodic(_pollInterval, (_) => _drainEvents());
  }

  void stop() {
    _timer?.cancel();
    _timer = null;
  }

  Future<void> close() async {
    stop();
    await _controller.close();
  }

  void _drainEvents() {
    if (_draining || _controller.isClosed) {
      return;
    }

    _draining = true;
    int processed = 0;

    while (processed < _maxEventsPerTick) {
      final String? eventJson = _bindings.pollEventJson();
      if (eventJson == null || eventJson.isEmpty) {
        break;
      }

      try {
        final Map<String, Object?> decoded = (jsonDecode(eventJson) as Map)
            .cast<String, Object?>();
        _controller.add(EngineEvent.fromJson(decoded));
      } on Object catch (error, stackTrace) {
        _controller.add(
          EngineEvent(
            type: 'decode_error',
            module: 'core',
            operation: 'poll_event',
            payload: <String, Object?>{
              'raw': eventJson,
              'error': error.toString(),
              'stack': stackTrace.toString(),
            },
          ),
        );
      }

      processed++;
    }

    _draining = false;

    // If we hit the per-tick cap, continue draining soon without waiting for
    // the next timer tick to reduce burst latency while avoiding long
    // synchronous loops on the UI isolate.
    if (processed >= _maxEventsPerTick) {
      scheduleMicrotask(_drainEvents);
    }
  }
}
