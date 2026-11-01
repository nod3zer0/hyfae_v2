// The identity-mode seam's native/test body (ADR 0027): window.nostr
// does not exist off the browser, so the extension identity is never
// available and the mode is always local. Writes are swallowed —
// nothing on this tier reads the mode back.
library;

import 'package:frontend/src/core/ffi/identity_mode_types.dart';

Future<bool> nip07Available() async => false;

Future<String> readIdentityMode() async => identityModeLocal;

Future<void> writeIdentityMode(String mode) async {}

// Nothing to hold (auth-login ticket 01): there is no browser behind this
// tier's engine, and the log out that already works here works because the
// next credential-less boot is refused by the key store, not because anything
// remembered the ask.
Future<void> holdSession() async {}
