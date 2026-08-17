import 'context_note.dart';
import 'profile.dart';

class MediaAttachment {
  const MediaAttachment({
    this.url,
    this.cid,
    this.fallbackUrl,
    this.sha256,
    this.mimeType,
    this.width,
    this.height,
    this.blurhash,
  });

  // url is nullable: with Blossom disabled and no P2P source resolved yet,
  // an attachment can be known only by its cid/sha256 (still stored and
  // still postable — see twitter_compose_screen.dart's upload handling).
  final String? url;
  final String? cid;
  final String? fallbackUrl;
  final String? sha256;
  final String? mimeType;
  final int? width;
  final int? height;
  final String? blurhash;

  bool get isVideo => mimeType?.startsWith('video/') ?? false;

  Map<String, Object?> toJson() => {
    if (url != null) 'url': url,
    if (cid != null) 'cid': cid,
    if (fallbackUrl != null) 'fallbackUrl': fallbackUrl,
    if (sha256 != null) 'sha256': sha256,
    if (mimeType != null) 'mimeType': mimeType,
    if (width != null) 'width': width,
    if (height != null) 'height': height,
    if (blurhash != null) 'blurhash': blurhash,
  };
}

class Post {
  const Post({
    required this.id,
    required this.author,
    required this.content,
    required this.timestamp,
    this.media = const [],
    this.wotScore,
    this.replyCount = 0,
    this.repostCount = 0,
    this.likeCount = 0,
    this.isBoostedByNetwork = false,
    this.tags = const [],
    this.aggregatedContext,
    this.parentId,
  });

  final String id;
  final Profile author;
  final String content;
  final DateTime timestamp;
  final List<MediaAttachment> media;
  final double? wotScore;
  final int replyCount;
  final int repostCount;
  final int likeCount;
  final bool isBoostedByNetwork;
  final List<String> tags;
  final AggregatedContext? aggregatedContext;
  /// Non-null when this Post is itself a reply — the id of the post/reply it's a
  /// direct child of. Lets a reply tree be represented and rendered (recursively, via
  /// TwitterPostCard) as ordinary Posts instead of a separate model.
  final String? parentId;

  String? get imageUrl => media.isNotEmpty ? media.first.url : null;

  Post copyWith({
    String? id,
    Profile? author,
    String? content,
    DateTime? timestamp,
    List<MediaAttachment>? media,
    double? wotScore,
    int? replyCount,
    int? repostCount,
    int? likeCount,
    bool? isBoostedByNetwork,
    List<String>? tags,
    AggregatedContext? aggregatedContext,
    String? parentId,
  }) {
    return Post(
      id: id ?? this.id,
      author: author ?? this.author,
      content: content ?? this.content,
      timestamp: timestamp ?? this.timestamp,
      media: media ?? this.media,
      wotScore: wotScore ?? this.wotScore,
      replyCount: replyCount ?? this.replyCount,
      repostCount: repostCount ?? this.repostCount,
      likeCount: likeCount ?? this.likeCount,
      isBoostedByNetwork: isBoostedByNetwork ?? this.isBoostedByNetwork,
      tags: tags ?? this.tags,
      aggregatedContext: aggregatedContext ?? this.aggregatedContext,
      parentId: parentId ?? this.parentId,
    );
  }
}
