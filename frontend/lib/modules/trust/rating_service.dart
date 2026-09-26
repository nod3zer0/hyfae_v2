import 'rating_source.dart';
import '../../shared/engine/engine_helper.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/ffi/hyfae_engine.dart';

/// One row of this node's own rating history (rating.history,
/// lvp-finishing ticket 03): the rating itself plus the rated post's
/// excerpt and tags, joined server-side so one list read renders the
/// history screen.
class RatingHistoryItem {
  const RatingHistoryItem({
    required this.postId,
    required this.authorPubkey,
    required this.agreement,
    required this.quality,
    required this.createdAt,
    required this.excerpt,
    required this.tags,
    this.source = RatingSource.compass,
  });

  factory RatingHistoryItem.fromJson(Map<String, Object?> json) {
    return RatingHistoryItem(
      postId: json['postId']?.toString() ?? '',
      authorPubkey: json['authorPubkey']?.toString() ?? '',
      agreement: (json['agreement'] as num?)?.toDouble() ?? 0,
      quality: (json['quality'] as num?)?.toDouble() ?? 0,
      createdAt: (json['createdAt'] as num?)?.toInt() ?? 0,
      excerpt: json['excerpt']?.toString() ?? '',
      tags: (json['tags'] as List?)?.whereType<String>().toList() ?? const [],
      source: json['source']?.toString() ?? RatingSource.compass,
    );
  }

  final String postId;
  final String authorPubkey;
  final double agreement;
  final double quality;
  final int createdAt;
  final String excerpt;
  final List<String> tags;

  /// The row's provenance (implicit-endorsement spec Q7): 'compass' for
  /// a first-person rating, 'repost'/'reaction' for a row derived from
  /// a kind:6/7 endorsement event.
  final String source;
}

/// Service for the v3 rating module's post-centric operations.
///
/// The old TrustService spoke the never-existent network.trust.evaluate
/// (subject-pubkey + per-tag weight) — v3's model is different and
/// simpler: a rating targets one *post* with an agreement (-1..+1) and
/// quality (0..1) pair, and the backend credits the author's trust
/// under every tag the post carries (ADR 0008). The compass's (x, y)
/// maps onto that pair directly.
class RatingService {
  /// Rates one post: the Trust Compass's agreement (x) and quality
  /// (y rescaled to 0..1).
  static Future<void> rate({
    required HyfaeEngine engine,
    required String postId,
    required double agreement,
    required double quality,
  }) async {
    await EngineHelper.sendCommand(
      engine: engine,
      module: BackendEndpoints.ratingModule,
      operation: BackendEndpoints.ratingRate,
      payload: <String, Object?>{
        'postId': postId,
        'agreement': agreement.clamp(-1.0, 1.0),
        'quality': quality.clamp(0.0, 1.0),
      },
    );
  }

  /// This node's own stored rating of one post, at full precision on
  /// both axes — what the compass re-opens at. Null when self never
  /// rated the post (a fresh center, not a fake zero).
  static Future<({double agreement, double quality})?> ownRating({
    required HyfaeEngine engine,
    required String postId,
  }) async {
    final Map<String, Object?> payload = await EngineHelper.sendQuery(
      engine: engine,
      module: BackendEndpoints.ratingModule,
      operation: BackendEndpoints.ratingGet,
      payload: <String, Object?>{'postId': postId},
    );
    if (payload['rated'] != true) return null;
    return (
      agreement: (payload['agreement'] as num?)?.toDouble() ?? 0,
      quality: (payload['quality'] as num?)?.toDouble() ?? 0,
    );
  }

  /// This node's own rating history, newest first, optionally filtered
  /// to one ratee's posts (person is a pubkey; empty means all).
  static Future<List<RatingHistoryItem>> history({
    required HyfaeEngine engine,
    String person = '',
    int limit = 200,
  }) async {
    final Map<String, Object?> payload = await EngineHelper.sendQuery(
      engine: engine,
      module: BackendEndpoints.ratingModule,
      operation: BackendEndpoints.ratingHistory,
      payload: <String, Object?>{'person': person, 'limit': limit},
    );
    final Object? items = payload['ratings'];
    if (items is! List) return const <RatingHistoryItem>[];
    return items.whereType<Map>().map((raw) {
      return RatingHistoryItem.fromJson(raw.cast<String, Object?>());
    }).toList(growable: false);
  }
}
