import 'dart:ffi';
import 'dart:convert';
import 'dart:async';

import 'package:ffi/ffi.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/hyfae_bindings.dart';

/// Callback type the Go backend will invoke on every outgoing event.
///
/// C signature exposed by the backend:
///   int hy_set_event_callback(void (*callback)(const char* event_json))
typedef _EventCallbackNative = Void Function(Pointer<Utf8>);

/// Pushes events from the Go engine straight into the Dart [Stream]
/// using [NativeCallable.listener] — zero added latency, no polling timer.
///
/// [NativeCallable.listener] is thread-safe: the Go runtime can invoke the
/// callback from any goroutine-bound OS thread. Dart posts the call onto the
/// owning isolate's event loop automatically.
///
/// **Memory note**: the pointer passed to [_onNativeEvent] is owned by
/// Dart after the callback — the code below frees it with
/// `hy_free_string` once the bytes are copied (the Go side's own
/// contract, main.go: "Dart will call hy_free_string when it's done
/// copying"). The pointer is NOT owned by the Go CGo runtime.
class HyfaeEventBridge {
  HyfaeEventBridge(this._bindings);

  final HyfaeBindings _bindings;

  final StreamController<EngineEvent> _controller =
      StreamController<EngineEvent>.broadcast();

  /// Must be kept alive for as long as we want to receive callbacks.
  /// Closing it de-registers the Dart side; the Go side will crash if it
  /// still tries to call an invalidated pointer.
  NativeCallable<_EventCallbackNative>? _nativeCallable;

  Stream<EngineEvent> get stream => _controller.stream;

  /// Register the native callback with the engine.
  /// Must be called once after [HyfaeEngine.initialize].
  void start() {
    if (_nativeCallable != null) return; // idempotent

    _nativeCallable = NativeCallable<_EventCallbackNative>.listener(
      _onNativeEvent,
    );

    // Pass the function pointer to Go. Returns 0 on success.
    final int status = _bindings.setEventCallback(
      _nativeCallable!.nativeFunction,
    );
    if (status != 0) {
      _nativeCallable?.close();
      _nativeCallable = null;
      throw StateError('hy_set_event_callback failed with status: $status');
    }
  }

  void stop() {
    _nativeCallable?.close();
    _nativeCallable = null;
  }

  Future<void> close() async {
    stop();
    await _controller.close();
  }

  // ----- private -----

  void _onNativeEvent(Pointer<Utf8> ptr) {
    if (_controller.isClosed) return;

    final String rawJson = ptr.toDartString();
    _bindings.freeString(ptr);

    try {
      final Map<String, Object?> decoded =
          (jsonDecode(rawJson) as Map).cast<String, Object?>();
      _controller.add(EngineEvent.fromJson(decoded));
    } on Object catch (error, stackTrace) {
      _controller.add(
        EngineEvent(
          type: 'decode_error',
          module: 'core',
          operation: 'event_callback',
          payload: <String, Object?>{
            'raw': rawJson,
            'error': error.toString(),
            'stack': stackTrace.toString(),
          },
        ),
      );
    }
  }
}
