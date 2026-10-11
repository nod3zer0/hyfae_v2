import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import '../models/post.dart';
import '../models/profile.dart';
import '../../src/core/contracts/backend_endpoints.dart';

/// The edition group of one post (i18n tickets 04-06): the lazy
/// post.editions side-load a card issues to learn its group. The op
/// answers EditionSummary rows (id/lang/author/content/timestamp) —
/// enough for the switcher and the displayed edition's prose, NOT
/// engagement rows: merged counts (scope 5) therefore sum what the
/// feed rows themselves carried, and side-loaded members contribute
/// content and language, not their (absent) counters.
///
/// post.editions also runs ticket 05's bounded cross-node fetch on
/// the backend before answering, so a group this node only partially
/// holds can widen on this very read — the op answers with the merged
/// group or the held-only group within its bounded timeout, never a
/// hang.
final postEditionsProvider = FutureProvider.autoDispose
    .family<List<Post>, String>((ref, postId) async {
  final Map<String, dynamic> resp = await EngineHelper.sendQuery(
    engine: ref.read(engineProvider),
    module: BackendEndpoints.postModule,
    operation: BackendEndpoints.postEditions,
    payload: <String, Object?>{'id': postId},
  );
  final List<dynamic>? editions = resp['editions'] as List?;
  if (editions == null || editions.isEmpty) {
    return const <Post>[];
  }
  final List<Post> members = <Post>[];
  for (final dynamic e in editions) {
    final Map<String, Object?> row = (e as Map).cast<String, Object?>();
    final String id = row['id']?.toString() ?? '';
    if (id.isEmpty) continue;
    // A member's author is a bare pubkey (EditionSummary carries no
    // kind-0): the switcher shows languages, not names, and the
    // displayed edition keeps the card's own post author when the
    // group shares one (the common case). A different-author edition
    // is a translation by someone else — its author line shows the
    // short pubkey, honest for a stranger the node knows nothing
    // else about.
    final String lang = row['lang']?.toString() ?? '';
    final int ts = (row['timestamp'] as num?)?.toInt() ?? 0;
    members.add(
      Post(
        id: id,
        author: Profile(pubkey: row['author']?.toString() ?? ''),
        content: row['content']?.toString() ?? '',
        timestamp: DateTime.fromMillisecondsSinceEpoch(ts * 1000),
        lang: lang.isEmpty ? null : lang,
      ),
    );
  }
  // Oldest-first from the backend's EditionGroup walk; re-derived here
  // because the pure picker must not depend on caller-supplied order.
  members.sort((a, b) => a.timestamp.compareTo(b.timestamp));
  return members;
});
