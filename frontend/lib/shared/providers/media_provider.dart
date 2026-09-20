import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../engine_provider.dart';
import '../engine/engine_helper.dart';
import '../models/post.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/ffi/hyfae_engine.dart';

/// The v3 media plane's Dart half (ticket 30): attachments are put through
/// `media.put` (content-addressed store, returns cid + sha256) and folded
/// into `post.create`'s media array, which the backend turns into NIP-92
/// imeta tags. Rendering resolves through `media.get` — the plane's fixed
/// priority walk (local store, then P2P sources, then HTTP fallback), every
/// fetched byte sha256-verified — instead of raw urls only.
final mediaPlaneProvider = Provider<MediaPlane>((ref) {
  return MediaPlane(ref.read(engineProvider));
});

class MediaPlane {
  MediaPlane(this._engine);

  final HyfaeEngine _engine;

  /// Stores one attached file and returns its attachment identity — the
  /// cid/sha256 pair a post's imeta tag carries. The file stays pinned
  /// (own upload); the plane decides fan-out, not the caller.
  ///
  /// 60s, not EngineHelper's 4s default: hashing a large file is part of
  /// the op, and a premature timeout would abort an upload the backend
  /// may still finish.
  Future<MediaAttachment> put(String filePath, {String? mimeType}) async {
    final Map<String, Object?> payload = await EngineHelper.sendQuery(
      engine: _engine,
      module: BackendEndpoints.mediaModule,
      operation: BackendEndpoints.mediaPut,
      payload: <String, Object?>{'filePath': filePath},
      timeout: const Duration(seconds: 60),
    );
    final String cid = payload['cid']?.toString() ?? '';
    final String sha256 = payload['sha256']?.toString() ?? '';
    if (cid.isEmpty || sha256.isEmpty) {
      throw Exception('media.put returned no attachment identity');
    }
    return MediaAttachment(cid: cid, sha256: sha256, mimeType: mimeType);
  }

  /// Resolves an attachment through the plane's fixed-priority source walk.
  /// Returns the local file path holding the verified bytes, or null when
  /// no source could supply it (the caller renders its unresolved state).
  /// 60s, not the 4s default: a P2P fetch can be slow and an HTTP source
  /// gets 30s of its own before even the walk's next step.
  Future<String?> resolve(MediaAttachment attachment) async {
    if ((attachment.cid ?? '').isEmpty && (attachment.sha256 ?? '').isEmpty) {
      return null;
    }
    try {
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: _engine,
        module: BackendEndpoints.mediaModule,
        operation: BackendEndpoints.mediaGet,
        payload: <String, Object?>{
          if ((attachment.cid ?? '').isNotEmpty) 'cid': attachment.cid,
          if ((attachment.sha256 ?? '').isNotEmpty) 'sha256': attachment.sha256,
          if ((attachment.url ?? '').isNotEmpty) 'url': attachment.url,
          if ((attachment.fallbackUrl ?? '').isNotEmpty)
            'fallback': attachment.fallbackUrl,
        },
        timeout: const Duration(seconds: 60),
      );
      return payload['path']?.toString();
    } on Exception {
      // No source could supply it — an honest miss, not an error state.
      return null;
    }
  }

  /// Storage counters for the media plane (pinned own uploads vs cache).
  Future<MediaStats> stats() async {
    final Map<String, Object?> payload = await EngineHelper.sendQuery(
      engine: _engine,
      module: BackendEndpoints.mediaModule,
      operation: BackendEndpoints.mediaStats,
      payload: const <String, Object?>{},
    );
    return MediaStats(
      totalBytes: _asInt(payload['totalBytes']),
      pinnedBytes: _asInt(payload['pinnedBytes']),
      pinnedCount: _asInt(payload['pinnedCount']),
      cacheCount: _asInt(payload['cacheCount']),
    );
  }

  static int _asInt(Object? v) {
    if (v is int) return v;
    if (v is num) return v.toInt();
    return int.tryParse(v?.toString() ?? '') ?? 0;
  }
}

class MediaStats {
  const MediaStats({
    this.totalBytes = 0,
    this.pinnedBytes = 0,
    this.pinnedCount = 0,
    this.cacheCount = 0,
  });

  final int totalBytes;
  final int pinnedBytes;
  final int pinnedCount;
  final int cacheCount;
}
