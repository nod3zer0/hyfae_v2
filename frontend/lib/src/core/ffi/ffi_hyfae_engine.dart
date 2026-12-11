import 'dart:convert';
import 'dart:io';

import 'package:path_provider/path_provider.dart';
import 'package:frontend/shared/utils/model_artifact.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/hyfae_bindings.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:frontend/src/core/ffi/hyfae_event_bridge.dart';

/// Whether this build asks the engine for verbose log forwarding.
///
/// A compile-time define, not a runtime setting, so that "off at boot" is the
/// build's property rather than a value that could arrive from storage:
/// `flutter run --dart-define=HYF_VERBOSE=true` is how a developer turns it on
/// for one session, and every other binary - including a debug build - sends
/// nothing. The engine side is a second gate: the field is only honoured by an
/// engine compiled with `-tags hyfdebug`.
const bool _verboseLoggingRequested = bool.fromEnvironment('HYF_VERBOSE');

/// The native tier's HyfaeEngine implementation: the cgo library loaded
/// through dart:ffi (HyfaeLibraryLoader picks the file per platform)
/// and driven with the seven hy_* symbols. Web builds never see this
/// file — engine_factory_stub.dart's conditional import keeps
/// dart:ffi out of the web compile entirely.
class FfiHyfaeEngine implements HyfaeEngine, HyfaeRequestCancellation {
  FfiHyfaeEngine({
    required EngineBindingSurface bindings,
    EventBridgeLifecycle? bridge,
    this.account = BootRequest.unlockExisting,
  }) : _bindings = bindings,
       _eventBridge = bridge ?? HyfaeEventBridge(bindings);

  final EngineBindingSurface _bindings;
  final EventBridgeLifecycle _eventBridge;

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
    final String? dbDsn = account.accountPubkey8.isEmpty
        ? null
        : '${dir.path}${Platform.pathSeparator}${account.accountPubkey8}'
              '${Platform.pathSeparator}hyfae_v3.db';
    final config = jsonEncode(<String, Object?>{
      'dataDir': dir.path,
      if (dbDsn != null) 'dbDsn': dbDsn,
      // The verbose switch (relays-as-trackers ticket 08): sent only when this
      // build was compiled with --dart-define=HYF_VERBOSE=true, so a normal
      // run - `flutter run` included - sends no field at all and the engine
      // boots with the narrow sink. Even with the define the field is a
      // request: only an engine built with `-tags hyfdebug` can honour it, and
      // the one that cannot says so on the Diagnostics screen instead of
      // leaving the developer reading an empty buffer as an empty log.
      if (_verboseLoggingRequested) 'verboseLogging': true,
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
  Future<void> cancelRequest(int requestId) async {
    _bindings.cancelRequest(requestId);
  }

  @override
  Future<void> shutdown() async {
    // The engine stops BEFORE the event bridge closes: the Go side's
    // teardown drains every event goroutine while the callback is still
    // live, and closing the bridge first left a window where a late
    // delivery called into a freed callback - the logout segfault on the
    // Linux build. The bridge close is the last step, after hy_shutdown
    // has returned and nothing on the Go side can fire anymore.
    _bindings.shutdown();
    await _eventBridge.close();
  }
}
