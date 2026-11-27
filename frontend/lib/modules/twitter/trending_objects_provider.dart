import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';

/// One object reference (the objects feature, .scratch/objects/spec.md):
/// a link object ("url", the normalized URL) or a media object
/// ("sha256", the attachment's hex hash) — the census's wire vocabulary
/// and the subscription store's kinds; nothing else may join them.
class ObjectRef {
  const ObjectRef({required this.kind, required this.value});

  factory ObjectRef.fromJson(Map<String, Object?> row) {
    return ObjectRef(
      kind: (row['kind'] ?? row['Kind'])?.toString() ?? '',
      value: (row['value'] ?? row['Value'])?.toString() ?? '',
    );
  }

  final String kind;
  final String value;

  bool get isValid =>
      (kind == 'url' || kind == 'sha256') && value.isNotEmpty;

  Map<String, Object?> toJson() => <String, Object?>{'kind': kind, 'value': value};

  @override
  bool operator ==(Object other) =>
      other is ObjectRef && other.kind == kind && other.value == value;

  @override
  int get hashCode => Object.hash(kind, value);

  @override
  String toString() => '$kind:$value';
}

/// One row of the objects census (post.trendingObjects, feed tailoring):
/// the object, its kind, and how many held posts carried it inside the
/// recent window. The tag census's own contract applies unchanged — a
/// LOCAL truth over what this node ingests, copy scoped to "in your
/// network", a count is entry into the idea space never a moderation
/// statement. Blocked marks the user's own object-block verdict, which
/// consumers strike from one read.
class TrendingObjectView {
  const TrendingObjectView({required this.ref, required this.count, required this.blocked});

  factory TrendingObjectView.fromJson(Map<String, Object?> row) {
    final Object? rawRef = row['ref'] ?? row['Ref'];
    return TrendingObjectView(
      ref: rawRef is Map
          ? ObjectRef.fromJson(rawRef.cast<String, Object?>())
          : const ObjectRef(kind: '', value: ''),
      count: int.tryParse(
              ((row['count'] ?? row['Count']) ?? '').toString()) ??
          0,
      blocked: row['blocked'] == true || row['Blocked'] == true,
    );
  }

  final ObjectRef ref;
  final int count;
  final bool blocked;
}

/// The recency-windowed object census, busiest first. A FutureProvider
/// autoDispose family for the same reason the tag census is one:
/// nothing to write, and every consumer (activity cards, the Objects
/// screen) invalidates or re-reads on its own events. The default
/// window rides the backend's own default (48h).
final trendingObjectsProvider = FutureProvider.autoDispose
    .family<List<TrendingObjectView>, int>((ref, limit) async {
  final Map<String, Object?> payload = await EngineHelper.sendQuery(
    engine: ref.watch(engineProvider),
    module: BackendEndpoints.postModule,
    operation: BackendEndpoints.postTrendingObjects,
    payload: <String, Object?>{
      if (limit > 0) 'limit': limit,
    },
  );
  final Object? raw = payload['objects'];
  if (raw is! List) return const <TrendingObjectView>[];
  return raw
      .whereType<Map>()
      .map((row) => TrendingObjectView.fromJson(row.cast<String, Object?>()))
      .toList(growable: false);
});

/// The census read every blocked object rides too — the Objects screen
/// needs the blocked rows visible to offer undo, so this provider does
/// NOT strike them (the callers do, from [objectSubscriptionsProvider]
/// state plus the row's own flag).
final blockedObjectsProvider =
    FutureProvider.autoDispose<List<ObjectRef>>((ref) async {
  final Map<String, Object?> payload = await EngineHelper.sendQuery(
    engine: ref.watch(engineProvider),
    module: BackendEndpoints.postModule,
    operation: BackendEndpoints.postBlockedObjects,
  );
  final Object? raw = payload['objects'];
  if (raw is! List) return const <ObjectRef>[];
  return raw
      .whereType<Map>()
      .map((row) => ObjectRef.fromJson(row.cast<String, Object?>()))
      .where((ObjectRef ref) => ref.isValid)
      .toList(growable: false);
});

/// The device-local object-block verdicts (grilling Q10): strike one
/// object from the census and empty its feed slice. Lighter than the
/// tag block by design — no purge, no ingest gate; the posts carrying
/// it stay governed by their own verdicts.
Future<void> blockObject(WidgetRef ref, ObjectRef target) async {
  await EngineHelper.sendQuery(
    engine: ref.read(engineProvider),
    module: BackendEndpoints.postModule,
    operation: BackendEndpoints.postBlockObject,
    payload: target.toJson(),
  );
  ref.invalidate(trendingObjectsProvider);
  ref.invalidate(blockedObjectsProvider);
}

Future<void> unblockObject(WidgetRef ref, ObjectRef target) async {
  await EngineHelper.sendQuery(
    engine: ref.read(engineProvider),
    module: BackendEndpoints.postModule,
    operation: BackendEndpoints.postUnblockObject,
    payload: target.toJson(),
  );
  ref.invalidate(trendingObjectsProvider);
  ref.invalidate(blockedObjectsProvider);
}
