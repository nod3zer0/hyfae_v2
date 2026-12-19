import 'dart:async';
import '../contracts/backend_endpoints.dart';
import 'dart:convert';
import 'dart:js_interop';

import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:frontend/src/core/ffi/hyfae_worker_bridge.dart';

/// The browser tier's HyfaeEngine implementation: same wire contract as
/// [FfiHyfaeEngine] (EngineRequest/EngineEvent JSON envelopes, same
/// module/operation vocabulary), different transport — the Go engine
/// runs as a wasm module inside a dedicated Worker (OPFS sync access
/// handles are Worker-only), and this class talks to it through the
/// hyfaeWorkerBridge JS glue (web/hyfae_bridge.js), which owns the
/// Worker, the OPFS pre-open, and the wasm bootstrap.
///
/// See hyfae_worker_bridge.dart for the glue's method contract.
class WasmHyfaeEngine implements HyfaeEngine, HyfaeRequestCancellation {
  WasmHyfaeEngine({this.account = BootRequest.unlockExisting});

  /// What this boot does with the browser's sealed key. The envelope itself is
  /// NOT passed from here: `hy_init` is synchronous and a worker blocked inside
  /// a Go call cannot await its own IndexedDB, so the JS host reads the blob
  /// before init and writes back whatever a create returns (ADR 0037). This
  /// side supplies the passphrase and the two flags.
  final BootRequest account;

  final StreamController<EngineEvent> _controller =
      StreamController<EngineEvent>.broadcast();

  bool _initialized = false;

  @override
  Stream<EngineEvent> get events => _controller.stream;

  @override
  Future<void> initialize() async {
    if (_initialized) return;

    // The bridge is installed by web/hyfae_bridge.js (loaded from
    // index.html before main.dart runs). Its absence is a wiring bug,
    // not a runtime condition — fail loud.
    final bridge = hyfaeWorkerBridge;
    if (bridge == null) {
      throw StateError(
        'hyfaeWorkerBridge is not installed — web/hyfae_bridge.js is '
        'missing from the page or failed to load.',
      );
    }

    // Ticket 05's shape: the bridge pre-loads this browser's sealed envelope
    // from IndexedDB itself and writes back whatever a create returns, so what
    // crosses here is the credential half of the boot and nothing else — the
    // passphrase, the create flag, and whatever the reader arrived with to be
    // adopted (a typed phrase, or since ticket 01 an encrypted backup plus its
    // own password). The same division as native, where DataDir is
    // path_provider's business and the sealed file is the Go side's. An import
    // seals a new envelope like a create does, so the write-back path is not new
    // here; only what it seals is.
    // Bridge-side refusals arrive as a rejected promise, not a ready status:
    // the async-only half of the handshake (the NIP-07 extension's pubkey,
    // resolved on the main thread before hy_init) fails up there when the
    // extension is absent, or answers a different key than the marker slot the
    // picker named. Those refusals carry an actionable message and are boot
    // failures, so they surface as EngineInitException - the alternative,
    // letting the rejection fall through to bootstrap's generic catch, shows
    // the "mock engine" banner over a library that loaded fine. The bridge
    // prefixes its own refusals with "[hyfae]"; a rejection without that mark
    // (the worker script itself missing) keeps its old meaning - a load
    // failure - and is rethrown.
    final InitResult result;
    try {
      result = await bridge
          .init(
            account.passphrase.toJS,
            account.createAccount,
            (account.restoreMnemonic ?? '').toJS,
            (account.ncryptsec ?? '').toJS,
            (account.ncryptsecPassword ?? '').toJS,
            // The picker's answer (multi-account ticket 03): which of this
            // browser's slot records the boot opens. "" keeps the one-account
            // habit — a single-account browser boots without knowing a pubkey.
            account.accountPubkey.toJS,
            // And the fourth way in (auth-login ticket 03): open the key the
            // browser extension holds. The glue resolves the pubkey before
            // hy_init, which is why a refusal to answer arrives here as a
            // rejection rather than as a status, and why the sentence about it
            // belongs to the gate rather than to this call.
            account.extensionAccount,
            // And the ask beside the passphrase (ADR 0044): this browser may
            // keep it, wrapped, so the next load does not ask. The glue decides
            // what that can mean here and acts on it only after the boot
            // succeeds; the reader agreed to it at an unticked box on the gate.
            account.keepSignedIn,
            // A boot that joins a relay-less world (demo-account ticket 07):
            // the engine pre-seeds off-verdicts instead of rediscovering that
            // every seed relay is dead, per the demo demoSeeding the store.
            account.disableBootstrapRelays,
            account.mediaHttpAllowPrivate,
            account.anonymous,
          )
          .toDart;
    } on Object catch (err) {
      if (!'$err'.contains('[hyfae]')) rethrow;
      throw EngineInitException(stage: 'identity', message: '$err');
    }
    if (result.status != 0) {
      // Same contract as FfiHyfaeEngine: the status is the fact, the
      // engine's own message the reason, and both reach the UI as one typed
      // failure (user-testing ticket 01). Thrown BEFORE `onEvent` is wired
      // and before `_initialized` flips, so a node that never booted never
      // looks live to the rest of the app.
      throw EngineInitException.fromJson(result.error);
    }

    bridge.onEvent = ((JSString json) {
      _deliver(json.toDart);
    }).toJS;

    _initialized = true;
  }

  @override
  Future<int> send(EngineRequest request) async {
    if (!_initialized) {
      throw StateError('WasmHyfaeEngine.send before initialize()');
    }
    final String payload = jsonEncode(request.toJson());
    return (await hyfaeWorkerBridge!.send(payload.toJS).toDart).toDartInt;
  }

  @override
  Future<void> cancelRequest(int requestId) async {
    if (!_initialized) return;
    await hyfaeWorkerBridge!.cancelRequest(requestId).toDart;
  }

  @override
  Future<void> shutdown() async {
    if (!_initialized) return;
    await hyfaeWorkerBridge!.shutdown().toDart;
    // Close the broadcast controller so subscribers' stream-done futures
    // resolve and pending listener callbacks are released — shutdown
    // that leaves the stream open leaks every provider still holding
    // a subscription. _deliver's isClosed guard covers events racing
    // this close.
    await _controller.close();
    _initialized = false;
  }

  void _deliver(String rawJson) {
    if (_controller.isClosed) return;
    try {
      final Map<String, Object?> decoded = (jsonDecode(rawJson) as Map)
          .cast<String, Object?>();
      _controller.add(EngineEvent.fromJson(decoded));
    } on Object catch (error, stackTrace) {
      _controller.add(
        EngineEvent(
          type: 'decode_error',
          module: BackendEndpoints.transportEventsModule,
          operation: BackendEndpoints.transportEventCallback,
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
