class WikiSection {
  const WikiSection({
    required this.id,
    required this.title,
    required this.content,
  });

  final String id;
  final String title;
  final String content;
}

class WikiVersion {
  const WikiVersion({
    required this.eventId,
    required this.authorPub,
    required this.authorNickname,
    this.authorAvatar,
    required this.dTag,
    required this.title,
    required this.content,
    this.tags = const <String>[],
    this.wotScore,
    required this.createdAt,
    required this.sections,
  });

  final String eventId;
  final String authorPub;
  final String authorNickname;
  final String? authorAvatar;
  final String dTag;
  final String title;
  final String content;
  /// Topic tags carried on the revision's kind 8818 event (t-tags) —
  /// what the editor pre-fills when forking this version.
  final List<String> tags;

  /// Null when no WoT read exists for this version's author — rendered as
  /// "unrated", never a fabricated 0 (which would read as distrust).
  final double? wotScore;
  final DateTime createdAt;
  final List<WikiSection> sections;
}
