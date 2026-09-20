import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import '../models/post.dart';
import '../models/serializers/post_serializer.dart';

/// The shelf — one author's public activity page, optionally scoped to a
/// tag (story 2/3). The query is one-shot per (author, tag) pair: switching
/// the tag dropdown re-keys the provider and refetches. Unscoped (no tag)
/// returns the author's whole history; the tag is carried as-is to the
/// backend (no alias expansion — the spec matches literal spellings here).
final shelfProvider = FutureProvider.autoDispose
    .family<List<Post>, ShelfKey>((ref, key) async {
  final engine = ref.watch(engineProvider);
  final payload = await EngineHelper.sendQuery(
    engine: engine,
    module: BackendEndpoints.postModule,
    operation: BackendEndpoints.postShelf,
    payload: <String, Object?>{
      'author': key.author,
      if (key.tag != null) 'tag': key.tag,
    },
  );
  final Object? rows = payload['posts'];
  if (rows is! List) return const <Post>[];
  return rows
      .whereType<Map>()
      .map((row) => PostSerializer.fromJson(row.cast<String, Object?>()))
      .toList(growable: false);
});

/// Identifies one shelf query. Null [tag] = everything the author posted.
class ShelfKey {
  const ShelfKey({required this.author, this.tag});

  final String author;
  final String? tag;

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      (other is ShelfKey && other.author == author && other.tag == tag);

  @override
  int get hashCode => Object.hash(author, tag);
}
