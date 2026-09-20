import 'dart:io';

import 'package:frontend/src/core/ffi/hyfae_bindings.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:frontend/src/core/ffi/hyfae_loader.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

class AppBootstrap {
  const AppBootstrap({required this.engine, required this.usingMockEngine});

  final HyfaeEngine engine;

  /// True when the native library failed to load and the app is running
  /// on the mock engine — a degraded mode the UI must not present as a
  /// working node (ticket 35: a silently-mocked build is why the mobile
  /// app crashed on a null identity instead of reporting the missing
  /// .so).
  final bool usingMockEngine;
}

Future<AppBootstrap> bootstrapApp() async {
  HyfaeEngine engine;
  try {
    final HyfaeLibraryLoader loader = const HyfaeLibraryLoader();
    final HyfaeBindings bindings = HyfaeBindings(loader.load());
    final FfiHyfaeEngine ffiEngine = FfiHyfaeEngine(bindings: bindings);
    await ffiEngine.initialize();
    engine = ffiEngine;
    return AppBootstrap(engine: engine, usingMockEngine: false);
  } catch (err) {
    // Loud, not silent: the mock engine answers every unknown request
    // with an empty ack, which downstream turns into null-cast crashes
    // far from the real cause. Log the load failure so it shows up in
    // adb logcat / flutter run output, then keep the app running in a
    // degraded mode the UI can label.
    stderr.writeln(
      'hyfae: native engine failed to load ($err) — falling back to the '
      'MOCK engine; every module call will fail. The .so is missing or '
      'unbuildable for this platform (run the backend Makefile copy '
      'targets).',
    );
    final MockHyfaeEngine mockEngine = MockHyfaeEngine();
    await mockEngine.initialize();
    engine = mockEngine;
    return AppBootstrap(engine: engine, usingMockEngine: true);
  }
}
