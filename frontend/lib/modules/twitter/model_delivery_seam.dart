// The model-delivery seam's default implementations (tag-suggestion
// ticket 02): the platform-agnostic selector. The real bodies live in
// model_delivery_web.dart (the js_interop bridge calls) and
// model_delivery_none.dart (native/test tier: every seam reports
// absent and swallows delivery). Do not import the implementations
// directly — this file is the conditional import, the engine_factory
// pattern.
import 'dart:typed_data';

import 'model_delivery_none.dart'
    if (dart.library.js_interop) 'model_delivery_web.dart' as impl;

/// Whether the worker glue's OPFS copy of the model artifact exists.
/// False everywhere the browser bridge is absent.
Future<bool> probeModelStatus() => impl.probeModelStatus();

/// Fetch the model artifact from the app's own web origin (the file
/// make model-frontend places next to index.html). Null when the
/// fetch fails — the caller renders a re-offerable failure state.
Future<Uint8List?> fetchModelArtifact() => impl.fetchModelArtifact();

/// Hand the downloaded bytes to the worker: the OPFS write and the
/// suggesthost.storeModel op both ride the bridge.
Future<void> deliverModelBytes(Uint8List bytes) => impl.deliverModelBytes(bytes);
