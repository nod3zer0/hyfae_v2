// The identity-mode seam's native/test body (ADR 0027): window.nostr
// does not exist off the browser, so the extension identity is never
// available and the mode is always local. Writes are swallowed —
// nothing on this tier reads the mode back.
library;

import 'package:frontend/src/core/ffi/identity_mode_types.dart';

Future<bool> nip07Available() async => false;

Future<String> readIdentityMode() async => identityModeLocal;

Future<void> writeIdentityMode(String mode) async {}
