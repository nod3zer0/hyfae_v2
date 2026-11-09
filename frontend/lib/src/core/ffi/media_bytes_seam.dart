// The media-bytes seam (ADR 0038, ticket 02): how the verified bytes
// behind a resolved media path reach the widget that renders them.
//
// The real bodies live in media_bytes_web.dart (a direct read of the
// engine worker's blob store through hyfaeWorkerBridge — under js the
// "path" a media.get answer carries names a key in the Go twin's memory,
// not a file anything can open) and media_bytes_none.dart (native/test
// tier: the path IS a readable file, and Image.file reads it without
// bytes ever crossing a boundary). Do not import the implementations
// directly — this file is the conditional import, the account_store and
// identity_mode pattern.
//
// Why a seam and not a method on HyfaeEngine: on the native tiers the
// answer is "read the file yourself", so a tier-invariant interface
// would carry a method whose honest native body is a no-op — the same
// argument account_store_seam.dart makes for the sealed key, and the
// same one ADR 0038 makes for the Go-side blobfile twin this door reads.
import 'dart:typed_data';

import 'media_bytes_none.dart'
    if (dart.library.js_interop) 'media_bytes_web.dart'
    as impl;

/// The renderable form of a resolved attachment: a path on the tiers
/// where resolved media is a file, bytes on the tier where it is not.
/// Exactly one arm is ever set; a null resolve stays a null resolve.
class ResolvedMedia {
  const ResolvedMedia({
    this.path,
    this.bytes,
    this.transient = false,
    this.notKeptReason,
  });

  /// Absolute path on the native tiers — what `Image.file` takes.
  final String? path;

  /// The verified blob bytes on the browser tier — what `Image.memory`
  /// takes. Identical across repeated reads of the same blob only
  /// because MediaPlane memoizes: Uint8List has no value equality, and
  /// `MemoryImage` keys on byte identity.
  final Uint8List? bytes;

  /// Explicit read admitted for this view only, never durable cache.
  final bool transient;
  final String? notKeptReason;
}

/// The bytes behind a resolved media path, or null when this tier has
/// none to hand (native — the path is the artifact) or when the read
/// missed (evicted mid-flight, dead key after a reload — the same
/// honest miss the native failed-open produces, and the render sites'
/// placeholder either way).
Future<Uint8List?> readResolvedMediaBytes(String path) =>
    impl.readResolvedMediaBytes(path);
