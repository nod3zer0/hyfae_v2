import 'context_note.dart';
import 'profile.dart';

class Post {
  const Post({
    required this.id,
    required this.author,
    required this.content,
    required this.timestamp,
    this.imageUrl,
    this.wotScore,
    this.replyCount = 0,
    this.repostCount = 0,
    this.likeCount = 0,
    this.isBoostedByNetwork = false,
    this.tags = const [],
    this.aggregatedContext,
  });

  final String id;
  final Profile author;
  final String content;
  final DateTime timestamp;
  final String? imageUrl;
  final double? wotScore;
  final int replyCount;
  final int repostCount;
  final int likeCount;
  final bool isBoostedByNetwork;
  final List<String> tags;
  final AggregatedContext? aggregatedContext;

  Post copyWith({
    String? id,
    Profile? author,
    String? content,
    DateTime? timestamp,
    String? imageUrl,
    double? wotScore,
    int? replyCount,
    int? repostCount,
    int? likeCount,
    bool? isBoostedByNetwork,
    List<String>? tags,
    AggregatedContext? aggregatedContext,
  }) {
    return Post(
      id: id ?? this.id,
      author: author ?? this.author,
      content: content ?? this.content,
      timestamp: timestamp ?? this.timestamp,
      imageUrl: imageUrl ?? this.imageUrl,
      wotScore: wotScore ?? this.wotScore,
      replyCount: replyCount ?? this.replyCount,
      repostCount: repostCount ?? this.repostCount,
      likeCount: likeCount ?? this.likeCount,
      isBoostedByNetwork: isBoostedByNetwork ?? this.isBoostedByNetwork,
      tags: tags ?? this.tags,
      aggregatedContext: aggregatedContext ?? this.aggregatedContext,
    );
  }
}
