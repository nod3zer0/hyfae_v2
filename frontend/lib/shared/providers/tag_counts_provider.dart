import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/ffi/hyfae_engine.dart';
import '../engine/engine_helper.dart';
import '../../modules/feed/post_ingested_signal_provider.dart';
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

/// The tag census over held posts, most-used first. A FutureProvider
/// that also watches the ingest signal: the census is over HELD posts,
/// and ingest lands posts continuously (the session-budget design's
/// whole point) — a count read once at boot showed zeros while the
/// feeds filled (the 16:2x live run: YOUR TAGS all zero mid-session,
/// correct after a reload). Every post.ingested tick re-runs the
/// census; the autoDispose family keeps it off surfaces that aren't
/// rendering counts.
final tagCountsProvider = FutureProvider.autoDispose
    .family<List<TagCountView>, String>((ref, prefix) {
      ref.watch(postIngestedSignalProvider);
      return _readTagCounts(ref, ref.watch(engineProvider), prefix);
    });

const Duration _tagCountsCatchUpDelay = Duration(seconds: 10);

final Map<
  ({HyfaeEngine engine, String prefix}),
  ({int startedTick, Future<List<TagCountView>> future})
>
_tagCountsInFlight =
    <
      ({HyfaeEngine engine, String prefix}),
      ({int startedTick, Future<List<TagCountView>> future})
    >{};

/// Shares each prefix's active census and catches up sequentially when ingest
/// arrived during it. Riverpod invalidation may replace the provider future;
/// it must not multiply the engine query underneath it.
Future<List<TagCountView>> _readTagCounts(
  Ref ref,
  HyfaeEngine engine,
  String prefix,
) async {
  final key = (engine: engine, prefix: prefix);
  while (true) {
    final read = _tagCountsInFlight.putIfAbsent(key, () {
      final int startedTick = ref.read(postIngestedSignalProvider);
      late final Future<List<TagCountView>> future;
      future = _fetchTagCounts(engine, prefix).whenComplete(() {
        if (identical(_tagCountsInFlight[key]?.future, future)) {
          _tagCountsInFlight.remove(key);
        }
      });
      return (startedTick: startedTick, future: future);
    });
    final List<TagCountView> rows = await read.future;
    if (!ref.mounted) return rows;
    if (read.startedTick == ref.read(postIngestedSignalProvider)) return rows;
    // A census slower than the ingest signal must not rerun back-to-back
    // forever. The delayed next iteration reads the latest tick, so no update
    // is lost and queued foreground work gets an idle connection window.
    await Future<void>.delayed(_tagCountsCatchUpDelay);
    if (!ref.mounted) return rows;
  }
}

Future<List<TagCountView>> _fetchTagCounts(
  HyfaeEngine engine,
  String prefix,
) async {
  final Map<String, Object?> payload = await engine.query(
    module: BackendEndpoints.postModule,
    operation: BackendEndpoints.postTagCounts,
    payload: <String, Object?>{'prefix': prefix},
    // A tag census over the FTS index is a real await on the browser tier;
    // idempotent reads may retry after cancelling the timed-out attempt.
    timeout: const Duration(seconds: 20),
    retries: 2,
  );
  final Object? raw = payload['tags'];
  if (raw is! List) return const <TagCountView>[];
  return raw
      .whereType<Map>()
      .map((row) => TagCountView.fromJson(row.cast<String, Object?>()))
      .toList(growable: false);
}

/// The subscription home's new-state input (the sweep's grilling,
/// Q3/Q9): the newest held post's timestamp per tag. The Tags screen
/// compares each row against that tag's last visit for the
/// qualitative 'new posts since date' line - the local pool only.
final tagNewestProvider = FutureProvider.autoDispose<Map<String, int>>((
  ref,
) async {
  final payload = await ref
      .watch(engineProvider)
      .query(
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postTagNewest,
        // Same OPFS congestion family: idempotent read, retry.
        retries: 2,
      );
  final raw = payload['newest'];
  if (raw is! Map) return const <String, int>{};
  return <String, int>{
    for (final entry in raw.entries)
      if (entry.value is num)
        entry.key.toString(): (entry.value! as num).toInt(),
  };
});

/// The last time a tag's feed slice was opened (unix seconds). The
/// subscription home's "new" comparison point: the newest held post
/// newer than this means the tag has unseen posts - the qualitative
/// line renders from that comparison, never a numeric unread.
final tagLastVisitedProvider = FutureProvider.autoDispose.family<int, String>((
  ref,
  tag,
) async {
  final prefs = await SharedPreferences.getInstance();
  return prefs.getInt('tag_last_visited:$tag') ?? 0;
});

Future<void> markTagVisited(dynamic ref, String tag) async {
  final prefs = await SharedPreferences.getInstance();
  await prefs.setInt(
    'tag_last_visited:$tag',
    DateTime.now().millisecondsSinceEpoch ~/ 1000,
  );
  ref.invalidate(tagLastVisitedProvider(tag));
}
