import 'dart:ffi';

import 'package:ffi/ffi.dart';

// ── init ──────────────────────────────────────────────────────────────────────
typedef _HyInitNative = Int32 Function(Pointer<Utf8>);
typedef _HyInitDart = int Function(Pointer<Utf8>);

// ── send ──────────────────────────────────────────────────────────────────────
typedef _HySendJsonNative = Int32 Function(Pointer<Utf8>);
typedef _HySendJsonDart = int Function(Pointer<Utf8>);

// ── request cancellation ──────────────────────────────────────────────────────
typedef _HyCancelRequestNative = Void Function(Int32);
typedef _HyCancelRequestDart = void Function(int);

// ── callback registration ─────────────────────────────────────────────────────
// C signature: int hy_set_event_callback(void (*callback)(const char* json))
typedef _HyEventCallbackNative = Void Function(Pointer<Utf8>);

// The public spelling: the FFI surface class exposes the callback type in
// its API, so the native signature carries a public name too.
typedef HyEventCallbackNative = _HyEventCallbackNative;
typedef _HySetEventCallbackNative =
    Int32 Function(Pointer<NativeFunction<_HyEventCallbackNative>>);
typedef _HySetEventCallbackDart =
    int Function(Pointer<NativeFunction<_HyEventCallbackNative>>);

// ── poll (kept for compatibility / debugging only) ────────────────────────────

// ── last init failure ─────────────────────────────────────────────────────────
typedef _HyLastErrorJsonNative = Pointer<Utf8> Function();
typedef _HyLastErrorJsonDart = Pointer<Utf8> Function();

// ── locked account listing (multi-account ticket 04) ──────────────────────────
typedef _HySlotsJsonNative = Pointer<Utf8> Function(Pointer<Utf8>);
typedef _HySlotsJsonDart = Pointer<Utf8> Function(Pointer<Utf8>);

// ── one-tap demo account (demo-account ticket 03) ─────────────────────────────
typedef _HyDemoSeedNative = Pointer<Utf8> Function(Pointer<Utf8>);
typedef _HyDemoSeedDart = Pointer<Utf8> Function(Pointer<Utf8>);

// ── local account deletion ────────────────────────────────────────────────────
typedef _HyDeleteAccountJsonNative = Pointer<Utf8> Function(Pointer<Utf8>);
typedef _HyDeleteAccountJsonDart = Pointer<Utf8> Function(Pointer<Utf8>);

// ── free ──────────────────────────────────────────────────────────────────────
typedef _HyFreeStringNative = Void Function(Pointer<Utf8>);
typedef _HyFreeStringDart = void Function(Pointer<Utf8>);

// ── shutdown ──────────────────────────────────────────────────────────────────
typedef _HyShutdownNative = Void Function();
typedef _HyShutdownDart = void Function();

/// The binding surface the engine's lifecycle reads (init, send, the last
/// error, the teardown). The logout-ordering test records calls through
/// this interface instead of dragging the FFI into a widget test; the
/// production bindings implement it directly.
abstract interface class EngineBindingSurface {
  int init(String appName);
  int sendJson(String jsonPayload);
  void cancelRequest(int requestId);
  String? lastErrorJson();
  void shutdown();
  int setEventCallback(Pointer<NativeFunction<HyEventCallbackNative>> callback);
  void freeString(Pointer<Utf8> pointer);
}

