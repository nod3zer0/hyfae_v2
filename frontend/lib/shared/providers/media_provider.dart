import 'dart:collection';
import 'dart:convert' show base64Encode;

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../engine_provider.dart';
import '../engine/engine_helper.dart';
import 'storage_provider.dart';
import '../models/post.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/ffi/hyfae_engine.dart';
import '../../src/core/ffi/media_bytes_seam.dart';

/// The v3 media plane's Dart half (ticket 30): attachments are put through
/// `media.put` (content-addressed store, returns cid + sha256) and folded
/// into `post.create`'s media array, which the backend turns into NIP-92
/// imeta tags. Rendering resolves through `media.get` — the plane's fixed
/// priority walk (local store, then P2P sources, then HTTP fallback), every
/// fetched byte sha256-verified — instead of raw urls only.
final mediaPlaneProvider = Provider<MediaPlane>((ref) {
  final plane = MediaPlane(
    ref.read(engineProvider),
    // A successful put lands in the local media cache the Cached Media
    // screen reads through storage.media, so the inventory must re-query instead
    // of waiting for an app restart (live-app-fixes ticket 03). The backend
    // emits no push event for cache changes, so the mutation invalidates.
    onCachedMediaChanged: () => invalidateStorage(ref),
  );
  ref.onDispose(plane.dispose);
  return plane;
});

class MediaPlane {
  MediaPlane(this._engine, {void Function()? onCachedMediaChanged})
    : _onCachedMediaChanged = onCachedMediaChanged;

  final HyfaeEngine _engine;

  /// Fires after a successful [put] — wired by [mediaPlaneProvider] to
  /// invalidate the cached-media list; null in tests that have no
  /// ProviderContainer.
  final void Function()? _onCachedMediaChanged;

  /// Key of the blob most recently made renderable, or null before the
  /// first success. A failed feed tile cannot subscribe to "media.get
  /// finished" directly; this is the shared signal that lets the exact
  /// failed tile retry when another surface (for example, the direct
  /// viewer) completed the same fetch.
  final ValueNotifier<String?> lastResolvedKey = ValueNotifier<String?>(null);

  /// Releases the key notifier. Called by [mediaPlaneProvider]'s
  /// dispose hook.
  void dispose() {
    lastResolvedKey.dispose();
  }

  /// Bytes already read for a resolved attachment, by cid-or-sha,
  /// evicted oldest-first at [resolvedMediaCacheMaxBytes]. This is not
  /// a speedup: `MemoryImage` keys on byte identity and Uint8List has
  /// no value equality, so handing out a fresh copy of the same blob
  /// after a scroll recycle re-decodes it every single time. The memo
  /// keeps one Uint8List instance per blob, which is what makes
  /// Image.memory stable on this tier.
  final LinkedHashMap<String, ResolvedMedia> _resolved =
      LinkedHashMap<String, ResolvedMedia>();
  int _resolvedBytes = 0;
  final Map<String, String> _notKeptReasons = <String, String>{};
  // Completed resolutions share memoized bytes; simultaneous widgets
  // resolving the same identity must share the in-progress read too.
  final Map<String, Future<ResolvedMedia?>> _rendering =
      <String, Future<ResolvedMedia?>>{};

  /// The byte door behind a resolved path — seam-injected, overridable
  /// in tests (on the VM the seam's native tier returns null, so the
  /// web arms would otherwise have no automated coverage at all).
  @visibleForTesting
  static Future<Uint8List?> Function(String path) readMedia =
      readResolvedMediaBytes;

  /// Stores one attached file and returns its attachment identity — the
  /// cid/sha256 pair a post's imeta tag carries. The file stays pinned
  /// (own upload); the plane decides fan-out, not the caller.
  ///
  /// 60s, not EngineHelper's 4s default: hashing a large file is part of
  /// the op, and a premature timeout would abort an upload the backend
  /// may still finish.
  Future<MediaAttachment> put(String filePath, {String? mimeType}) async {
    return _attachmentFrom(
      await _put(<String, Object?>{'filePath': filePath}),
      mimeType,
    );
  }

  /// [put] for the tiers where a picked file has no path the engine can
  /// open — on the web, image_picker answers blob: URLs whose bytes live
  /// only in the browser's blob store (live-app-fixes ticket 08). The
  /// bytes cross the wire base64 instead, and the backend stages them
  /// into the same hash-then-store flow, so the returned identity is
  /// byte-derived exactly as the path door's.
  Future<MediaAttachment> putBytes(Uint8List bytes, {String? mimeType}) async {
    return _attachmentFrom(
      await _put(<String, Object?>{'dataBase64': base64Encode(bytes)}),
      mimeType,
    );
  }

  Future<Map<String, Object?>> _put(Map<String, Object?> payload) {
    return _engine.query(
      module: BackendEndpoints.mediaModule,
      operation: BackendEndpoints.mediaPut,
      payload: payload,
      timeout: const Duration(seconds: 60),
    );
  }

