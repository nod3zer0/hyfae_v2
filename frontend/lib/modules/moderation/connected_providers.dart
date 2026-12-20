import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import 'connected_models.dart';

final networkContextProvider = FutureProvider.autoDispose
    .family<NetworkContext, String>((ref, pubkey) async {
      final payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.moderationModule,
            operation: BackendEndpoints.moderationNetworkContext,
            payload: {'pubkey': pubkey},
            retries: 2,
          );
      return NetworkContext.fromJson(payload);
    });

final curatedListsProvider = FutureProvider.autoDispose<List<CuratedList>>((
  ref,
) async {
  final payload = await ref
      .read(engineProvider)
      .query(
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationCuratedListIndex,
        retries: 2,
      );
  return (payload['items'] as List<Object?>? ?? const [])
      .map((row) => CuratedList.fromJson((row as Map).cast<String, Object?>()))
      .toList(growable: false);
});

class CuratedListRef {
  const CuratedListRef({required this.author, required this.listId});
  final String author;
  final String listId;
  @override
  bool operator ==(Object other) =>
      other is CuratedListRef &&
      other.author == author &&
      other.listId == listId;
  @override
  int get hashCode => Object.hash(author, listId);
}

final curatedListDetailProvider = FutureProvider.autoDispose
    .family<CuratedListDetail, CuratedListRef>((ref, listRef) async {
      final payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.moderationModule,
            operation: BackendEndpoints.moderationCuratedListGet,
            payload: {'author': listRef.author, 'listId': listRef.listId},
            retries: 2,
          );
      return CuratedListDetail.fromJson(payload);
    });

final reportDetailProvider = FutureProvider.autoDispose
    .family<ReportDetail, String>((ref, reportEventId) async {
      final payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.moderationModule,
            operation: BackendEndpoints.moderationReportDetail,
            payload: {'reportEventId': reportEventId},
            retries: 2,
          );
      return ReportDetail.fromJson(payload);
    });

final labelDefinitionsProvider =
    FutureProvider.autoDispose<List<LabelDefinition>>((ref) async {
      final payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.moderationModule,
            operation: BackendEndpoints.moderationLabelDefinitionList,
            retries: 2,
          );
      return (payload['items'] as List<Object?>? ?? const [])
          .map(
            (row) =>
                LabelDefinition.fromJson((row as Map).cast<String, Object?>()),
          )
          .toList(growable: false);
    });

final effectPreferencesProvider = FutureProvider.autoDispose<EffectPreferences>(
  (ref) async {
    final payload = await ref
        .read(engineProvider)
        .query(
          module: BackendEndpoints.moderationModule,
          operation: BackendEndpoints.moderationEffectPrefsGet,
          retries: 2,
        );
    return EffectPreferences.fromJson(payload);
  },
);

Future<Map<String, Object?>> connectedModerationCommand(
  WidgetRef ref, {
  required String operation,
  Map<String, Object?> payload = const {},
}) async {
  final event = await EngineHelper.sendRequest(
    engine: ref.read(engineProvider),
    module: BackendEndpoints.moderationModule,
    operation: operation,
    type: EngineOperationType.command,
    payload: payload,
  );
  if (event.type == 'error') {
    throw Exception(event.payload['message'] ?? 'Moderation action failed');
  }
  return event.payload;
}

void invalidateConnectedModeration(
  WidgetRef ref, {
  String? pubkey,
  String? reportEventId,
  CuratedListRef? list,
}) {
  if (pubkey != null) ref.invalidate(networkContextProvider(pubkey));
  if (reportEventId != null) {
    ref.invalidate(reportDetailProvider(reportEventId));
  }
  if (list != null) ref.invalidate(curatedListDetailProvider(list));
  ref.invalidate(curatedListsProvider);
  ref.invalidate(labelDefinitionsProvider);
  ref.invalidate(effectPreferencesProvider);
}