class HyfaeBindings implements EngineBindingSurface {
  HyfaeBindings(DynamicLibrary library)
    : _hyInit = library.lookupFunction<_HyInitNative, _HyInitDart>('hy_init'),
      _hySendJson = library.lookupFunction<_HySendJsonNative, _HySendJsonDart>(
        'hy_send_json',
      ),
      _hyCancelRequest = library
          .lookupFunction<_HyCancelRequestNative, _HyCancelRequestDart>(
            'hy_cancel_request',
          ),
      _hySetEventCallback = library
          .lookupFunction<_HySetEventCallbackNative, _HySetEventCallbackDart>(
            'hy_set_event_callback',
          ),
      _hyFreeString = library
          .lookupFunction<_HyFreeStringNative, _HyFreeStringDart>(
            'hy_free_string',
          ),
      _hyShutdown = library.lookupFunction<_HyShutdownNative, _HyShutdownDart>(
        'hy_shutdown',
      ),
      _hyLastErrorJson = _lookupLastErrorJson(library),
      _hySlotsJson = _lookupSlotsJson(library),
      _hyDemoSeed = _lookupDemoSeed(library),
      _hyDeleteAccount = library
          .lookupFunction<_HyDeleteAccountJsonNative, _HyDeleteAccountJsonDart>(
            'hy_delete_account_json',
          );

  final _HyInitDart _hyInit;
  final _HySendJsonDart _hySendJson;
  final _HyCancelRequestDart _hyCancelRequest;
  final _HySetEventCallbackDart _hySetEventCallback;
  final _HyFreeStringDart _hyFreeString;
  final _HyShutdownDart _hyShutdown;

  /// Null when the loaded library predates the symbol. Looked up defensively
  /// rather than demanded: the native library is a separate build artifact
  /// from this Dart tree (the Makefile copy targets build it, `make wasm`
  /// builds the browser one), so a checkout at HEAD can legitimately load an
  /// older `.so`. A hard lookup would throw while constructing the bindings
  /// and take the whole engine load down, turning "init failed, and here is
  /// why" into "the library is missing" - the confusion the symbol exists to
  /// remove. Absent means "no message", which is all an older library knows.
  final _HyLastErrorJsonDart? _hyLastErrorJson;

  static _HyLastErrorJsonDart? _lookupLastErrorJson(DynamicLibrary library) {
    try {
      return library
          .lookupFunction<_HyLastErrorJsonNative, _HyLastErrorJsonDart>(
            'hy_last_error_json',
          );
    } on Object {
      return null;
    }
  }

  /// Null when the loaded library predates the slot listing (a build from
  /// before multi-account ticket 02). Same defensive lookup as
  /// [_hyLastErrorJson], and absent means the same answer the picker gives a
  /// store it cannot read: no list, so the gate falls back to the plain pass-
  /// phrase form instead of crashing on a symbol an older .so never had.
  final _HySlotsJsonDart? _hySlotsJson;

  static _HySlotsJsonDart? _lookupSlotsJson(DynamicLibrary library) {
    try {
      return library.lookupFunction<_HySlotsJsonNative, _HySlotsJsonDart>(
        'hy_slots_json',
      );
    } on Object {
      return null;
    }
  }

  /// Null when the loaded library predates the demo seed (a build from before
  /// demo-account ticket 03). Same defensive lookup as [_hyLastErrorJson]:
  /// the row the seam offers is hidden rather than the engine load failing,
  /// so an older `.so` keeps every account surface it already had.
  final _HyDemoSeedDart? _hyDemoSeed;

  /// The matching engine build's account-deletion operation. Required rather
  /// than optional: storage formats and exports move together in this tree.
  final _HyDeleteAccountJsonDart _hyDeleteAccount;

  static _HyDemoSeedDart? _lookupDemoSeed(DynamicLibrary library) {
    try {
      return library.lookupFunction<_HyDemoSeedNative, _HyDemoSeedDart>(
        'hy_demo_seed',
      );
    } on Object {
      return null;
    }
  }

  // ── Public API ──────────────────────────────────────────────────────────────

  @override
  int init(String appName) {
    final Pointer<Utf8> ptr = appName.toNativeUtf8();
    try {
      return _hyInit(ptr);
    } finally {
      malloc.free(ptr);
    }
  }

  @override
  int sendJson(String jsonPayload) {
    final Pointer<Utf8> ptr = jsonPayload.toNativeUtf8();
    try {
      return _hySendJson(ptr);
    } finally {
      malloc.free(ptr);
    }
  }

  @override
  void cancelRequest(int requestId) {
    _hyCancelRequest(requestId);
  }

