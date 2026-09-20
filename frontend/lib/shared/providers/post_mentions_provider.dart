import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import '../models/post.dart';
import '../models/serializers/post_serializer.dart';

/// Reverse-lookup backlinks for one post — the "N posts mention this"
/// panel (story 17). One watch per post ID. The panel itself is the list;
/// the count badge on a collapsed card is just `.length`.
final postMentionBacklinksProvider = FutureProvider.autoDispose
    .family<List<Post>, String>((ref, postId) async {
  final engine = ref.watch(engineProvider);
  final payload = await EngineHelper.sendQuery(
    engine: engine,
    module: BackendEndpoints.postModule,
    operation: BackendEndpoints.postMentions,
    payload: <String, Object?>{'postId': postId},
  );
  final Object? rows = payload['posts'];
  if (rows is! List) return const <Post>[];
  return rows
      .whereType<Map>()
      .map((row) => PostSerializer.fromJson(row.cast<String, Object?>()))
      .toList(growable: false);
});
