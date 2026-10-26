// The browser tier of the media-bytes seam: the bytes behind a resolved
// media path live in the engine worker's Go runtime (the blobfile js
// twin's in-memory store — a browser has no fs for Go's syscalls, ADR
// 0038), and the way to them is the bridge's readBlob door. Selected by
// media_bytes_seam.dart's conditional import; do not import directly.
import 'dart:js_interop';
import 'dart:typed_data';

import 'package:frontend/src/core/ffi/hyfae_worker_bridge.dart';

/// One attachment's render ceiling. Go's 256 MiB fetch cap is a
/// disk-tier number, not a decode-safe one on this tier — past this the
/// caller renders its placeholder, the same honest miss an unreadable
/// path is. The worker→main structured clone has already happened by
/// the time this check runs (and under dart2wasm the `.toDart` copies
/// again — under dart2js it is a free cast); what the cap protects is
/// the decoder and the bytes the tab keeps holding, which is where an
/// uncapped feed would actually land.
const int _maxRenderableBytes = 32 << 20;

Future<Uint8List?> readResolvedMediaBytes(String path) async {
  final HyfaeWorkerBridge? bridge = hyfaeWorkerBridge;
  if (bridge == null) return null;
  final JSAny? raw = await bridge.readBlob(path.toJS).toDart;
  if (raw == null) return null; // miss: evicted, or dead key after reload
  final Uint8List bytes = (raw as JSUint8Array).toDart;
  if (bytes.length > _maxRenderableBytes) return null;
  return bytes;
}
