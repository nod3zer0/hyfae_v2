import 'dart:js_interop';

/// window.hyfaeWorkerBridge, or null when the glue is missing.
///
/// The glue contract (web/hyfae_bridge.js, loaded by index.html before
/// main.dart runs): it owns the hyfae Worker, the OPFS pre-open, and
/// the wasm bootstrap. See WasmHyfaeEngine for the Dart-side semantics
/// of each method.
@JS('hyfaeWorkerBridge')
external HyfaeWorkerBridge? get hyfaeWorkerBridge;

@JS()
extension type HyfaeWorkerBridge._(JSObject _) implements JSObject {
  /// Spawn (or reuse) the worker and run hy_init with the bridge's own
  /// config (OPFS DSN + persisted mnemonic). Resolves once hy_init
  /// returned and the worker answered.
  external JSPromise<InitResult> init();

  /// One hy_send_json round trip into the worker.
  external JSPromise<JSNumber> send(JSString json);

  /// hy_shutdown inside the worker.
  external JSPromise<JSAny?> shutdown();

  /// Persists the tag-suggestion model artifact (OPFS write) and
  /// hands the bytes to the engine through suggesthost.storeModel.
  /// Resolves once the worker confirms both landed. The payload is a
  /// JS Uint8Array.
  external JSPromise<JSAny?> writeModel(JSAny bytes);

  /// Whether the model artifact already sits in OPFS — the download
  /// prompt's decision input.
  external JSPromise<JSBoolean> modelStatus();

  /// ADR 0027: whether a NIP-07 provider (nos2x et al.) is present on
  /// this page. The settings toggle's enable input; read-only probe.
  external bool get nip07Available;

  /// ADR 0027: the persisted identity mode ("local" or "extension") —
  /// the settings toggle's current-state read.
  external JSPromise<JSString> identityMode();

  /// ADR 0027: selects the identity mode for the NEXT engine init.
  /// Persists beside (never over) the mnemonic. No effect on a running
  /// engine — identity is boot-time state.
  external JSPromise<JSAny?> setIdentityMode(JSString mode);

  /// The event sink: called with one JSON string per event. Assignable
  /// from Dart (WasmHyfaeEngine assigns it in initialize()).
  external set onEvent(JSFunction fn);
}

@JS()
extension type InitResult._(JSObject _) implements JSObject {
  /// hy_init's return code (0 = success).
  external int get status;

  /// The engine's own `hy_last_error_json` payload when [status] is nonzero
  /// (`{"stage":"store","message":"…"}`), null on success or when the loaded
  /// wasm predates the symbol. The glue forwards it without reading it -
  /// interpreting it is WasmHyfaeEngine's job, not the transport's.
  external String? get error;

  /// A freshly generated identity's mnemonic when the engine created
  /// one (ticket 03's hyfaeNewIdentityMnemonic global) — the bridge
  /// persists it to IndexedDB itself, and exposes it for tests.
  external String? get newMnemonic;
}
