import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine_provider.dart';
import '../engine/engine_helper.dart';
import '../models/post.dart';
import '../models/serializers/post_serializer.dart';

/// Watched posts with the most comments in the backend's recency window.
/// This is local activity, never a claim about every discussion on Nostr.
final activeThreadsProvider = FutureProvider.autoDispose<List<Post>>((
  ref,
) async {
  final payload = await ref
      .read(engineProvider)
      .query(
        module: BackendEndpoints.commentModule,
        operation: BackendEndpoints.commentActiveThreads,
        payload: const {'limit': 5},
      );
  final rows = payload['threads'] as List? ?? const [];
  return rows
      .map((row) {
        final json = Map<String, Object?>.from(row as Map);
        final post = PostSerializer.fromJson(json);
        return post.copyWith(
          replyCount:
              (json['commentCount'] as num?)?.toInt() ?? post.replyCount,
        );
      })
      .toList(growable: false);
});
