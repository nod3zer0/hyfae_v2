// The model-delivery seam's browser twin: the js_interop calls
// against window.hyfaeWorkerBridge (the worker glue's Dart-side
// contract, hyfae_worker_bridge.dart). Selected by
// model_delivery_seam.dart's conditional import; do not import
// directly.
import 'dart:js_interop';
import 'dart:typed_data';

import 'package:http/http.dart' as http;

import 'package:frontend/src/core/ffi/hyfae_worker_bridge.dart';

Future<bool> probeModelStatus() async {
  final JSBoolean? present = await hyfaeWorkerBridge?.modelStatus().toDart;
  return (present?.toDart) ?? false;
}

Future<Uint8List?> fetchModelArtifact() async {
  // Same-origin GET of the artifact make model-frontend placed in
  // web/ — a relative URL resolves against the document. The
  // artifact is ~9MB; no progress events on purpose (a spinner is
  // honest enough for a one-time same-origin fetch).
  try {
    final http.Response response =
        await http.get(Uri.parse('static-embedding.hyfm'));
    if (response.statusCode != 200) return null;
    return response.bodyBytes;
  } catch (_) {
    return null;
  }
}

Future<void> deliverModelBytes(Uint8List bytes) async {
  await hyfaeWorkerBridge?.writeModel(bytes.toJS).toDart;
}