  /// Register the Dart callback that the Go engine will invoke on every event.
  ///
  /// [callback] must be a [NativeCallable.nativeFunction] obtained from
  /// [NativeCallable.listener] so it is callable from a non-Dart thread.
  ///
  /// Returns 0 on success, non-zero if the backend rejected the callback.
  @override
  int setEventCallback(
    Pointer<NativeFunction<HyEventCallbackNative>> callback,
  ) {
    return _hySetEventCallback(callback);
  }

  /// Why the most recent [init] failed, as the engine's own JSON
  /// (`{"stage":"store","message":"…"}`, `{}` when it succeeded), or null
  /// when this library exports no such symbol. Copies to a Dart String and
  /// releases the C string here, so callers cannot leak the one allocation.
  @override
  String? lastErrorJson() {
    final _HyLastErrorJsonDart? fn = _hyLastErrorJson;
    if (fn == null) return null;
    final Pointer<Utf8> ptr = fn();
    if (ptr == nullptr) return null;
    try {
      return ptr.toDartString();
    } finally {
      _hyFreeString(ptr);
    }
  }

  /// The accounts this device holds, fully locked, as the picker's wire JSON
  /// (`{"slots": [...]}`), or null when this library predates the symbol. A
  /// free-standing call because a locked device has no engine to ask - which
  /// is precisely the state the picker lists in. Copies to a Dart String and
  /// releases the C string here.
  String? slotsJson(String dataDir) {
    final _HySlotsJsonDart? fn = _hySlotsJson;
    if (fn == null) return null;
    final Pointer<Utf8> arg = dataDir.toNativeUtf8();
    try {
      final Pointer<Utf8> ptr = fn(arg);
      if (ptr == nullptr) return null;
      try {
        return ptr.toDartString();
      } finally {
        _hyFreeString(ptr);
      }
    } finally {
      malloc.free(arg);
    }
  }

  /// Whether this library can seed the one-tap demo account at all: false
  /// on a build from before the symbol, which is the picker's cue to hide
  /// the demo row rather than offer a verb this library cannot perform.
  bool get demoSeedOffered => _hyDemoSeed != null;

  /// Seeds (or, with force, re-seeds) the scripted demo account, as the
  /// engine's own JSON (`{"ok": true, "pubkey": …}` or `{"error": "…"}`), or
  /// null when this library predates the symbol. Free-standing like
  /// [slotsJson]: the seed runs while the device is locked, so there is no
  /// engine to send this through. Copies to a Dart String and releases the C
  /// string here, so callers cannot leak the one allocation.
  String? demoSeed(String requestJson) {
    final _HyDemoSeedDart? fn = _hyDemoSeed;
    if (fn == null) return null;
    final Pointer<Utf8> arg = requestJson.toNativeUtf8();
    try {
      final Pointer<Utf8> ptr = fn(arg);
      if (ptr == nullptr) return null;
      try {
        return ptr.toDartString();
      } finally {
        _hyFreeString(ptr);
      }
    } finally {
      malloc.free(arg);
    }
  }

  /// Deletes the named account's local slot as JSON
  /// (`{"dataDir":…,"pubkey":…}`). The engine answers `{"ok":true}` or
  /// `{"ok":false,"error":…}`. Copies and frees the C string here.
  String deleteAccount(String requestJson) {
    final Pointer<Utf8> arg = requestJson.toNativeUtf8();
    try {
      final Pointer<Utf8> ptr = _hyDeleteAccount(arg);
      if (ptr == nullptr) {
        throw StateError('native account deletion returned no answer');
      }
      try {
        return ptr.toDartString();
      } finally {
        _hyFreeString(ptr);
      }
    } finally {
      malloc.free(arg);
    }
  }

  // ── Resource Management ─────────────────────────────────────────────────────

  /// Frees a string pointer allocated by the Go backend (C.CString).
  @override
  void freeString(Pointer<Utf8> ptr) => _hyFreeString(ptr);

  @override
  void shutdown() => _hyShutdown();
}
