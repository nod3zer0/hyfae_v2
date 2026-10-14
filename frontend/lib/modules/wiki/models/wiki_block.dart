/// Normalizes a wire wotScore onto the 0-5 star scale the renderers read
/// (WotBadge, WotScoreBadge, the DAG colors — same thresholds as the post
/// serializers). The GetScore-derived legs (post.getContext's
/// ContextEntry.WotScore, wiki.dag's DagNode.WotScore) carry the wot
/// engine's [0,1] output; trending's WikiArticleSummary.WoTScore carries a
/// third scale entirely (SUM(quality), unbounded). Missing or null stays
/// the caller's "unrated" signal.
double? wotScoreFromWire(Object? raw) {
  if (raw == null) return null;
  final double? value = (raw as num?)?.toDouble();
  if (value == null) return null;
  // [0,1] from the wot engine: stretch to 0-5. A trending sum can exceed
  // 1 and never legitimately sits in (1, 2) — clamp only the engine scale.
  if (value <= 1) return value * 5.0;
  return value.clamp(0.0, 5.0);
}

class WikiBlock {
  const WikiBlock({
    required this.id,
    required this.author,
    required this.content,
    required this.wotScore,
    this.hasForks = false,
  });

  final String id;
  final String author;
  final String content;
  final double wotScore;
  final bool hasForks;

  WikiBlock copyWith({
    String? id,
    String? author,
    String? content,
    double? wotScore,
    bool? hasForks,
  }) {
    return WikiBlock(
      id: id ?? this.id,
      author: author ?? this.author,
      content: content ?? this.content,
      wotScore: wotScore ?? this.wotScore,
      hasForks: hasForks ?? this.hasForks,
    );
  }
}
