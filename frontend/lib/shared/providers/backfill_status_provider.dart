import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../engine_provider.dart';
import '../engine/engine_helper.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/ffi/hyfae_engine.dart';

/// Mirrors the Go core's backfill_status state machine (pkg/rendezvous/wantlist.go):
/// started -> receiving (zero or more times, as matching events/refs arrive) ->
/// completed, or timeout if nothing arrives within the backend's deterministic window.
///
/// Gap (ticket 24): no v3 code emits a `rendezvous`/`backfill_status` push yet —
/// `wantlist.broadcast` publishes the want-list and returns a queryId/handle,
/// but the receiving/completed/timeout transitions need the engine's push
/// delivery (ticket 32). Until then, markStarted rows age into [BackfillState.settled]
/// after [BackfillStatusNotifier.markStarted]'s window: the fetch continues in
/// the background (the want-list is on the wire), but the bar stops promising
/// a visible transition that no push will ever deliver. A future push emitter
/// overwrites the row unchanged — the same key, the same states.
enum BackfillState { started, receiving, completed, timeout, settled }

class BackfillQueryStatus {
  const BackfillQueryStatus({
    required this.queryId,
    required this.state,
    this.newItemsCount = 0,
    this.hasMore = false,
  });

  final String queryId;
  final BackfillState state;
  final int newItemsCount;
  final bool hasMore;
}

/// Tracks every in-flight/recently-resolved wantlist query by its query_id (the same
/// stable key the Go side computes via WantQuery.Key(), e.g.
/// "tag-range:mytag:sinceSeconds:untilSeconds") so a screen can look up the status of
/// a specific query it triggered.
final backfillStatusProvider =
    NotifierProvider<BackfillStatusNotifier, Map<String, BackfillQueryStatus>>(
  BackfillStatusNotifier.new,
);

class BackfillStatusNotifier extends Notifier<Map<String, BackfillQueryStatus>> {
  StreamSubscription<EngineEvent>? _subscription;

  /// The settle timers markStarted schedules, by query id — cancelled
  /// on dispose so a widget-test teardown (or provider invalidation)
  /// never leaks a pending timer past the tree it belonged to.
  final Map<String, Timer> _settleTimers = <String, Timer>{};

  /// How long a markStarted row stays in the querying state before it
  /// degrades to settled. The v2 backend's own deterministic window was
  /// shorter than this; v3 has no push at all yet, so the exact number
  /// only needs to outlast a healthy fetch (peers answering within
  /// seconds) while not leaving the user staring at a spinner that no
  /// event will ever resolve.
  static const Duration _settleWindow = Duration(seconds: 30);

  @override
  Map<String, BackfillQueryStatus> build() {
    _subscription = ref.read(engineProvider).events.listen(_onEvent);
    ref.onDispose(() {
      _subscription?.cancel();
      for (final Timer t in _settleTimers.values) {
        t.cancel();
      }
      _settleTimers.clear();
    });
    return const {};
  }

  void _onEvent(EngineEvent event) {
    // The Go side emits this with the raw operation name (not a query/command
    // result), matching the "push event" convention used elsewhere (e.g.
    // twitter's event.new) rather than the request/response convention.
    if (event.module != 'rendezvous' || event.operation != 'backfill_status') {
      return;
    }

    // The v2 wantlist emitter (the only emitter that ever existed)
    // writes snake_case keys; a future v3 emitter would naturally ride
    // the codebase's camelCase json-tag convention (BroadcastResponse's
    // queryId). Both spellings read so whichever lands, the push works.
    String? keyOf(String snake, String camel) =>
        (event.payload[snake] ?? event.payload[camel])?.toString();
    final queryId = keyOf('query_id', 'queryId');
    if (queryId == null) return;

    final rawState = event.payload['state']?.toString();
    final parsedState = switch (rawState) {
      'started' => BackfillState.started,
      'receiving' => BackfillState.receiving,
      'completed' => BackfillState.completed,
      'timeout' => BackfillState.timeout,
      _ => null,
    };
    if (parsedState == null) return;

    final updated = Map<String, BackfillQueryStatus>.from(state);
    updated[queryId] = BackfillQueryStatus(
      queryId: queryId,
      state: parsedState,
      newItemsCount:
          ((event.payload['new_items_count'] ?? event.payload['newItemsCount'])
                  as num?)
              ?.toInt() ??
              0,
      hasMore: (event.payload['has_more'] ?? event.payload['hasMore']) == true,
    );
    state = updated;
  }

  /// Clears a resolved query's status once the UI has shown/dismissed it — keeps the
  /// map from growing unbounded across a long session of scrolling/searching.
  void clear(String queryId) {
    if (!state.containsKey(queryId)) return;
    final updated = Map<String, BackfillQueryStatus>.from(state)..remove(queryId);
    state = updated;
  }

