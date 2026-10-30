import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../engine/engine_helper.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../engine_provider.dart';

class RelayModel {
  final String url;
  final bool isCustom;
  final String relayType;

  /// Which of the three sources put this relay in front of the user
  /// (lvp-finishing ticket 02): pinned (user-added), discovered
  /// (coverage / tag activity / trusted peers' signals), fallback
  /// (a bootstrap seed).
  final String source;

  /// The persisted off-verdict: excluded from every plan, both
  /// directions, until re-enabled.
  final bool disabled;

  /// Whether a transport to this relay is up right now. Rows are listed
  /// even when down (disabled verdicts, bootstrap seeds) — the
  /// notification center's network section reports live state.
  final bool connected;

  RelayModel({
    required this.url,
    required this.isCustom,
    this.relayType = 'general',
    this.source = 'discovered',
    this.disabled = false,
    this.connected = false,
  });
}

final relayListProvider = AsyncNotifierProvider<RelayListNotifier, List<RelayModel>>(RelayListNotifier.new);

class RelayListNotifier extends AsyncNotifier<List<RelayModel>> {
  @override
  Future<List<RelayModel>> build() => _fetch();

  Future<List<RelayModel>> _fetch() async {
    // sendQuery subscribes before sending (engine.events is a broadcast stream
    // that buffers for nobody), matches on a fresh requestId, and accepts
    // 'error' as an answer — so a rejected request now throws instead of
    // being silently reported as an empty relay list.
    final payload = await EngineHelper.sendQuery(
      engine: ref.read(engineProvider),
      module: BackendEndpoints.relayModule,
      operation: BackendEndpoints.relayList,
    );

    final items = payload['items'] as List<dynamic>? ?? [];
    return items.map((e) => RelayModel(
      url: e['url'] as String,
      isCustom: e['isCustom'] == true,
      relayType: e['relayType'] as String? ?? 'general',
      source: e['source'] as String? ?? 'discovered',
      disabled: e['disabled'] == true,
      connected: e['connected'] == true,
    )).toList();
  }

  /// Re-queries and publishes the result, keeping any failure visible in
  /// [state] so the UI can render it rather than showing a stale list.
  Future<void> _refresh() async {
    state = const AsyncValue.loading();
    state = await AsyncValue.guard(_fetch);
  }

  /// Awaits the engine's ack/error for the write before refreshing, so the
  /// re-query cannot race the mutation it is meant to reflect. Throws if the
  /// engine rejects the relay, which the caller surfaces to the user.
  ///
  /// The refresh is in a finally: the backend persists the pin even when the
  /// dial itself fails (a stored-but-unreachable relay is still configuration
  /// the user asked for), so skipping the refresh on error is what made an
  /// added relay invisible until the next app start (live-app-fixes ticket 01).
  Future<void> addRelay(String url) async {
    final trimmed = url.trim();
    if (trimmed.isEmpty) return;

    try {
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.relayModule,
        operation: BackendEndpoints.relayAdd,
        payload: {'url': trimmed, 'isCustom': true},
      );
    } finally {
      await _refresh();
    }
  }

  Future<void> removeRelay(String url) async {
    try {
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.relayModule,
        operation: BackendEndpoints.relayRemove,
        payload: {'url': url},
      );
    } finally {
      // Same contract as addRelay: the list re-queries even when the engine
      // rejects the write, so the UI never shows a pre-mutation list.
      await _refresh();
    }
  }

  Future<void> setRelayType(String url, String relayType) async {
    try {
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.relayModule,
        operation: BackendEndpoints.relaySetType,
        payload: {'url': url, 'relayType': relayType},
      );
    } finally {
      await _refresh();
    }
  }

  /// Persists the user's enable/disable verdict for a relay from any
  /// source (lvp-finishing ticket 02). Disabling applies to both
  /// directions — the pump's fallback union and every publish plan.
  Future<void> setRelayEnabled(String url, bool enabled) async {
    try {
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.relayModule,
        operation: BackendEndpoints.relaySetEnabled,
        payload: {'url': url, 'enabled': enabled},
      );
    } finally {
      await _refresh();
    }
  }
}
