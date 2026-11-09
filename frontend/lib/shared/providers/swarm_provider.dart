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
      listenAddrs:
          (status['listenAddrs'] as List?)?.map((e) => e.toString()).toList() ??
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

final swarmLocalStatsProvider = FutureProvider<SwarmLocalStats>((ref) async {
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

final swarmCommunityProvider = FutureProvider<List<CommunityMember>>((
  ref,
) async {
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
    return (event.payload.entries).where((e) => e.value is Map).map((e) {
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
