import 'package:flutter/foundation.dart';

import 'package:frontend/src/core/ffi/engine_factory_stub.dart' as engine_factory;
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

class AppBootstrap {
  const AppBootstrap({required this.engine, required this.usingMockEngine});

  final HyfaeEngine engine;

  /// True when the real engine failed to load and the app is running
  /// on the mock engine — a degraded mode the UI must not present as a
  /// working node (ticket 35: a silently-mocked build is why the mobile
  /// app crashed on a null identity instead of reporting the missing
  /// .so).
  final bool usingMockEngine;
}

Future<AppBootstrap> bootstrapApp() async {
  try {
    final engine = await engine_factory.createEngine();
    return AppBootstrap(engine: engine, usingMockEngine: false);
  } catch (err) {
    // Loud, not silent: the mock engine answers every unknown request
    // with an empty ack, which downstream turns into null-cast crashes
    // far from the real cause. Log the load failure so it shows up in
    // adb logcat / flutter run output, then keep the app running in a
    // degraded mode the UI can label. debugPrint, not stderr.writeln:
    // this file compiles for web too, where dart:io's stderr throws
    // UnsupportedError — which would escape this catch and white-screen
    // the app in exactly the load-failure case it exists to handle.
    debugPrint(
      'hyfae: real engine failed to load ($err) — falling back to the '
      'MOCK engine; every module call will fail. On native the .so is '
      'missing or unbuildable (run the backend Makefile copy targets); '
      'on web hyfae_bridge.js or the wasm module failed to load.',
    );
    final MockHyfaeEngine mockEngine = MockHyfaeEngine();
    await mockEngine.initialize();
    return AppBootstrap(engine: mockEngine, usingMockEngine: true);
  }
}
