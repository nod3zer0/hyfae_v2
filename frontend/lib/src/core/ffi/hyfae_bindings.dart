import 'dart:ffi';

import 'package:ffi/ffi.dart';

// ── init ──────────────────────────────────────────────────────────────────────
typedef _HyInitNative = Int32 Function(Pointer<Utf8>);
typedef _HyInitDart = int Function(Pointer<Utf8>);

// ── send ──────────────────────────────────────────────────────────────────────
typedef _HySendJsonNative = Int32 Function(Pointer<Utf8>);
typedef _HySendJsonDart = int Function(Pointer<Utf8>);

// ── callback registration ─────────────────────────────────────────────────────
// C signature: int hy_set_event_callback(void (*callback)(const char* json))
typedef _HyEventCallbackNative = Void Function(Pointer<Utf8>);
typedef _HySetEventCallbackNative =
    Int32 Function(Pointer<NativeFunction<_HyEventCallbackNative>>);
typedef _HySetEventCallbackDart =
    int Function(Pointer<NativeFunction<_HyEventCallbackNative>>);

// ── poll (kept for compatibility / debugging only) ────────────────────────────
typedef _HyPollEventJsonNative = Pointer<Utf8> Function();
typedef _HyPollEventJsonDart = Pointer<Utf8> Function();

// ── last init failure ─────────────────────────────────────────────────────────
typedef _HyLastErrorJsonNative = Pointer<Utf8> Function();
typedef _HyLastErrorJsonDart = Pointer<Utf8> Function();

// ── free ──────────────────────────────────────────────────────────────────────
typedef _HyFreeStringNative = Void Function(Pointer<Utf8>);
typedef _HyFreeStringDart = void Function(Pointer<Utf8>);

// ── shutdown ──────────────────────────────────────────────────────────────────
typedef _HyShutdownNative = Void Function();
typedef _HyShutdownDart = void Function();

class HyfaeBindings {
  HyfaeBindings(DynamicLibrary library)
    : _hyInit = library.lookupFunction<_HyInitNative, _HyInitDart>('hy_init'),
      _hySendJson = library.lookupFunction<_HySendJsonNative, _HySendJsonDart>(
        'hy_send_json',
      ),
      _hySetEventCallback = library
          .lookupFunction<_HySetEventCallbackNative, _HySetEventCallbackDart>(
            'hy_set_event_callback',
          ),
      _hyPollEventJson = library
          .lookupFunction<_HyPollEventJsonNative, _HyPollEventJsonDart>(
            'hy_poll_event_json',
          ),
      _hyFreeString = library
          .lookupFunction<_HyFreeStringNative, _HyFreeStringDart>(
            'hy_free_string',
          ),
      _hyShutdown = library.lookupFunction<_HyShutdownNative, _HyShutdownDart>(
        'hy_shutdown',
      ),
      _hyLastErrorJson = _lookupLastErrorJson(library);

  final _HyInitDart _hyInit;
  final _HySendJsonDart _hySendJson;
  final _HySetEventCallbackDart _hySetEventCallback;
  final _HyPollEventJsonDart _hyPollEventJson;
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

  // ── Public API ──────────────────────────────────────────────────────────────

  int init(String appName) {
    final Pointer<Utf8> ptr = appName.toNativeUtf8();
    try {
      return _hyInit(ptr);
    } finally {
      malloc.free(ptr);
    }
  }

  int sendJson(String jsonPayload) {
    final Pointer<Utf8> ptr = jsonPayload.toNativeUtf8();
    try {
      return _hySendJson(ptr);
    } finally {
      malloc.free(ptr);
    }
  }

  /// Register the Dart callback that the Go engine will invoke on every event.
  ///
  /// [callback] must be a [NativeCallable.nativeFunction] obtained from
  /// [NativeCallable.listener] so it is callable from a non-Dart thread.
  ///
  /// Returns 0 on success, non-zero if the backend rejected the callback.
  int setEventCallback(
    Pointer<NativeFunction<_HyEventCallbackNative>> callback,
  ) {
    return _hySetEventCallback(callback);
  }

  /// Why the most recent [init] failed, as the engine's own JSON
  /// (`{"stage":"store","message":"…"}`, `{}` when it succeeded), or null
  /// when this library exports no such symbol. Copies to a Dart String and
  /// releases the C string here, so callers cannot leak the one allocation.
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

  /// Legacy poll — kept for debugging and fallback in tests.
  /// Do not use in production; prefer [setEventCallback].
  String? pollEventJson() {
    final Pointer<Utf8> ptr = _hyPollEventJson();
    if (ptr == nullptr) return null;
    try {
      return ptr.toDartString();
    } finally {
      _hyFreeString(ptr);
    }
  }

  // ── Resource Management ─────────────────────────────────────────────────────

  /// Frees a string pointer allocated by the Go backend (C.CString).
  void freeString(Pointer<Utf8> ptr) => _hyFreeString(ptr);

  void shutdown() => _hyShutdown();
}
