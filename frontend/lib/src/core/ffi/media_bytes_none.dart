// The native/test tier of the media-bytes seam: there are no bytes to
// hand over, because the resolved path is a file this process can open
// itself — Image.file reads it without anything crossing a boundary.
// Selected by media_bytes_seam.dart's conditional import; do not import
// directly.
//
// Returning null is the accurate answer, not a stub: it is the seam's
// promise that a null means "the path is the artifact", which is exactly
// what a native path is. The widget arms that read this tier's null keep
// rendering from the file, byte-identical to before the seam existed —
// which is also why flutter test on the VM can never exercise the web
// tier's byte-reading code (dart.library.js_interop is false here; the
// render arms are tested by injecting a reader, not by this file).
import 'dart:typed_data';

Future<Uint8List?> readResolvedMediaBytes(String path) async => null;
