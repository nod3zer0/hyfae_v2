// Copy text to the platform clipboard with a boolean answer the caller can
// surface. Split by target: the web path needs the async Clipboard API
// (unavailable outside a secure context — a LAN-served WASM build) and the
// hidden-textarea execCommand fallback for exactly that case; the native
// path is a straight Clipboard.setData with the failure surfaced instead of
// swallowed. See the live-app report: the fire-and-forget call sites never
// saw the rejected future, so "copy" silently did nothing.
export 'copy_text_stub.dart'
    if (dart.library.js_interop) 'copy_text_web.dart';
