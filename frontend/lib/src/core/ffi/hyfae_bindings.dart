import 'dart:ffi';

import 'package:ffi/ffi.dart';

typedef _HyInitNative = Int32 Function(Pointer<Utf8>);
typedef _HyInitDart = int Function(Pointer<Utf8>);

typedef _HySendJsonNative = Int32 Function(Pointer<Utf8>);
typedef _HySendJsonDart = int Function(Pointer<Utf8>);

typedef _HyPollEventJsonNative = Pointer<Utf8> Function();
typedef _HyPollEventJsonDart = Pointer<Utf8> Function();

typedef _HyFreeStringNative = Void Function(Pointer<Utf8>);
typedef _HyFreeStringDart = void Function(Pointer<Utf8>);

typedef _HyShutdownNative = Void Function();
typedef _HyShutdownDart = void Function();

class HyfaeBindings {
  HyfaeBindings(DynamicLibrary library)
    : _hyInit = library.lookupFunction<_HyInitNative, _HyInitDart>('hy_init'),
      _hySendJson = library.lookupFunction<_HySendJsonNative, _HySendJsonDart>(
        'hy_send_json',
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
      );

  final _HyInitDart _hyInit;
  final _HySendJsonDart _hySendJson;
  final _HyPollEventJsonDart _hyPollEventJson;
  final _HyFreeStringDart _hyFreeString;
  final _HyShutdownDart _hyShutdown;

  int init(String appName) {
    final Pointer<Utf8> appNamePtr = appName.toNativeUtf8();
    try {
      return _hyInit(appNamePtr);
    } finally {
      malloc.free(appNamePtr);
    }
  }

  int sendJson(String jsonPayload) {
    final Pointer<Utf8> payloadPtr = jsonPayload.toNativeUtf8();
    try {
      return _hySendJson(payloadPtr);
    } finally {
      malloc.free(payloadPtr);
    }
  }

  String? pollEventJson() {
    final Pointer<Utf8> eventPtr = _hyPollEventJson();
    if (eventPtr == nullptr) {
      return null;
    }

    try {
      return eventPtr.toDartString();
    } finally {
      _hyFreeString(eventPtr);
    }
  }

  void shutdown() {
    _hyShutdown();
  }
}
