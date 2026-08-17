import 'package:flutter/foundation.dart';

import '../../utils/type_casting.dart';
import '../context_note.dart';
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

    // Parse quotes into AggregatedContext
    AggregatedContext? aggregatedContext;
    final quotesData = json['quotes'];
    if (quotesData is List && quotesData.isNotEmpty) {
      try {
        final notes = quotesData.whereType<Map<String, dynamic>>().map((q) {
          final quotePubkey = q['pubkey']?.toString() ?? '';
          if (quotePubkey.isEmpty) {
            debugPrint('Warning: Quote missing pubkey in post ${json['id']}');
          }
          return ContextNote(
            authorId: quotePubkey,
            authorName: q['nickname']?.toString() ??
              (quotePubkey.length > 8 ? quotePubkey.substring(0, 8) : 'anon'),
            text: q['text']?.toString() ?? '',
            trustScore: 1.0,
          );
        }).toList();

        aggregatedContext = AggregatedContext(
          dominantLabel: notes.length == 1 ? 'Quoted' : 'Quoted by ${notes.length} users',
          count: notes.length,
          notes: notes,
        );
      } catch (e) {
        debugPrint('Failed to parse quotes for post ${json['id']}: $e');
      }
    }

    // Parse media attachments
    List<MediaAttachment> media = [];
    final mediaData = json['media'];
    if (mediaData is List) {
      media = mediaData.whereType<Map>().map((m) {
        final url = m['url']?.toString();
        return MediaAttachment(
          url: (url == null || url.isEmpty) ? null : url,
          cid: m['cid']?.toString(),
          fallbackUrl: m['fallbackUrl']?.toString(),
          sha256: m['sha256']?.toString(),
          mimeType: m['mimeType']?.toString(),
          width: TypeCasting.asIntOrNull(m['width']),
          height: TypeCasting.asIntOrNull(m['height']),
          blurhash: m['blurhash']?.toString(),
        );
      }).where((m) => m.url != null || (m.cid?.isNotEmpty ?? false)).toList();
    }
    // Fallback: if no media array but imageUrl exists
    if (media.isEmpty && json['imageUrl'] != null) {
      final url = json['imageUrl'].toString();
      if (url.isNotEmpty) {
        media = [MediaAttachment(url: url)];
      }
    }

    return Post(
      id: json['id']?.toString() ?? '',
      content: json['content']?.toString() ?? '',
      timestamp: DateTime.tryParse(json['timestamp']?.toString() ?? '')
        ?? DateTime.now(),
      media: media,
      replyCount: TypeCasting.asInt(json['replyCount']),
      repostCount: TypeCasting.asInt(json['repostCount']),
      likeCount: TypeCasting.asInt(json['likeCount']),
      wotScore: TypeCasting.asDouble(json['wotScore']),
      isBoostedByNetwork: json['boostedByNetwork'] as bool? ?? false,
      tags: TypeCasting.asStringList(json['tags']),
      parentId: json['parentId']?.toString(),
      author: Profile(
        pubkey: pubkey,
        nickname: nickname ??
          (pubkey.length > 8 ? pubkey.substring(0, 8) : 'anon'),
        avatarUrl: authorJson['avatarUrl']?.toString(),
        wotScore: TypeCasting.asDouble(authorJson['wotScore']),
      ),
      aggregatedContext: aggregatedContext,
    );
  }

  /// Deserializes a list of posts from JSON array
  static List<Post> fromJsonList(List<dynamic> items) {
    return items
      .map((item) => fromJson(item as Map<String, Object?>))
      .toList();
  }
}
