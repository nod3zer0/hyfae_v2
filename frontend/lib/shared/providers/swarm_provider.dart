import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../engine_provider.dart';
import '../engine/engine_helper.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';

class SwarmState {
  final bool running;
  final bool p2pAvailable;
  final String? peerId;
  final int connectedPeers;
  final List<String> listenAddrs;
  final String port;
  final String role;
  final String enabled;

  const SwarmState({
    this.running = false,
    this.p2pAvailable = false,
    this.peerId,
    this.connectedPeers = 0,
    this.listenAddrs = const [],
    this.port = '4001',
    this.role = 'desktop',
    this.enabled = 'false',
  });
}

class SwarmLocalStats {
  final int bytesSent;
  final int bytesReceived;
  final int blocksSent;
  final int blocksReceived;
  final int peerCount;
  final int localBlocks;

  const SwarmLocalStats({
    this.bytesSent = 0,
    this.bytesReceived = 0,
    this.blocksSent = 0,
    this.blocksReceived = 0,
    this.peerCount = 0,
    this.localBlocks = 0,
  });
}

// The media.cached payload. v2-retirement ticket 03 shrank it to these
// five fields: mimeType/url/authorPub came from the legacy post_media
// table, which the media plane had already stopped writing before the
// cutover, and the v3 media catalog (media_blobs) carries no per-author
// or per-mime columns to recover them from.
class CachedMediaItem {
  final String cid;
  final String sha256;
  final int sizeBytes;
  final bool pinned;
  final int createdAt;

  const CachedMediaItem({
    required this.cid,
    required this.sha256,
    this.sizeBytes = 0,
    this.pinned = false,
    this.createdAt = 0,
  });

  factory CachedMediaItem.fromJson(Map map) => CachedMediaItem(
    cid: map['cid']?.toString() ?? '',
    sha256: map['sha256']?.toString() ?? '',
    sizeBytes: (map['sizeBytes'] as num?)?.toInt() ?? 0,
    pinned: map['pinned'] == true,
    createdAt: (map['createdAt'] as num?)?.toInt() ?? 0,
  );
}

class CommunityMember {
  final String nostrPub;
  final int bytesServed;
  final int blocksServed;
  final int attesters;

  const CommunityMember({
    required this.nostrPub,
    this.bytesServed = 0,
    this.blocksServed = 0,
    this.attesters = 0,
  });
}

final swarmProvider = AsyncNotifierProvider<SwarmNotifier, SwarmState>(
  SwarmNotifier.new,
);

class SwarmNotifier extends AsyncNotifier<SwarmState> {
  @override
  Future<SwarmState> build() async {
    final engine = ref.watch(engineProvider);

    final status = await EngineHelper.sendQuery(
      engine: engine,
      module: BackendEndpoints.swarmModule,
      operation: BackendEndpoints.swarmStatus,
    );

    final config = await EngineHelper.sendQuery(
      engine: engine,
      module: BackendEndpoints.swarmModule,
      operation: BackendEndpoints.swarmConfigGet,
    );

    return SwarmState(
      running: status['running'] == true,
      p2pAvailable: status['p2p'] == true,
      peerId: status['peerId']?.toString(),
      connectedPeers: (status['connectedPeers'] as num?)?.toInt() ?? 0,
      listenAddrs: (status['listenAddrs'] as List?)
              ?.map((e) => e.toString())
              .toList() ??
          [],
      port: config['port']?.toString() ?? '4001',
      role: config['role']?.toString() ?? 'desktop',
      enabled: config['enabled']?.toString() ?? 'false',
    );
  }

  Future<void> start({int? port}) async {
    final engine = ref.read(engineProvider);
    // sendCommand like stop()/setConfig(): start() previously used
    // sendRequest and dropped the returned event, so a backend-reported
    // start failure (port already bound, yggdrasil init failing) never
    // reached the settings screen's catch — the toggle silently did
    // nothing.
    await EngineHelper.sendCommand(
      engine: engine,
      module: BackendEndpoints.swarmModule,
      operation: BackendEndpoints.swarmStart,
      payload: port != null ? {'port': port} : {},
      // Swarm start can bind a port and init yggdrasil — the 10s the
      // old direct sendRequest call allowed, not the 4s default.
      timeout: const Duration(seconds: 10),
    );
    ref.invalidateSelf();
  }

