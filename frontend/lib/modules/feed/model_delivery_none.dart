// The model-delivery seam's no-op twin: native builds and the test
// platform (which cannot even compile dart:js_interop — the reason
// this pair exists). Selected by model_delivery_seam.dart's
// conditional import; do not import directly.
import 'dart:typed_data';

Future<bool> probeModelStatus() async => false;

Future<Uint8List?> fetchModelArtifact() async => null;

Future<void> deliverModelBytes(Uint8List bytes) async {}