  /// Registers a locally-launched query as started. No v3 code emits
  /// the `rendezvous`/`backfill_status` push (the provider's own header
  /// documents the gap), so without this the map stays empty forever
  /// and the notification center's "fetching in progress" section
  /// would report nothing even while a want-list is on the wire. The
  /// queryId is the same key the backend's transitions would use, so
  /// a future push emitter simply overwrites the row.
  ///
  /// Because no push will actually come, the row also schedules its own
  /// degrade to [BackfillState.settled] after [_settleWindow] — the
  /// fetch keeps running backend-side, but the bar stops promising a
  /// transition that will never arrive.
  void markStarted(String queryId) {
    final updated = Map<String, BackfillQueryStatus>.from(state);
    updated[queryId] = BackfillQueryStatus(
      queryId: queryId,
      state: BackfillState.started,
    );
    state = updated;
    _settleTimers.remove(queryId)?.cancel();
    _settleTimers[queryId] = Timer(_settleWindow, () {
      _settleTimers.remove(queryId);
      // Only this row's still-started state degrades: a push (or a
      // clear) landing in the window wins, and a settled row never
      // resets to settled.
      if (!ref.mounted) return;
      final current = state[queryId];
      if (current == null || current.state != BackfillState.started) return;
      final next = Map<String, BackfillQueryStatus>.from(state);
      next[queryId] = BackfillQueryStatus(
        queryId: queryId,
        state: BackfillState.settled,
        newItemsCount: current.newItemsCount,
        hasMore: current.hasMore,
      );
      state = next;
    });
  }
}

/// Broadcasts a wantlist query and returns the query_id the caller should watch on
/// [backfillStatusProvider] — computed the same way WantQuery.Key() does on the Go
/// side, so the frontend can predict it without waiting for a response payload to
/// echo it back.
class WantlistBroadcaster {
  const WantlistBroadcaster(this.engine);

  final HyfaeEngine engine;

  Future<String> tagRange({required String tag, int since = 0, required int until}) async {
    final queryId = 'tag-range:$tag:$since:$until';
    await EngineHelper.sendCommand(
      engine: engine,
      module: BackendEndpoints.rendezvousModule,
      operation: BackendEndpoints.rendezvousWantlistBroadcast,
      payload: {'type': 'tag-range', 'tag': tag, 'since': since, 'until': until},
    );
    return queryId;
  }

  Future<String> authorRange({
    required String author,
    int since = 0,
    required int until,
    String mode = 'full',
  }) async {
    final queryId = 'author-range:$author:$since:$until';
    await EngineHelper.sendCommand(
      engine: engine,
      module: BackendEndpoints.rendezvousModule,
      operation: BackendEndpoints.rendezvousWantlistBroadcast,
      payload: {
        'type': 'author-range',
        'author': author,
        'since': since,
        'until': until,
        'mode': mode,
      },
    );
    return queryId;
  }

  /// Wants a revision of a parameterized-replaceable event addressed by (kind, d-tag) —
  /// e.g. a NIP-54 wiki article a reader/DAG inspector doesn't have locally yet.
  /// The kind must be the event's real wire kind — a wiki revision is 8818
  /// (ADR 0016's NIP-54-compliant choice; 30818 was the pre-standard
  /// proposal it rejects), so a want for one passes it explicitly. The
  /// default stays the base article kind for callers that want any
  /// article under a d-tag.
  /// [author] scopes the request to one specific author's revision (used for "fetch
  /// this ghost node" in the multiverse inspector); omitted, it broadcasts to any
  /// author who has published under [dTag].
  Future<String> dTag(String dTag, {String? author, int kind = 30818}) async {
    final queryId = 'd-tag:$kind:$dTag:${author ?? ''}';
    await EngineHelper.sendCommand(
      engine: engine,
      module: BackendEndpoints.rendezvousModule,
      operation: BackendEndpoints.rendezvousWantlistBroadcast,
      payload: {
        'type': 'd-tag',
        'dTag': dTag,
        'kind': kind,
        if (author != null) 'author': author,
      },
    );
    return queryId;
  }

  Future<String> event(String eventId) async {
    final queryId = 'event:$eventId';
    await EngineHelper.sendCommand(
      engine: engine,
      module: BackendEndpoints.rendezvousModule,
      operation: BackendEndpoints.rendezvousWantlistBroadcast,
      payload: {'type': 'event', 'eventId': eventId},
    );
    return queryId;
  }

  /// Wants people matching a free-text name query (user-search ticket
  /// 01): peers run their own local nodes-table substring search and
  /// answer the ids of matching authors' kind-0 events through the
  /// same Have->fetch handshake every other variant rides. The
  /// originator re-queries its own store once the kind-0s ingest —
  /// this finds reachable people, not all people (no NIP-50 on this
  /// network; the honest ceiling of a serverless search).
  Future<String> nameSearch(String query) async {
    final queryId = 'name-search:$query';
    await EngineHelper.sendCommand(
      engine: engine,
      module: BackendEndpoints.rendezvousModule,
      operation: BackendEndpoints.rendezvousWantlistBroadcast,
      payload: {'type': 'name-search', 'query': query},
    );
    return queryId;
  }
}
