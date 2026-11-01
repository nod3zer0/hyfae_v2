// The identity-mode seam's web body (ADR 0027): the js_interop calls
// into the hyfaeWorkerBridge glue (web/hyfae_bridge.js), which owns the
// IndexedDB mode key, the window.nostr probe, and the init-time
// getPublicKey resolution.
library;

import 'dart:js_interop';

import 'package:frontend/src/core/ffi/hyfae_worker_bridge.dart';
import 'package:frontend/src/core/ffi/identity_mode_types.dart';

Future<bool> nip07Available() async =>
    hyfaeWorkerBridge?.nip07Available ?? false;

Future<String> readIdentityMode() async {
  final bridge = hyfaeWorkerBridge;
  if (bridge == null) return identityModeLocal;
  return (await bridge.identityMode().toDart).toDart;
}

Future<void> writeIdentityMode(String mode) async {
  final bridge = hyfaeWorkerBridge;
  if (bridge == null) return;
  await bridge.setIdentityMode(mode.toJS).toDart;
}

/// auth-login ticket 01: hands the "close this session, and stay closed" ask
/// to the glue that owns IndexedDB. Missing glue returns quietly rather than
/// throwing: a log out whose hold cannot be written still shuts the node down,
/// and the reader is told where they stand by what appears next (the gate)
/// rather than by an exception on their way out.
Future<void> holdSession() async {
  final bridge = hyfaeWorkerBridge;
  if (bridge == null) return;
  await bridge.holdSession().toDart;
}
