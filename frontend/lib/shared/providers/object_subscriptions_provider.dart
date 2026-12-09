import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import '../../modules/feed/trending_objects_provider.dart';

/// Backend-owned object subscriptions (the objects feature, grilling
/// Q6): the pinned-tags model applied to link and media objects — same
/// interest store, new kinds (`url`, `sha256`), same effects (a feed
/// tab, retention prioritization). The interest.set wire op replaces
/// each kind independently, so this controller sending only `objects`
/// can never clobber the tag controller's rows and vice versa.
final objectSubscriptionsProvider =
    NotifierProvider<ObjectSubscriptionsController, List<ObjectRef>>(
  ObjectSubscriptionsController.new,
);

class ObjectSubscriptionsController extends Notifier<List<ObjectRef>> {
  int _revision = 0;

  @override
  List<ObjectRef> build() {
    unawaited(_load());
    return const <ObjectRef>[];
  }

  Future<List<ObjectRef>> _readBackend() async {
    final Map<String, Object?> response = await ref.read(engineProvider).query(
      module: BackendEndpoints.retentionModule,
      operation: BackendEndpoints.retentionInterestGet,
      retries: 2, // boot-burst contention: reads re-issue idempotently
    );
    final List<Object?> rows =
        (response['rows'] as List<Object?>? ?? const <Object?>[]);
    return rows
        .whereType<Map<Object?, Object?>>()
        .map((Map<Object?, Object?> row) => row.cast<String, Object?>())
        .map(ObjectRef.fromJson)
        .where((ObjectRef candidate) =>
            candidate.isValid &&
            (candidate.kind == 'url' || candidate.kind == 'sha256'))
        .toList(growable: false);
  }

  Future<void> _writeBackend(List<ObjectRef> objects) async {
    await ref.read(engineProvider).query(
      module: BackendEndpoints.retentionModule,
      operation: BackendEndpoints.retentionInterestSet,
      payload: <String, Object?>{
        'objects': objects
            .map((ObjectRef obj) => obj.toJson())
            .toList(growable: false),
      },
    );
  }

  Future<void> _load() async {
    final int startedAtRevision = _revision;
    try {
      final List<ObjectRef> objects = await _readBackend();
      if (_revision != startedAtRevision) return;
      state = List<ObjectRef>.unmodifiable(objects);
    } on Exception catch (e) {
      // A failed read leaves the current state visible; the next
      // subscribe/unsubscribe or provider restart retries.
      debugPrint('object subscription load failed: $e');
    }
  }

  Future<bool> subscribe(ObjectRef target) async {
    if (!target.isValid || state.contains(target)) return target.isValid;
    final List<ObjectRef> previous = state;
    _revision += 1;
    final List<ObjectRef> next = <ObjectRef>[...state, target];
    state = next;
    try {
      await _writeBackend(next);
      return true;
    } on Exception catch (e) {
      state = previous;
      debugPrint('object subscribe failed: $e');
      return false;
    }
  }

  Future<bool> unsubscribe(ObjectRef target) async {
    if (!state.contains(target)) return true;
    final List<ObjectRef> previous = state;
    _revision += 1;
    final List<ObjectRef> next = state
        .where((ObjectRef current) => current != target)
        .toList(growable: false);
    state = next;
    try {
      await _writeBackend(next);
      return true;
    } on Exception catch (e) {
      state = previous;
      debugPrint('object unsubscribe failed: $e');
      return false;
    }
  }

  bool isSubscribed(ObjectRef target) => state.contains(target);
}
