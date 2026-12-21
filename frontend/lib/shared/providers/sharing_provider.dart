import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import '../models/sharing_models.dart';

class SharingService {
  const SharingService(this._ref);
  final Ref _ref;

  Future<Map<String, Object?>> _query(
    String operation, {
    Map<String, Object?> payload = const <String, Object?>{},
    Duration timeout = const Duration(seconds: 12),
  }) {
    return _ref
        .read(engineProvider)
        .query(
          module: BackendEndpoints.sharingModule,
          operation: operation,
          payload: payload,
          timeout: timeout,
          retries: 2,
        );
  }

  Future<SharingPolicy> policy() async => SharingPolicy.fromJson(
    _mapPayload(
      _mapPayload(await _query(BackendEndpoints.sharingPolicyGet))['policy'],
    ),
  );

  Future<SharingPolicy> savePolicy(SharingPolicy policy) async {
    final event = await _ref
        .read(engineProvider)
        .request(
          module: BackendEndpoints.sharingModule,
          operation: BackendEndpoints.sharingPolicySet,
          type: EngineOperationType.command,
          payload: <String, Object?>{'policy': policy.toJson()},
          timeout: const Duration(seconds: 12),
        );
    if (event.type == 'error') {
      throw StateError(event.payload.toString());
    }
    return SharingPolicy.fromJson(
      _mapPayload(_mapPayload(event.payload)['policy']),
    );
  }

  Future<SharingPolicy> resetPolicy() async {
    final event = await _ref
        .read(engineProvider)
        .request(
          module: BackendEndpoints.sharingModule,
          operation: BackendEndpoints.sharingPolicyReset,
          type: EngineOperationType.command,
          timeout: const Duration(seconds: 12),
        );
    if (event.type == 'error') {
      throw StateError(event.payload.toString());
    }
    return SharingPolicy.fromJson(
      _mapPayload(_mapPayload(event.payload)['policy']),
    );
  }

  Future<Map<String, Object?>> enrollDevice(String proofJson) async {
    final decoded = jsonDecode(proofJson);
    if (decoded is! Map) {
      throw const FormatException('Device proof must be one JSON object');
    }
    final event = await _ref
        .read(engineProvider)
        .request(
          module: BackendEndpoints.sharingModule,
          operation: BackendEndpoints.sharingDeviceEnroll,
          type: EngineOperationType.command,
          payload: <String, Object?>{'proof': _mapPayload(decoded)},
          timeout: const Duration(seconds: 12),
        );
    if (event.type == 'error') throw StateError(event.payload.toString());
    return _mapPayload(_mapPayload(event.payload)['roster']);
  }

  Future<Map<String, Object?>> revokeDevice(String pubkey) async {
    final event = await _ref
        .read(engineProvider)
        .request(
          module: BackendEndpoints.sharingModule,
          operation: BackendEndpoints.sharingDeviceRevoke,
          type: EngineOperationType.command,
          payload: <String, Object?>{'pubkey': pubkey},
          timeout: const Duration(seconds: 12),
        );
    if (event.type == 'error') throw StateError(event.payload.toString());
    return _mapPayload(_mapPayload(event.payload)['roster']);
  }

  // Applies the editor's optional acquisition/retention intent through their
  // existing modules. These are independent operations from serving permission.
  Future<void> applyCollectionIntent(
    SharingRule rule, {
    required bool retain,
    required bool subscribe,
  }) async {
    final family = (await status()).familyId;
    final resource = rule.resource;
    String? retentionScope;
    String? subject;
    late final String value;
    switch (resource.scope) {
      case 'own':
        retentionScope = 'person:$family';
        subject = 'person';
        value = family;
      case 'author':
        retentionScope = 'person:${resource.value}';
        subject = 'person';
        value = resource.value;
      case 'tag':
        retentionScope = 'exact-tag:${resource.value}';
        subject = 'tag';
        value = resource.value;
      case 'thread':
        subject = 'thread-content';
        value = resource.value;
    }
    if (retain && retentionScope != null) {
      await _ref
          .read(engineProvider)
          .command(
            module: BackendEndpoints.retentionModule,
            operation: BackendEndpoints.retentionSet,
            payload: <String, Object?>{
              'scope': retentionScope,
              'limits': <String, Object?>{},
            },
            timeout: const Duration(seconds: 12),
          );
    }
    if (subscribe && subject != null && value.isNotEmpty) {
      await _ref
          .read(engineProvider)
          .command(
            module: BackendEndpoints.retentionModule,
            operation: BackendEndpoints.retentionSubscriptionSet,
            payload: <String, Object?>{'subject': subject, 'value': value},
            timeout: const Duration(seconds: 12),
          );
    }
  }

  Future<SimulationResult> simulate(ServeRequest request) async {
    final response = await _query(
      BackendEndpoints.sharingPolicySimulate,
      payload: request.toJson(),
    );
    return SimulationResult.fromJson(response);
  }

  Future<AvailabilitySnapshot> status() => _query(
    BackendEndpoints.sharingStatusGet,
  ).then(AvailabilitySnapshot.fromJson);

