import 'dart:convert';

import 'package:path_provider/path_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/hyfae_bindings.dart';
import 'package:frontend/src/core/ffi/hyfae_event_bridge.dart';

abstract class HyfaeEngine {
  Stream<EngineEvent> get events;

  Future<void> initialize();

  Future<void> shutdown();

  Future<int> send(EngineRequest request);
}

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
