import 'dart:convert';
import 'dart:io';

import 'package:path_provider/path_provider.dart';
import 'package:frontend/shared/utils/model_artifact.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/hyfae_bindings.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:frontend/src/core/ffi/hyfae_event_bridge.dart';

/// The native tier's HyfaeEngine implementation: the cgo library loaded
/// through dart:ffi (HyfaeLibraryLoader picks the file per platform)
/// and driven with the seven hy_* symbols. Web builds never see this
/// file — engine_factory_stub.dart's conditional import keeps
/// dart:ffi out of the web compile entirely.
class FfiHyfaeEngine implements HyfaeEngine {
  FfiHyfaeEngine({
    required HyfaeBindings bindings,
    this.account = BootRequest.unlockExisting,
  }) : _bindings = bindings,
       _eventBridge = HyfaeEventBridge(bindings);

  final HyfaeBindings _bindings;
  final HyfaeEventBridge _eventBridge;

  /// What this boot does with the device's key. Native reads the sealed file
  /// itself (`DataDir/identity.sealed.json`, written by the Go side), so
  /// unlike the browser tier the only thing to hand over is the passphrase and
  /// the two flags that say what to do with it.
  final BootRequest account;

  @override
  Stream<EngineEvent> get events => _eventBridge.stream;

  @override
  Future<void> initialize() async {
    final dir = await getApplicationDocumentsDirectory();
    // The tag-suggestion model artifact rides the app bundle and lands
    // in DataDir before hy_init, so the engine's suggestHost finds it
    // at registration (tag-suggestion ticket 02's desktop delivery).
    await ensureModelArtifact(dir.path);
    // The node DB is per account (multi-account tickets 01-04): once the
    // picker named an account, the DSN is named too, spelled here rather than
    // left to the engine's default so the plan lives on the tier that made
    // the choice. The default in engine.go computes the same path after the
    // account opens and remains the answer for a create or a restore, where
    // no host can know the key beforehand.
    final String? dbDsn =
        account.accountPubkey8.isEmpty
            ? null
            : '${dir.path}${Platform.pathSeparator}${account.accountPubkey8}'
                '${Platform.pathSeparator}hyfae_v3.db';
    final config = jsonEncode(<String, Object?>{
      'dataDir': dir.path,
      if (dbDsn != null) 'dbDsn': dbDsn,
      ...account.toJson(),
    });
    final int status = _bindings.init(config);
    if (status != 0) {
      // The status says a boot failed; the engine's own message says why.
      // A nonzero hy_init used to mean a process that closed (InitEngine
      // called log.Fatalf), so this throw is what turns that into a screen
      // (user-testing ticket 01).
      //
      // The event bridge is NOT started: nothing is pumping events on a node
      // that never booted, and a callback registered against it would be a
      // subscription that never resolves.
      throw EngineInitException.fromJson(_bindings.lastErrorJson());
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
