import 'rating_source.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/services/post_pin_service.dart';
import '../../src/core/contracts/backend_contracts.dart';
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
/// conflict among followed people's real stated stances on one post —
/// fused with trust and the co-rating dependence discount — read as
/// one of three states, plus the (self, rater) flavor line's material.
/// Never a prediction of anyone's stance: ADR 0009's individually-
/// attributed agreements list stays the primary surface, and this
/// badge explains itself against it.
class FriendSplit {
  const FriendSplit({required this.state, required this.dissentersApproving});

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

  /// Pubkeys of followed people who usually DISAGREE with self but landed
  /// on self's side here — the (self, rater) legs' flavor only, never
  /// weight. Named here means the copy may count them, not that the
  /// widget should resolve their profiles.
  final List<String> dissentersApproving;
}

/// One reporting peer's row of the trust-breakdown fan-in
/// (rating.trustBreakdown): `trustP` with `trustU` is the viewer's
/// decayed trust IN the peer under this tag (the discount weight and
/// its uncertainty, the same numbers the map's "how loudly do you hear
/// them" edge is drawn from), the reported pair is the evidence the
/// peer's trust share actually carried, and the discounted pair is the
/// part that reached the fused total. Rows arrive pre-ordered by
/// discounted mass, per the engine. A row with a zero discounted mass
/// is real news the map must show rather than hide: the peer spoke,
/// and thin trust muted them out of the pot.
class TrustBreakdownPeer {
  const TrustBreakdownPeer({
    required this.pubkey,
    required this.followed,
    required this.trustP,
    required this.trustU,
    required this.reportedR,
    required this.reportedW,
    required this.discountedR,
    required this.discountedW,
  });

  factory TrustBreakdownPeer.fromJson(Map<String, Object?> json) {
    return TrustBreakdownPeer(
      pubkey: json['pubkey']?.toString() ?? '',
      followed: json['followed'] == true,
      trustP: (json['trustP'] as num?)?.toDouble() ?? 0,
      trustU: (json['trustU'] as num?)?.toDouble() ?? 0,
      reportedR: (json['reportedR'] as num?)?.toDouble() ?? 0,
      reportedW: (json['reportedW'] as num?)?.toDouble() ?? 0,
      discountedR: (json['discountedR'] as num?)?.toDouble() ?? 0,
      discountedW: (json['discountedW'] as num?)?.toDouble() ?? 0,
    );
  }

  final String pubkey;
  final bool followed;
  final double trustP;
  final double trustU;
  final double reportedR;
  final double reportedW;
  final double discountedR;
  final double discountedW;

  /// The mass this row placed into the pot - the width its
  /// contribution edge is drawn at. Zero is honest (see the class
  /// doc), and projection sign tells support from distrust.
  double get discountedMass => discountedR + discountedW;
}

/// One tag's fully decomposed position at the author (the map the
/// sheet draws). `explained == false` is honest absence - neither
/// side speaks under this tag - and the UI renders a sentence, never
/// a zero badge. ownR/ownW at mass 0 is the same absence one level
/// down: only peers speak, or (peers empty) only self does. `fusedP`
/// is the pair trustForPerson reports for the same (person, tag),
/// because the op recalculates before answering - the sheet's total
/// and the post card's number cannot drift one day apart.
class TrustBreakdownTag {
  const TrustBreakdownTag({
    required this.explained,
    required this.ownR,
    required this.ownW,
    required this.peers,
    required this.fusedR,
    required this.fusedW,
    required this.fusedP,
    required this.fusedU,
  });

  factory TrustBreakdownTag.fromJson(Map<String, Object?> json) {
    final Object? rawPeers = json['peers'];
    return TrustBreakdownTag(
      explained: json['explained'] == true,
      ownR: (json['ownR'] as num?)?.toDouble() ?? 0,
      ownW: (json['ownW'] as num?)?.toDouble() ?? 0,
      peers: rawPeers is List
          ? rawPeers
                .whereType<Map>()
                .map(
                  (m) => TrustBreakdownPeer.fromJson(m.cast<String, Object?>()),
                )
                .toList(growable: false)
          : const <TrustBreakdownPeer>[],
      fusedR: (json['fusedR'] as num?)?.toDouble() ?? 0,
      fusedW: (json['fusedW'] as num?)?.toDouble() ?? 0,
      fusedP: (json['fusedP'] as num?)?.toDouble() ?? 0,
      fusedU: (json['fusedU'] as num?)?.toDouble() ?? 0,
    );
  }