  MediaAttachment _attachmentFrom(
    Map<String, Object?> payload,
    String? mimeType,
  ) {
    final String cid = payload['cid']?.toString() ?? '';
    final String sha256 = payload['sha256']?.toString() ?? '';
    if (cid.isEmpty || sha256.isEmpty) {
      throw Exception('media.put returned no attachment identity');
    }
    final String url = payload['url']?.toString() ?? '';
    _onCachedMediaChanged?.call();
    // media-webrtc tickets 06/07: the put's Blossom upload (when a
    // server is configured) returns the mirror URL the composer folds
    // into imeta — the address a plain Nostr client can still fetch.
    return MediaAttachment(
      cid: cid,
      sha256: sha256,
      url: url.isEmpty ? null : url,
      mimeType: mimeType,
    );
  }

  /// Resolves an attachment through the plane's fixed-priority source walk.
  /// Returns the local file path holding the verified bytes, or null when
  /// no source could supply it (the caller renders its unresolved state).
  /// 60s, not the 4s default: a P2P fetch can be slow and an HTTP source
  /// gets 30s of its own before even the walk's next step.
  Future<String?> resolve(
    MediaAttachment attachment, {
    String? author,
    bool ephemeral = false,
  }) async {
    if ((attachment.cid ?? '').isEmpty && (attachment.sha256 ?? '').isEmpty) {
      return null;
    }
    try {
      final Map<String, Object?> payload = await _engine.query(
        module: BackendEndpoints.mediaModule,
        operation: BackendEndpoints.mediaGet,
        payload: <String, Object?>{
          if ((attachment.cid ?? '').isNotEmpty) 'cid': attachment.cid,
          if ((attachment.sha256 ?? '').isNotEmpty) 'sha256': attachment.sha256,
          if ((attachment.url ?? '').isNotEmpty) 'url': attachment.url,
          if (attachment.fallbackUrls.isNotEmpty)
            'fallbacks': attachment.fallbackUrls,
          // The uploader is the strongest P2P holder hint. The backend
          // still verifies the returned bytes before accepting them.
          if ((author ?? '').isNotEmpty) 'author': author,
          if (ephemeral) 'ephemeral': true,
        },
        timeout: const Duration(seconds: 60),
      );
      final key = attachment.cid ?? attachment.sha256 ?? attachment.url ?? '';
      if (payload['transient'] == true) {
        _notKeptReasons[key] =
            payload['notKeptReason']?.toString() ?? 'cache-limit';
      } else {
        _notKeptReasons.remove(key);
      }
      return payload['path']?.toString();
    } on Exception {
      // No source could supply it — an honest miss, not an error state.
      return null;
    }
  }

  /// The renderable form of [resolve]: on the tiers where resolved
  /// media is a file, the path alone; on the browser tier, the blob
  /// bytes behind it (the path names a key in the Go runtime's memory,
  /// which no Image.file can open). A resolved-but-unreadable blob
  /// (evicted mid-flight, a dead key after a reload) is an honest
  /// miss — null, the caller's placeholder — never a render attempt on
  /// bytes that are not there.
  Future<ResolvedMedia?> resolveRenderable(
    MediaAttachment attachment, {
    String? author,
    bool ephemeral = false,
  }) async {
    final String key =
        attachment.cid ?? attachment.sha256 ?? attachment.url ?? '';
    final ResolvedMedia? memo = _resolved[key];
    if (memo != null) return memo;
    final requestKey = ephemeral ? '$key#ephemeral' : key;
    final Future<ResolvedMedia?>? pending = _rendering[requestKey];
    if (pending != null) return pending;
    return _rendering[requestKey] =
        _resolveRenderableForKey(
          attachment,
          key,
          author: author,
          ephemeral: ephemeral,
        ).whenComplete(() {
          // Do not return the removed future from its own completion
          // callback: that waits on itself and leaves the image unsettled.
          _rendering.remove(requestKey);
        });
  }

  Future<ResolvedMedia?> _resolveRenderableForKey(
    MediaAttachment attachment,
    String key, {
    String? author,
    bool ephemeral = false,
  }) async {
    final String? path = await resolve(
      attachment,
      author: author,
      ephemeral: ephemeral,
    );
    if (path == null) return null;
    final Uint8List? bytes = await readMedia(path);
    final reason = _notKeptReasons[key];
    final ResolvedMedia media = ResolvedMedia(
      path: path,
      bytes: bytes,
      transient: reason != null,
      notKeptReason: reason,
    );
    if (bytes == null && media.path == null) return null;
    _remember(key, media, bytes?.length ?? 0);
    lastResolvedKey.value = key;
    return media;
  }

  void _remember(String key, ResolvedMedia media, int size) {
    _resolved[key] = media;
    _resolvedBytes += size;
    while (_resolvedBytes > resolvedMediaCacheMaxBytes &&
        _resolved.length > 1) {
      final ResolvedMedia? evicted = _resolved.remove(_resolved.keys.first);
      _resolvedBytes -= evicted?.bytes?.length ?? 0;
    }
  }
}

/// The render memo's ceiling: ~32 MiB of attachment bytes — a few
/// dozen feed images. Oldest-first eviction: the feed scrolls away
/// what it showed last, and a re-read of an old blob costs one bridge
/// round trip, while an unbounded memo costs an OOM the browser
/// recovers from by killing the tab.
const int resolvedMediaCacheMaxBytes = 32 << 20;
