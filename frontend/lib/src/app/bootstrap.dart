import 'package:frontend/src/core/ffi/hyfae_bindings.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:frontend/src/core/ffi/hyfae_loader.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';
import 'package:frontend/src/module_host/module_descriptor.dart';
import 'package:frontend/src/module_host/module_registry.dart';
import 'package:frontend/src/modules/reddit/reddit_module.dart';
import 'package:frontend/src/modules/stories/stories_module.dart';
import 'package:frontend/src/modules/twitter/twitter_module.dart';
import 'package:frontend/src/modules/wiki/wiki_module.dart';

class AppBootstrap {
  const AppBootstrap({required this.engine, required this.registry});

  final HyfaeEngine engine;
  final ModuleRegistry registry;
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

  final List<ModuleDescriptor> modules = <ModuleDescriptor>[
    createStoriesModule(),
    createTwitterModule(),
    createRedditModule(),
    createWikiModule(),
  ];

  return AppBootstrap(engine: engine, registry: ModuleRegistry(modules));
}
