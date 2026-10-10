import 'dart:convert';

import 'package:path_provider/path_provider.dart';
import 'package:frontend/shared/utils/model_artifact.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/hyfae_bindings.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:frontend/src/core/ffi/hyfae_event_bridge.dart';

/// The native tier's HyfaeEngine implementation: the cgo library loaded
/// through dart:ffi (HyfaeLibraryLoader picks the file per platform)
/// and driven with the six hy_* symbols. Web builds never see this
/// file — engine_factory_stub.dart's conditional import keeps
/// dart:ffi out of the web compile entirely.
class FfiHyfaeEngine implements HyfaeEngine {
  FfiHyfaeEngine({required HyfaeBindings bindings})
    : _bindings = bindings,
      _eventBridge = HyfaeEventBridge(bindings);

  final HyfaeBindings _bindings;
  final HyfaeEventBridge _eventBridge;

  @override
  Stream<EngineEvent> get events => _eventBridge.stream;

  @override
  Future<void> initialize() async {
    final dir = await getApplicationDocumentsDirectory();
    // The tag-suggestion model artifact rides the app bundle and lands
    // in DataDir before hy_init, so the engine's suggestHost finds it
    // at registration (tag-suggestion ticket 02's desktop delivery).
    await ensureModelArtifact(dir.path);
    final config = jsonEncode({'dataDir': dir.path});
    final int status = _bindings.init(config);
    if (status != 0) {
      throw StateError('hy_init failed with status: $status');
    }
    _eventBridge.start();
  }

  @override
  Future<int> send(EngineRequest request) async {
    final String payload = jsonEncode(request.toJson());
    return _bindings.sendJson(payload);
  }

  @override
  Future<void> shutdown() async {
    await _eventBridge.close();
    _bindings.shutdown();
  }
}
