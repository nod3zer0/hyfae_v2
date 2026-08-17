import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../wiki/models/wiki_block.dart';

/// One-shot fetch of the wiki article(s), if any, attached to a post — no live
/// push event exists for "post got new wiki context" yet, so a family
/// FutureProvider (rather than a Notifier + subscription) is the right weight.
final postWikiContextProvider =
    FutureProvider.autoDispose.family<List<WikiBlock>, String>((ref, postId) async {
  final Map<String, Object?> payload = await EngineHelper.sendQuery(
    engine: ref.read(engineProvider),
    module: 'wiki',
    operation: BackendEndpoints.wikiGetPostContext,
    payload: {'postId': postId},
  );
  final Object? items = payload['items'];
  if (items is! List) return const [];
  return items.whereType<Map>().map((raw) {
    final m = raw.cast<String, Object?>();
    return WikiBlock(
      id: m['id']?.toString() ?? '',
      author: m['author']?.toString() ?? 'anon',
      content: m['content']?.toString() ?? '',
      wotScore: (m['wotScore'] as num?)?.toDouble() ?? 0,
    );
  }).toList(growable: false);
});
