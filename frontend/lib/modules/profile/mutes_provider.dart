import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/notifications/action_failure_notifier.dart';
import '../../src/core/contracts/backend_endpoints.dart';

/// The muted set (block-and-report ticket 01): who the local user has
/// hidden, read through the moderation module's mutes op. A mute is
/// this device's reading choice — local-authoritative, mirrored to
/// the wire as a kind:10000 backup, never a message to the muted
/// person — so this provider is the UI's one source of truth for
/// "is this author muted" (the follow button's own isFollowing
/// counterpart).
///
/// Same Notifier shape as followsProvider (optimistic add/remove,
/// reconcile with the authoritative list, ActionFailureNotifier row
/// on a failed op): the backend's local write is authoritative and
/// lands in milliseconds, the wire publish behind it is best-effort.
final mutesProvider =
    NotifierProvider<MutesController, AsyncValue<List<String>>>(
      MutesController.new,
    );

class MutesController extends Notifier<AsyncValue<List<String>>> {
  @override
  AsyncValue<List<String>> build() {
    unawaited(_refresh());
    return const AsyncValue<List<String>>.loading();
  }

  Future<void> _refresh() async {
    // Refresh-generation guard (followsProvider's own rule): the
    // provider can be disposed while the list query is in flight, and
    // a bare state= after dispose throws; the generation also
    // supersedes an in-flight refresh with the latest one.
    final generation = ++_refreshGeneration;
    try {
      final payload = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationMutes,
      );

      if (!ref.mounted || generation != _refreshGeneration) return;

      final Object? pubkeysRaw = payload['pubkeys'];
      final List<String> pubkeys = <String>[];
      if (pubkeysRaw is List) {
        for (final dynamic raw in pubkeysRaw) {
          final String pubkey = raw.toString();
          if (pubkey.isNotEmpty) {
            pubkeys.add(pubkey);
          }
        }
      }
      state = AsyncValue<List<String>>.data(pubkeys);
    } catch (e, st) {
      if (!ref.mounted || generation != _refreshGeneration) return;
      state = AsyncValue<List<String>>.error(e, st);
    }
  }

  int _refreshGeneration = 0;

  bool isMuted(String pubkey) => state.value?.contains(pubkey) ?? false;

  /// Optimistically applies the mute, then reconciles with the
  /// engine. [target] is the display form named in any failure
  /// notification.
  Future<void> mute(String pubkey, {String? target}) async {
    _applyOptimistic((mutes) => mutes..add(pubkey));
    try {
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationMute,
        payload: {'pubkey': pubkey},
      );
      unawaited(_refresh()); // reconcile with the authoritative list
    } catch (e) {
      _applyOptimistic((mutes) => mutes..remove(pubkey));
      unawaited(
        ActionFailureNotifier.raise(
          ref.read(engineProvider),
          action: 'mute',
          target: target ?? pubkey,
          reason: e.toString(),
        ),
      );
      rethrow; // the caller still shows its inline snackbar
    }
  }

  /// Optimistically drops the mute, then reconciles. Same contract as
  /// [mute].
  Future<void> unmute(String pubkey, {String? target}) async {
    _applyOptimistic((mutes) => mutes..remove(pubkey));
    try {
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationUnmute,
        payload: {'pubkey': pubkey},
      );
      unawaited(_refresh());
    } catch (e) {
      _applyOptimistic((mutes) => mutes..add(pubkey));
      unawaited(
        ActionFailureNotifier.raise(
          ref.read(engineProvider),
          action: 'unmute',
          target: target ?? pubkey,
          reason: e.toString(),
        ),
      );
      rethrow;
    }
  }

  void _applyOptimistic(List<String> Function(List<String>) mutate) {
    final List<String> current = state.value ?? const <String>[];
    if (current.isEmpty) {
      // No list yet: the optimistic apply is meaningless — skip it and
      // let the refresh reconcile (followsProvider's own reasoning).
      return;
    }
    final List<String> next = List<String>.from(current);
    mutate(next);
    next.sort();
    state = AsyncValue<List<String>>.data(next);
  }
}
