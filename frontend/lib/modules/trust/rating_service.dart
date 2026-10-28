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

/// The friend-split badge's data (rating.friendAgreements' split
/// field, subjective-logic ticket 09): the reader's own perception of
/// conflict among their friends' real stated stances on one post —
/// fused with trust and the co-rating dependence discount — read as
/// one of three states, plus the (self, rater) flavor line's material.
/// Never a prediction of anyone's stance: ADR 0009's individually-
/// attributed agreements list stays the primary surface, and this
/// badge explains itself against it.
class FriendSplit {
  const FriendSplit({
    required this.state,
    required this.dissentersApproving,
  });

  factory FriendSplit.fromJson(Map<String, Object?> json) {
    return FriendSplit(
      state: json['state']?.toString() ?? stateThin,
      dissentersApproving:
          (json['dissentersApproving'] as List?)
              ?.whereType<String>()
              .toList() ??
          const [],
    );
  }

  /// Backend states (rating.disagreement.go): thin = nobody has spoken
  /// yet (or almost), consensus = one side dominant, split = real
  /// conflicting testimony reaching the badge's balance floor.
  static const String stateThin = 'thin';
  static const String stateConsensus = 'consensus';
  static const String stateSplit = 'split';

  final String state;

  /// Pubkeys of friends who usually DISAGREE with self but landed on
  /// self's side here — the (self, rater) legs' flavor only, never
  /// weight. Named here means the copy may count them, not that the
  /// widget should resolve their profiles.
  final List<String> dissentersApproving;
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

  /// The friend-split badge for one post (the response's split field;
  /// the individually-attributed agreements list is deliberately NOT
  /// read here — the badge is its own small surface). Null when the
  /// backend carries no badge, so the widget renders nothing rather
  /// than an empty chip or an error the reader cannot act on.
  static Future<FriendSplit?> friendSplit({
    required HyfaeEngine engine,
    required String postId,
  }) async {
    final Map<String, Object?> payload = await EngineHelper.sendQuery(
      engine: engine,
      module: BackendEndpoints.ratingModule,
      operation: BackendEndpoints.ratingFriendAgreements,
      payload: <String, Object?>{'postId': postId},
    );
    final Object? split = payload['split'];
    if (split is! Map) return null;
    return FriendSplit.fromJson(split.cast<String, Object?>());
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
    return items
        .whereType<Map>()
        .map((raw) {
          return RatingHistoryItem.fromJson(raw.cast<String, Object?>());
        })
        .toList(growable: false);
  }

  /// The viewer's trust in one person across several tags at once
  /// (rating.trustForPerson, trust-surfacing ticket 01): the profile
  /// radar's axes. Tags the viewer never rated the person under are
  /// absent from the map — never a fake zero spoke.
  static Future<Map<String, double>> trustForPerson({
    required HyfaeEngine engine,
    required String person,
    required List<String> tags,
  }) async {
    if (tags.isEmpty) return const <String, double>{};
    final Map<String, Object?> payload = await EngineHelper.sendQuery(
      engine: engine,
      module: BackendEndpoints.ratingModule,
      operation: BackendEndpoints.ratingTrustForPerson,
      payload: <String, Object?>{'person': person, 'tags': tags},
    );
    final Object? raw = payload['trust'];
    if (raw is! Map) return const <String, double>{};
    final Map<String, double> out = <String, double>{};
    raw.forEach((key, value) {
      if (value is num) out[key.toString()] = value.toDouble();
    });
    return out;
  }

  /// One radar axis of the own profile (rating.friendTrustOf,
  /// trust-surfacing ticket 01): a tag and how the accepted friends
  /// whose trust shares this node ingested report trusting self.
  static Future<List<({String tag, double score, int peers})>> friendTrustOf({
    required HyfaeEngine engine,
  }) async {
    final Map<String, Object?> payload = await EngineHelper.sendQuery(
      engine: engine,
      module: BackendEndpoints.ratingModule,
      operation: BackendEndpoints.ratingFriendTrustOf,
      payload: const <String, Object?>{},
    );
    final Object? raw = payload['tags'];
    if (raw is! List) return const <({String tag, double score, int peers})>[];
    return raw
        .whereType<Map>()
        .map((m) {
          return (
            tag: m['tag']?.toString() ?? '',
            score: (m['score'] as num?)?.toDouble() ?? 0,
            peers: (m['peers'] as num?)?.toInt() ?? 0,
          );
        })
        .toList(growable: false);
  }
}
