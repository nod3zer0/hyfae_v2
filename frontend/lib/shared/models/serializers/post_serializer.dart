import '../../utils/type_casting.dart';
import '../post.dart';
import '../profile.dart';

/// Serializer for Post objects from backend JSON
class PostSerializer {
  /// Deserializes a single post from JSON payload
  static Post fromJson(Map<String, Object?> json) {
    final Map<String, Object?> authorJson =
      (json['author'] as Map?)?.cast<String, Object?>() ?? {};

    final String pubkey = authorJson['pubkey']?.toString() ?? '';
    final String? nickname = authorJson['nickname']?.toString();

    return Post(
      id: json['id']?.toString() ?? '',
      content: json['content']?.toString() ?? '',
      timestamp: DateTime.tryParse(json['timestamp']?.toString() ?? '')
        ?? DateTime.now(),
      imageUrl: json['imageUrl']?.toString(),
      replyCount: TypeCasting.asInt(json['replyCount']),
      repostCount: TypeCasting.asInt(json['repostCount']),
      likeCount: TypeCasting.asInt(json['likeCount']),
      wotScore: TypeCasting.asDouble(json['wotScore']),
      isBoostedByNetwork: json['boostedByNetwork'] as bool? ?? false,
      tags: TypeCasting.asStringList(json['tags']),
      author: Profile(
        pubkey: pubkey,
        nickname: nickname ??
          (pubkey.length > 8 ? pubkey.substring(0, 8) : 'anon'),
        avatarUrl: authorJson['avatarUrl']?.toString(),
        wotScore: TypeCasting.asDouble(authorJson['wotScore']),
      ),
    );
  }

  /// Deserializes a list of posts from JSON array
  static List<Post> fromJsonList(List<dynamic> items) {
    return items
      .map((item) => fromJson(item as Map<String, Object?>))
      .toList();
  }
}
