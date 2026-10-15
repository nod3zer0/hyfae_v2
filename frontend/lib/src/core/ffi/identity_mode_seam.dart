// The identity-mode seam (ADR 0027): the platform-agnostic selector.
// The real bodies live in identity_mode_web.dart (the js_interop calls
// into hyfaeWorkerBridge) and identity_mode_none.dart (native/test
// tier: never available, mode always local, writes swallowed). Do not
// import the implementations directly — this file is the conditional
// import, the engine_factory pattern.
import 'identity_mode_none.dart'
    if (dart.library.js_interop) 'identity_mode_web.dart' as impl;

export 'package:frontend/src/core/ffi/identity_mode_types.dart';

/// Whether a NIP-07 provider (nos2x et al.) is present on this page.
/// The settings toggle's enable input.
Future<bool> nip07Available() => impl.nip07Available();

/// The persisted identity mode ("local" or "extension") — the toggle's
/// current-state read.
Future<String> readIdentityMode() => impl.readIdentityMode();

/// Selects the mode for the NEXT engine init. No effect on a running
/// engine — identity is boot-time state.
Future<void> writeIdentityMode(String mode) => impl.writeIdentityMode(mode);