  Future<void> stop() async {
    final engine = ref.read(engineProvider);
    await EngineHelper.sendCommand(
      engine: engine,
      module: BackendEndpoints.swarmModule,
      operation: BackendEndpoints.swarmStop,
    );
    ref.invalidateSelf();
  }

  Future<void> setConfig(Map<String, String> config) async {
    final engine = ref.read(engineProvider);
    await EngineHelper.sendCommand(
      engine: engine,
      module: BackendEndpoints.swarmModule,
      operation: BackendEndpoints.swarmConfigSet,
      payload: config,
    );
    ref.invalidateSelf();
  }
}

final swarmLocalStatsProvider =
    FutureProvider<SwarmLocalStats>((ref) async {
  final engine = ref.watch(engineProvider);

  final data = await EngineHelper.sendQuery(
    engine: engine,
    module: BackendEndpoints.swarmModule,
    operation: BackendEndpoints.swarmStatsLocal,
  );

  return SwarmLocalStats(
    bytesSent: (data['bytesSent'] as num?)?.toInt() ?? 0,
    bytesReceived: (data['bytesReceived'] as num?)?.toInt() ?? 0,
    blocksSent: (data['blocksSent'] as num?)?.toInt() ?? 0,
    blocksReceived: (data['blocksReceived'] as num?)?.toInt() ?? 0,
    peerCount: (data['peerCount'] as num?)?.toInt() ?? 0,
    localBlocks: (data['localBlocks'] as num?)?.toInt() ?? 0,
  );
});

final swarmCommunityProvider =
    FutureProvider<List<CommunityMember>>((ref) async {
  final engine = ref.watch(engineProvider);

  final event = await EngineHelper.sendRequest(
    engine: engine,
    module: BackendEndpoints.swarmModule,
    operation: BackendEndpoints.swarmStatsCommunity,
    type: EngineOperationType.query,
  );

  // Surface backend errors instead of silently rendering as "no one
  // here" — the exact swallowed-error class the cached-media provider
  // below deliberately throws on (an engine error and a genuinely
  // empty community must not look identical).
  if (event.type == 'error') {
    throw Exception(
      event.payload['message']?.toString() ?? 'stats.community failed',
    );
  }

  final list = event.payload['result'];
  if (list is! List) {
    return (event.payload.entries)
        .where((e) => e.value is Map)
        .map((e) {
      final m = e.value as Map;
      return CommunityMember(
        nostrPub: m['nostrPub']?.toString() ?? '',
        bytesServed: (m['bytesServed'] as num?)?.toInt() ?? 0,
        blocksServed: (m['blocksServed'] as num?)?.toInt() ?? 0,
        attesters: (m['attesters'] as num?)?.toInt() ?? 0,
      );
    }).toList();
  }

  return list.map((m) {
    final map = m as Map;
    return CommunityMember(
      nostrPub: map['nostrPub']?.toString() ?? '',
      bytesServed: (map['bytesServed'] as num?)?.toInt() ?? 0,
      blocksServed: (map['blocksServed'] as num?)?.toInt() ?? 0,
      attesters: (map['attesters'] as num?)?.toInt() ?? 0,
    );
  }).toList();
});

// What this node is actually caching/serving right now (pkg/swarm's
// "media.cached" op) — pinned (own uploads) and fetched-from-peer content,
// for the P2P Swarm screen to show concretely rather than just counters.
final swarmCachedMediaProvider =
    FutureProvider<List<CachedMediaItem>>((ref) async {
  final engine = ref.watch(engineProvider);

  final event = await EngineHelper.sendRequest(
    engine: engine,
    module: BackendEndpoints.swarmModule,
    operation: BackendEndpoints.swarmMediaCached,
    type: EngineOperationType.query,
  );

  // Surface backend errors (e.g. an unknown "media.cached" op on a build
  // that predates it) instead of silently rendering as "nothing cached" —
  // that swallowed error looked identical to a genuinely empty cache.
  if (event.type == 'error') {
    throw Exception(event.payload['message']?.toString() ?? 'media.cached failed');
  }

  final list = event.payload['result'];
  if (list is! List) {
    return event.payload.entries
        .where((e) => e.value is Map)
        .map((e) => CachedMediaItem.fromJson(e.value as Map))
        .toList();
  }

  return list.map((m) => CachedMediaItem.fromJson(m as Map)).toList();
});