  final bool explained;
  final double ownR;
  final double ownW;
  final List<TrustBreakdownPeer> peers;
  final double fusedR;
  final double fusedW;
  final double fusedP;
  final double fusedU;

  double get ownMass => ownR + ownW;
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
  static Future<Map<String, double>> rate({
    required HyfaeEngine engine,
    required String postId,
    required double agreement,
    required double quality,
  }) async {
    // Pin-then-act (implicit-endorsement ticket 08): a discovery-ring
    // sample can be trimmed between the card and this call, and the
    // op's notes.Get has no transient fallback — the "post does not
    // exist" report. One fetchById stores the note if it slipped.
    await ensurePostHeld(engine, postId);
    // rate is a command with a real result payload: updatedTrust is the
    // server's causality, not tags inferred from the post being rated.
    final response = await engine.request(
      module: BackendEndpoints.ratingModule,
      operation: BackendEndpoints.ratingRate,
      type: EngineOperationType.command,
      payload: <String, Object?>{
        'postId': postId,
        'agreement': agreement.clamp(-1.0, 1.0),
        'quality': quality.clamp(0.0, 1.0),
      },
    );
    if (response.type == 'error') {
      throw Exception(response.payload['message'] ?? 'Command failed');
    }
    final raw = response.payload['updatedTrust'];
    if (raw is! Map) return const <String, double>{};
    return raw.map(
      (key, value) =>
          MapEntry(key.toString(), (value as num?)?.toDouble() ?? 0),
    );
  }

  /// This node's own stored rating of one post, at full precision on
  /// both axes — what the compass re-opens at. Null when self never
  /// rated the post (a fresh center, not a fake zero).
  static Future<({double agreement, double quality})?> ownRating({
    required HyfaeEngine engine,
    required String postId,
  }) async {
    final Map<String, Object?> payload = await engine.query(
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
    final Map<String, Object?> payload = await engine.query(
      module: BackendEndpoints.ratingModule,
      operation: BackendEndpoints.ratingFollowedAgreements,
      payload: <String, Object?>{'postId': postId},
    // Boot-window congestion: the read re-issues idempotently.
    retries: 2,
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
    final Map<String, Object?> payload = await engine.query(
      module: BackendEndpoints.ratingModule,
      operation: BackendEndpoints.ratingHistory,
      payload: <String, Object?>{'person': person, 'limit': limit},
    // Boot-window congestion: the read re-issues idempotently.
    retries: 2,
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
    final Map<String, Object?> payload = await engine.query(
      module: BackendEndpoints.ratingModule,
      operation: BackendEndpoints.ratingTrustForPerson,
      payload: <String, Object?>{'person': person, 'tags': tags},
    // Boot-window congestion: the read re-issues idempotently.
    retries: 2,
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
  /// trust-surfacing ticket 01): a tag and how public peers whose
  /// trust shares this node admitted report trusting self.
  static Future<List<({String tag, double score, int peers})>> followedTrustOf({
    required HyfaeEngine engine,
  }) async {
    final Map<String, Object?> payload = await engine.query(
      module: BackendEndpoints.ratingModule,
      operation: BackendEndpoints.ratingFollowedTrustOf,
      payload: const <String, Object?>{},
    // Boot-window congestion: the read re-issues idempotently.
    retries: 2,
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

  /// The fan-in behind one person's fused trust, per tag
  /// (rating.trustBreakdown): the map the trust-breakdown sheet draws.
  /// Tags with nothing to explain come back with `explained == false`
  /// (an honest absent, never an error) - and a tag absent from the
  /// map at all is the same state, flattened by the caller into one
  /// "nothing under this tag" sentence.
  static Future<Map<String, TrustBreakdownTag>> trustBreakdown({
    required HyfaeEngine engine,
    required String person,
    required List<String> tags,
  }) async {
    if (tags.isEmpty) return const <String, TrustBreakdownTag>{};
    final Map<String, Object?> payload = await engine.query(
      module: BackendEndpoints.ratingModule,
      operation: BackendEndpoints.ratingTrustBreakdown,
      payload: <String, Object?>{'person': person, 'tags': tags},
    );
    final Object? raw = payload['tags'];
    if (raw is! Map) return const <String, TrustBreakdownTag>{};
    final Map<String, TrustBreakdownTag> out = <String, TrustBreakdownTag>{};
    raw.forEach((key, value) {
      if (value is Map) {
        out[key.toString()] = TrustBreakdownTag.fromJson(
          value.cast<String, Object?>(),
        );
      }
    });
    return out;
  }
}
