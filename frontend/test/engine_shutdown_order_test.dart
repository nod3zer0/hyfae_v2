// The logout-ordering pin: the engine stops BEFORE the event bridge closes.
// The Go side's teardown drains every event goroutine while the callback is
// still live; closing the bridge first left a window where a late delivery
// called into a freed callback - the logout segfault on the Linux build.
// This test pins the order so no later edit can quietly swap it back.
import 'dart:async';
import 'dart:ffi';
import 'package:ffi/ffi.dart';

import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/ffi_hyfae_engine.dart';
import 'package:frontend/src/core/ffi/hyfae_bindings.dart';
import 'package:frontend/src/core/ffi/hyfae_event_bridge.dart';

class _RecordingBindings implements EngineBindingSurface {
  _RecordingBindings(this.log);

  final List<String> log;

  @override
  int init(String appName) => 0;

  @override
  int sendJson(String jsonPayload) => 0;

  @override
  void cancelRequest(int requestId) {}

  @override
  String? lastErrorJson() => null;

  @override
  void shutdown() => log.add('bindings.shutdown');

  @override
  int setEventCallback(
    Pointer<NativeFunction<HyEventCallbackNative>> callback,
  ) => 0;

  @override
  void freeString(Pointer<Utf8> pointer) {}
}

class _RecordingBridge implements EventBridgeLifecycle {
  _RecordingBridge(this.log);

  final List<String> log;

  @override
  Stream<EngineEvent> get stream => const Stream<EngineEvent>.empty();

  @override
  void start() => log.add('bridge.start');

  @override
  Future<void> close() async => log.add('bridge.close');
}

void main() {
  test(
    'shutdown() calls the native teardown before closing the bridge',
    () async {
      final List<String> log = <String>[];
      final FfiHyfaeEngine engine = FfiHyfaeEngine(
        bindings: _RecordingBindings(log),
        bridge: _RecordingBridge(log),
      );

      await engine.shutdown();

      expect(
        log,
        <String>['bindings.shutdown', 'bridge.close'],
        reason:
            'the native teardown must drain the event goroutines while the '
            'callback is still live; a bridge-first order is the segfault',
      );
    },
  );
}
