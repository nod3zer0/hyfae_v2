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
    this.title = '',
    this.tags = const <String>[],
    this.dTag,
    this.attacher,
    this.tier,
    this.attachedByViewer = false,
    this.myVote,
  });

  final String id;
  final String author;
  final String content;
  final double wotScore;
  final bool hasForks;

  /// The pinned revision's title (post-improve-flow ticket 02): the
  /// Improve sheet's rows name articles by it. Empty on blocks whose
  /// parse never had a revision — the sheet's reference-only case.
  final String title;

  /// The pinned revision's tags (post-improve-flow ticket 03): a fork
  /// of this row opens with the source's tags rather than silently
  /// dropping them. Empty when the revision never reached this node.
  final List<String> tags;

  /// The attached article's d-tag and the attacher's pubkey, present
  /// only on blocks parsed from post.getContext rows (fact-checks
  /// ticket 09): together with [author] they name the check-vote
  /// target (community.vote target "attachment"). Null on blocks from
  /// the other WikiBlock sources, which render unchanged.
  final String? dTag;
  final String? attacher;

  /// This viewer's check-vote tier for the attached article, and this
  /// viewer's own latest verdict (post-improve-flow ticket 02): true
  /// on an agree, false on a disagree, null when the viewer never
  /// voted. getContext omits both until the community has spoken.
  final String? tier;
  final bool? myVote;

  /// The viewer has an attachment to this article even if one-card-per-
  /// article collapsing chose another attendee's recommendation for the
  /// visible [attacher]. This is the ownership fact for the remove control.
  final bool attachedByViewer;

  WikiBlock copyWith({
    String? id,
    String? author,
    String? content,
    double? wotScore,
    bool? hasForks,
    String? title,
    List<String>? tags,
    String? dTag,
    String? attacher,
    String? tier,
    bool? myVote,
    bool? attachedByViewer,
  }) {
    return WikiBlock(
      id: id ?? this.id,
      author: author ?? this.author,
      content: content ?? this.content,
      wotScore: wotScore ?? this.wotScore,
      hasForks: hasForks ?? this.hasForks,
      title: title ?? this.title,
      tags: tags ?? this.tags,
      dTag: dTag ?? this.dTag,
      attacher: attacher ?? this.attacher,
      tier: tier ?? this.tier,
      myVote: myVote ?? this.myVote,
      attachedByViewer: attachedByViewer ?? this.attachedByViewer,
    );
  }
}
