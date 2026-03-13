class FeedAuthor {
  const FeedAuthor({
    required this.id,
    required this.displayName,
    required this.handle,
    this.avatarUrl,
  });

  final String id;
  final String displayName;
  final String handle;
  final String? avatarUrl;
}

enum FeedItemType { textPost, imagePost, videoPost, linkPreview, wikiPage }

class FeedStats {
  const FeedStats({
    this.likes = 0,
    this.reposts = 0,
    this.comments = 0,
    this.views = 0,
  });

  final int likes;
  final int reposts;
  final int comments;
  final int views;
}

class FeedItem {
  const FeedItem({
    required this.id,
    required this.author,
    required this.timestamp,
    required this.type,
    required this.content,
    this.stats = const FeedStats(),
    this.metadata = const <String, dynamic>{},
  });

  final String id;
  final FeedAuthor author;
  final DateTime timestamp;
  final FeedItemType type;
  final String content;
  final FeedStats stats;
  final Map<String, dynamic> metadata;
}
