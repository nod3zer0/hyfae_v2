import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../wiki/models/wiki_block.dart';

/// One-shot fetch of the wiki article(s) attached to a post (post.getContext,
/// ticket 27) — no live push event exists for "post got new wiki context"
/// yet, so a family FutureProvider (rather than a Notifier + subscription)
/// is the right weight.
final postWikiContextProvider =
    FutureProvider.autoDispose.family<List<WikiBlock>, String>((ref, postId) async {
  final Map<String, Object?> payload = await EngineHelper.sendQuery(
    engine: ref.read(engineProvider),
    module: BackendEndpoints.postModule,
    operation: BackendEndpoints.postGetWikiContext,
    payload: <String, Object?>{'postId': postId},
  );
  final Object? items = payload['contexts'];
  if (items is! List) return const <WikiBlock>[];
  return items.whereType<Map>().map((raw) {
    final Map<String, Object?> m = raw.cast<String, Object?>();
    // ContextEntry: {context: PostWikiContext, wotScore}. The context card
    // keys on the pinned revision id, and the joined revision's content is
    // what renders (empty when this node only has the reference).
    final Map<String, Object?> ctx =
        (m['context'] as Map?)?.cast<String, Object?>() ?? const <String, Object?>{};
    final Map<String, Object?>? rev =
        (ctx['revision'] as Map?)?.cast<String, Object?>();
    return WikiBlock(
      id: ctx['revisionId']?.toString() ?? '',
      author: ctx['authorPubkey']?.toString() ?? 'anon',
      content: rev?['content']?.toString() ?? '',
      wotScore: (m['wotScore'] as num?)?.toDouble() ?? 0,
    );
  }).toList(growable: false);
});
