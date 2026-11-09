import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';

/// One row of the tag census (post.tagCounts, ui-rework ticket 10): a
/// flat tag and how many held posts carry it. A count is entry into
/// the idea space — the rail and browser render it and nothing more,
/// never a moderation statement or an endorsement. Blocked marks the
/// tag-block verdict's shadow on the row (wayfinder ticket 03): the
/// browser strikes the row and the rail omits it.
class TagCountView {
  const TagCountView({
    required this.tag,
    required this.count,
    this.blocked = false,
    this.members = const <String>[],
    this.displayTag,
  });

  factory TagCountView.fromJson(Map<String, Object?> row) {
    String str(Object? key, Object? fallbackKey) =>
        (row[key] ?? row[fallbackKey])?.toString() ?? '';
    return TagCountView(
      tag: str('tag', 'Tag'),
      count: int.tryParse(str('count', 'Count')) ?? 0,
      blocked: row['blocked'] == true || row['Blocked'] == true,
      members:
          (row['members'] as List?)?.whereType<String>().toList(
            growable: false,
          ) ??
          const <String>[],
      displayTag: row['displayTag'] as String?,
    );
  }

  final String tag;
  final int count;
  final bool blocked;
  final List<String> members;
  final String? displayTag;

  /// Pre-shared responses carry only [tag], which remains one literal member.
  List<String> get exactMembers => members.isEmpty ? <String>[tag] : members;
  bool get merged => exactMembers.length > 1 || displayTag?.isNotEmpty == true;
}

/// The tag census over held posts, most-used first. A FutureProvider:
/// there is nothing to write — surfaces invalidate it (pin/unpin, a
/// compose, a pull-to-refresh) and the next read is current.
final tagCountsProvider = FutureProvider.autoDispose
    .family<List<TagCountView>, String>((ref, prefix) async {
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: ref.watch(engineProvider),
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postTagCounts,
        payload: <String, Object?>{'prefix': prefix},
      );
      final Object? raw = payload['tags'];
      if (raw is! List) return const <TagCountView>[];
      return raw
          .whereType<Map>()
          .map((row) => TagCountView.fromJson(row.cast<String, Object?>()))
          .toList(growable: false);
    });
