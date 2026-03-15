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
