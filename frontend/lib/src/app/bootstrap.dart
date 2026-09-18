import 'package:frontend/src/core/ffi/hyfae_bindings.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:frontend/src/core/ffi/hyfae_loader.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

class AppBootstrap {
  const AppBootstrap({required this.engine});

  final HyfaeEngine engine;
}

Future<AppBootstrap> bootstrapApp() async {
  HyfaeEngine engine;
  try {
    final HyfaeLibraryLoader loader = const HyfaeLibraryLoader();
    final HyfaeBindings bindings = HyfaeBindings(loader.load());
    final FfiHyfaeEngine ffiEngine = FfiHyfaeEngine(bindings: bindings);
    await ffiEngine.initialize();
    engine = ffiEngine;
  } catch (_) {
    final MockHyfaeEngine mockEngine = MockHyfaeEngine();
    await mockEngine.initialize();
    engine = mockEngine;
  }

  return AppBootstrap(engine: engine);
}
