import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/ffi/hyfae_engine.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';

/// One row in the "spelling group" tooltip under a tag filter — the other
/// spelling, who declared it, and when (so the tooltip can say "2 declarers
/// pinned `#dune-herbert` to `#dune`, latest from `@alice`"). The backend's
/// `ratings.aliasesFor` returns declarer-tagged entries by design: trust-
/// weighting is always the caller's read-side job (shelf-mentions ticket
/// 02), so the count badge can only ever be a raw declarer headcount, never
/// an averaged vote weight.
class AliasEntry {
  const AliasEntry({
    required this.otherTag,
    required this.declarerPubkey,
    required this.createdAt,
  });

  final String otherTag;
  final String declarerPubkey;
  final DateTime createdAt;

  static AliasEntry fromJson(Map<String, Object?> json) {
    final int createdAtSec = (json['createdAt'] as num?)?.toInt() ?? 0;
    return AliasEntry(
      otherTag: json['otherTag'] as String? ?? '',
      declarerPubkey: json['declarerPubkey'] as String? ?? '',
      createdAt: DateTime.fromMillisecondsSinceEpoch(
        createdAtSec * 1000,
        isUtc: true,
      ),
    );
  }
}

/// All declarer-tagged aliases under one tag — the tooltip's data source.
final aliasesForProvider = FutureProvider.autoDispose
    .family<List<AliasEntry>, String>((ref, tag) async {
  final engine = ref.watch(engineProvider);
  final payload = await EngineHelper.sendQuery(
    engine: engine,
    module: BackendEndpoints.ratingModule,
    operation: BackendEndpoints.ratingAliasesFor,
    payload: <String, Object?>{'tag': tag},
  );
  final Object? rows = payload['aliases'];
  if (rows is! List) return const <AliasEntry>[];
  return rows
      .whereType<Map>()
      .map((row) => AliasEntry.fromJson(row.cast<String, Object?>()))
      .toList(growable: false);
});

/// Fire-and-forget declare; the shape is fire-and-wait-for-ack, not a
/// query — the only thing the UI takes back is whether the event
/// published (a snackbar on failure). EngineHelper.sendCommand's
/// error-branch already surfaces errors; nothing to decode here.
Future<void> declareAlias(
  HyfaeEngine engine, // ignore: avoid_types_on_closure_parameters
  String tagA,
  String tagB,
) async {
  await EngineHelper.sendCommand(
    engine: engine,
    module: BackendEndpoints.ratingModule,
    operation: BackendEndpoints.ratingDeclareAlias,
    payload: <String, Object?>{'tagA': tagA, 'tagB': tagB},
  );
}
