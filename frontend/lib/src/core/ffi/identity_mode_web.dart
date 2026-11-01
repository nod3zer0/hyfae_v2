// The NIP-07 seam's web body (ADR 0027): the js_interop calls into the
// hyfaeWorkerBridge glue (web/hyfae_bridge.js), which owns the window.nostr
// probe and the init-time getPublicKey resolution.
//
// The mode read/write calls that used to be here went away with the Settings
// toggle (auth-login ticket 03): which key opens this browser is now a boot
// input (BootRequest.extensionAccount, carried to the glue as init's
// useExtension argument), and the persisted mode is the glue's own record of
// what last opened.
library;

import 'dart:js_interop';

import 'package:frontend/src/core/ffi/hyfae_worker_bridge.dart';

Future<bool> nip07Available() async =>
    hyfaeWorkerBridge?.nip07Available ?? false;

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