  Future<CreatorAvailability> creator(String pubkey) => _query(
    BackendEndpoints.sharingCreatorGet,
    payload: <String, Object?>{'pubkey': pubkey},
  ).then(CreatorAvailability.fromJson);

  Future<List<ContentItem>> content(ContentQuery query) async {
    final response = await _query(
      BackendEndpoints.sharingContentList,
      payload: query.toJson(),
    );
    return _mapsPayload(
      response['items'],
    ).map(ContentItem.fromJson).toList(growable: false);
  }

  Future<List<ServeObservation>> activity({String direction = ''}) async {
    final response = await _query(
      BackendEndpoints.sharingActivityList,
      payload: <String, Object?>{'direction': direction, 'limit': 200},
    );
    return _mapsPayload(
      response['observations'],
    ).map(ServeObservation.fromJson).toList(growable: false);
  }
}

Map<String, Object?> _mapPayload(Object? value) => value is Map
    ? value.map((key, value) => MapEntry(key.toString(), value))
    : const <String, Object?>{};

List<Map<String, Object?>> _mapsPayload(Object? value) => value is List
    ? value.whereType<Map>().map(_mapPayload).toList(growable: false)
    : const <Map<String, Object?>>[];

final sharingServiceProvider = Provider<SharingService>(SharingService.new);

class SharingStatusController
    extends Notifier<AsyncValue<AvailabilitySnapshot>> {
  Timer? _timer;
  int _generation = 0;

  @override
  AsyncValue<AvailabilitySnapshot> build() {
    final generation = ++_generation;
    ref.onDispose(() {
      _timer?.cancel();
      _generation++;
    });
    _refresh(generation);
    _timer = Timer.periodic(
      const Duration(seconds: 2),
      (_) => _refresh(_generation),
    );
    return const AsyncLoading();
  }

  Future<void> refresh() => _refresh(_generation);

  Future<void> _refresh(int generation) async {
    try {
      final snapshot = await ref.read(sharingServiceProvider).status();
      if (generation == _generation) {
        state = AsyncData(snapshot);
      }
    } catch (error, stack) {
      if (generation == _generation) {
        state = AsyncError(error, stack);
      }
    }
  }
}

final sharingStatusProvider =
    NotifierProvider.autoDispose<
      SharingStatusController,
      AsyncValue<AvailabilitySnapshot>
    >(SharingStatusController.new);

class SharingPolicyController extends Notifier<AsyncValue<SharingPolicy>> {
  int _generation = 0;

  @override
  AsyncValue<SharingPolicy> build() {
    final generation = ++_generation;
    ref.onDispose(() => _generation++);
    _load(generation);
    return const AsyncLoading();
  }

  Future<void> _load(int generation) async {
    try {
      final policy = await ref.read(sharingServiceProvider).policy();
      if (generation == _generation) {
        state = AsyncData(policy);
      }
    } catch (error, stack) {
      if (generation == _generation) {
        state = AsyncError(error, stack);
      }
    }
  }

  Future<SharingPolicy> save(SharingPolicy policy) async {
    final saved = await ref.read(sharingServiceProvider).savePolicy(policy);
    state = AsyncData(saved);
    ref.invalidate(sharingStatusProvider);
    return saved;
  }

  Future<SharingPolicy> reset() async {
    final saved = await ref.read(sharingServiceProvider).resetPolicy();
    state = AsyncData(saved);
    ref.invalidate(sharingStatusProvider);
    return saved;
  }

  Future<void> refresh() => _load(_generation);
}

final creatorAvailabilityProvider = FutureProvider.autoDispose
    .family<CreatorAvailability, String>((ref, pubkey) {
      return ref.read(sharingServiceProvider).creator(pubkey);
    });

final sharingPolicyProvider =
    NotifierProvider.autoDispose<
      SharingPolicyController,
      AsyncValue<SharingPolicy>
    >(SharingPolicyController.new);

@immutable
class ContentQuery {
  const ContentQuery({
    this.author = '',
    this.tag = '',
    this.filter = '',
    this.limit = 200,
  });
  final String author;
  final String tag;
  final String filter;
  final int limit;

  Map<String, Object?> toJson() => <String, Object?>{
    if (author.isNotEmpty) 'author': author,
    if (tag.isNotEmpty) 'tag': tag,
    if (filter.isNotEmpty) 'filter': filter,
    'limit': limit,
  };

  @override
  bool operator ==(Object other) =>
      other is ContentQuery &&
      other.author == author &&
      other.tag == tag &&
      other.filter == filter &&
      other.limit == limit;

  @override
  int get hashCode => Object.hash(author, tag, filter, limit);
}

final sharingContentProvider = FutureProvider.autoDispose
    .family<List<ContentItem>, ContentQuery>((ref, query) {
      return ref.read(sharingServiceProvider).content(query);
    });

final sharingActivityProvider = FutureProvider.autoDispose
    .family<List<ServeObservation>, String>((ref, direction) {
      return ref.read(sharingServiceProvider).activity(direction: direction);
    });
