import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import '../models/storage_models.dart';

/// Public storage operations only. No request contains an account, key, path,
/// DSN or arbitrary object selector; the authenticated engine supplies scope.
class StorageService {
  const StorageService(this._ref);
  final Ref _ref;

  Future<Map<String, Object?>> _query(
    String operation, {
    Map<String, Object?> payload = const <String, Object?>{},
    Duration timeout = const Duration(seconds: 8),
  }) {
    return EngineHelper.sendQuery(
      engine: _ref.read(engineProvider),
      module: BackendEndpoints.storageModule,
      operation: operation,
      payload: payload,
      timeout: timeout,
    );
  }

  Future<StorageSummary> summary() async =>
      StorageSummary.fromJson(await _query(BackendEndpoints.storageSummary));

  Future<List<PersonUsage>> people() async {
    final response = await _query(BackendEndpoints.storagePeople);
    return _rows(
      response['people'],
    ).map(PersonUsage.fromJson).toList(growable: false);
  }

  Future<List<TagUsage>> tags() async {
    final response = await _query(BackendEndpoints.storageTags);
    return _rows(
      response['tags'],
    ).map(TagUsage.fromJson).toList(growable: false);
  }

  Future<List<CategoryUsage>> categories() async {
    final response = await _query(BackendEndpoints.storageCategories);
    return _rows(
      response['categories'],
    ).map(CategoryUsage.fromJson).toList(growable: false);
  }

  Future<StoredMediaPage> media({int limit = 200, int offset = 0}) async {
    final response = await _query(
      BackendEndpoints.storageMedia,
      payload: <String, Object?>{'limit': limit, 'offset': offset},
    );
    return StoredMediaPage.fromJson(response);
  }

  Future<List<ProtectedStorageRow>> protectedInventory() async {
    final response = await _query(BackendEndpoints.storageProtected);
    return _rows(
      response['rows'],
    ).map(ProtectedStorageRow.fromJson).toList(growable: false);
  }

  Future<PurgePreview> previewPurge(PurgeRequest request) async {
    return PurgePreview.fromJson(
      await _query(
        BackendEndpoints.storagePurgePreview,
        payload: request.toJson(),
      ),
    );
  }

  Future<PurgeResult> executePurge(PurgeRequest request) async {
    final result = PurgeResult.fromJson(
      await _query(
        BackendEndpoints.storagePurgeExecute,
        payload: request.toJson(),
        timeout: const Duration(minutes: 3),
      ),
    );
    return result;
  }

  Future<CompactResult> compact() async {
    final result = CompactResult.fromJson(
      await _query(
        BackendEndpoints.storageCompact,
        timeout: const Duration(minutes: 5),
      ),
    );
    return result;
  }

  Future<MediaStats> mediaStats() async {
    final response = await EngineHelper.sendQuery(
      engine: _ref.read(engineProvider),
      module: BackendEndpoints.mediaModule,
      operation: BackendEndpoints.mediaStats,
    );
    return MediaStats.fromJson(response);
  }

  Future<void> setMediaPinned(StoredMediaItem item, bool pinned) async {
    if (item.cid.isEmpty) {
      throw Exception('media pin requires a CID');
    }
    await EngineHelper.sendCommand(
      engine: _ref.read(engineProvider),
      module: BackendEndpoints.mediaModule,
      operation: pinned
          ? BackendEndpoints.mediaPin
          : BackendEndpoints.mediaUnpin,
      payload: <String, Object?>{'cid': item.cid},
    );
  }
}

final storageServiceProvider = Provider<StorageService>(StorageService.new);

final storageSummaryProvider = FutureProvider<StorageSummary>(
  (ref) => ref.watch(storageServiceProvider).summary(),
);
final storagePeopleProvider = FutureProvider<List<PersonUsage>>(
  (ref) => ref.watch(storageServiceProvider).people(),
);
final storageTagsProvider = FutureProvider<List<TagUsage>>(
  (ref) => ref.watch(storageServiceProvider).tags(),
);
final storageCategoriesProvider = FutureProvider<List<CategoryUsage>>(
  (ref) => ref.watch(storageServiceProvider).categories(),
);
final storageMediaProvider = FutureProvider<StoredMediaPage>(
  (ref) => ref.watch(storageServiceProvider).media(),
);
final storageProtectedProvider = FutureProvider<List<ProtectedStorageRow>>(
  (ref) => ref.watch(storageServiceProvider).protectedInventory(),
);
final mediaStatsProvider = FutureProvider<MediaStats>(
  (ref) => ref.watch(storageServiceProvider).mediaStats(),
);

/// Family reads keep a person's detail isolated from the global list and still
/// use the same active-account, non-additive storage.people response.
final personStorageProvider = FutureProvider.family<PersonUsage?, String>((
  ref,
  pubkey,
) async {
  final people = await ref.watch(storagePeopleProvider.future);
  for (final person in people) {
    if (person.pubkey == pubkey) return person;
  }
  return null;
});

final tagStorageProvider = FutureProvider.family<TagUsage?, String>((
  ref,
  tag,
) async {
  final rows = await ref.watch(storageTagsProvider.future);
  for (final row in rows) {
    if (row.isExactTag && row.exactTags.single == tag) return row;
  }
  return null;
});

/// Riverpod 3 keeps WidgetRef, Ref and ProviderContainer as distinct
/// invalidation owners; all expose the same invalidate API used here.
void invalidateStorage(dynamic ref) {
  ref
    ..invalidate(storageSummaryProvider)
    ..invalidate(storagePeopleProvider)
    ..invalidate(storageTagsProvider)
    ..invalidate(storageCategoriesProvider)
    ..invalidate(storageMediaProvider)
    ..invalidate(storageProtectedProvider)
    ..invalidate(mediaStatsProvider);
}

List<Map<String, Object?>> _rows(Object? value) => value is List
    ? value
          .whereType<Map>()
          .map(
            (Map row) => row.map(
              (Object? key, Object? value) => MapEntry(key.toString(), value),
            ),
          )
          .toList(growable: false)
    : const <Map<String, Object?>>[];
