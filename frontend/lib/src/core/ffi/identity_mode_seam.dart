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

/// Log out asks this browser to keep the gate shut until somebody answers it
/// (auth-login ticket 01). Nothing on the native tier needs asking — a
/// credential-less boot there already refuses with `locked`, which is what put
/// the gate on screen in the first place; the hole this closes is the web
/// tier's, where the stored identity used to answer the ask itself.
///
/// A variable holding the function rather than a function of its own, for the
/// reason `platformLanguageCode` in `locale_provider.dart` gives: the call site
/// is the thing a test has to be able to see, and the body below is a no-op on
/// the tier tests run on. Assign a recorder, restore the original afterwards.
Future<void> Function() holdSession = impl.holdSession;
