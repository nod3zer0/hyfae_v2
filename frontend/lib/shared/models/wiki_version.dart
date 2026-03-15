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
    required this.authorPub,
    required this.authorNickname,
    this.authorAvatar,
    required this.dTag,
    required this.content,
    required this.wotScore,
    required this.createdAt,
    required this.sections,
  });

  final String authorPub;
  final String authorNickname;
  final String? authorAvatar;
  final String dTag;
  final String content;
  final double wotScore;
  final DateTime createdAt;
  final List<WikiSection> sections;
}
