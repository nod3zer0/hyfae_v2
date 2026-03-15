import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';

class NetworkNode {
  const NetworkNode({
    required this.id,
    required this.kind,
    required this.label,
    required this.sub,
    this.trusted = false,
  });

  final String id;
  final String kind;
  final String label;
  final String sub;
  final bool trusted;

  factory NetworkNode.fromJson(Map<String, dynamic> json) {
    return NetworkNode(
      id: json['id'] as String? ?? '',
      kind: json['kind'] as String? ?? 'unknown',
      label: json['label'] as String? ?? 'anon',
      sub: json['sub'] as String? ?? '',
      trusted: json['trusted'] as bool? ?? false,
    );
  }
}

class NetworkEdge {
  const NetworkEdge({
    required this.a,
    required this.b,
    required this.kind,
  });

  final String a;
  final String b;
  final String kind;

  factory NetworkEdge.fromJson(Map<String, dynamic> json) {
    return NetworkEdge(
      a: json['a'] as String? ?? '',
      b: json['b'] as String? ?? '',
      kind: json['kind'] as String? ?? 'unknown',
    );
  }
}

class NetworkGraphData {
  const NetworkGraphData({
    required this.nodes,
    required this.edges,
  });

  final List<NetworkNode> nodes;
  final List<NetworkEdge> edges;
}

final networkGraphProvider = FutureProvider<NetworkGraphData>((ref) async {
  final engine = ref.watch(engineProvider);
  final requestId = DateTime.now().millisecondsSinceEpoch;

  final request = EngineRequest(
    requestId: requestId,
    module: 'network',
    operation: BackendEndpoints.networkGraphGet,
    type: EngineOperationType.query,
  );

  engine.send(request);

  try {
    // Wait for the specific result event mapping to our request ID
    final event = await engine.events.firstWhere(
      (e) => e.requestId == requestId || 
            (e.module == 'network' && e.operation == BackendEndpoints.networkGraphGet && e.type == 'result'),
    ).timeout(
      const Duration(seconds: 2), // Short timeout for fallback
    );

    final payload = event.payload;
    if (payload['success'] == false) {
      throw Exception('Failed to fetch network graph');
    }

    final Object? nodesRaw = payload['nodes'];
    final Object? edgesRaw = payload['edges'];

    final nodes = <NetworkNode>[];
    if (nodesRaw is List) {
      for (final raw in nodesRaw) {
        if (raw is Map<String, dynamic>) {
          nodes.add(NetworkNode.fromJson(raw));
        } else if (raw is Map) {
           nodes.add(NetworkNode.fromJson(Map<String, dynamic>.from(raw)));
        }
      }
    }

    final edges = <NetworkEdge>[];
    if (edgesRaw is List) {
      for (final raw in edgesRaw) {
        if (raw is Map<String, dynamic>) {
          edges.add(NetworkEdge.fromJson(raw));
        } else if (raw is Map) {
           edges.add(NetworkEdge.fromJson(Map<String, dynamic>.from(raw)));
        }
      }
    }

    return NetworkGraphData(nodes: nodes, edges: edges);
  } on TimeoutException {
    // Return dummy data if backend is not yet implemented
    final nodes = <NetworkNode>[
      const NetworkNode(id: '0', kind: 'self', label: 'you', sub: 'local node'),
      const NetworkNode(id: '1', kind: 'friend', label: 'mycelium_king', sub: 'relay1, nos.lol', trusted: true),
      const NetworkNode(id: '2', kind: 'friend', label: 'fungi_zone', sub: 'nos.lol, relay3', trusted: false),
      const NetworkNode(id: '3', kind: 'friend', label: 'spore_hunter', sub: 'relay1, relay2', trusted: true),
      const NetworkNode(id: '4', kind: 'friend', label: 'mesh_grower', sub: 'relay2, relay3', trusted: true),
      const NetworkNode(id: '5', kind: 'friend', label: 'forest_lab', sub: 'relay1, relay4', trusted: true),
    ];

    final extended = [
      'truther99', 'VN_node', 'PL_peer', 'RD_host',
      'nod3zer0', 'spore_42', 'hyphae_net', 'wood_wide'
    ];
    for (int i = 0; i < extended.length; i++) {
       nodes.add(NetworkNode(id: 'e$i', kind: 'extended', label: extended[i], sub: 'depth-2 peer'));
    }

    final relays = ['relay1', 'nos.lol', 'relay2', 'relay3', 'relay4'];
    for (int i = 0; i < relays.length; i++) {
       nodes.add(NetworkNode(id: 'r$i', kind: 'relay', label: relays[i], sub: 'nostr relay'));
    }

    final edges = <NetworkEdge>[];
    final fNodes = nodes.where((n) => n.kind == 'friend').toList();
    final eNodes = nodes.where((n) => n.kind == 'extended').toList();
    final rNodes = nodes.where((n) => n.kind == 'relay').toList();

    for (final f in fNodes) {
      edges.add(NetworkEdge(a: '0', b: f.id, kind: 'friend'));
    }

    for (int i = 0; i < fNodes.length; i++) {
      final f = fNodes[i];
      final r1 = rNodes[i % rNodes.length];
      final r2 = rNodes[(i + 2) % rNodes.length];
      edges.add(NetworkEdge(a: '0', b: r1.id, kind: 'relay'));
      edges.add(NetworkEdge(a: f.id, b: r1.id, kind: 'relay'));
      edges.add(NetworkEdge(a: f.id, b: r2.id, kind: 'relay'));
    }

    for (int i = 0; i < eNodes.length; i++) {
      final e = eNodes[i];
      final f = fNodes[i % fNodes.length];
      edges.add(NetworkEdge(a: f.id, b: e.id, kind: 'extended'));
      if (i % 3 == 0) {
        final r = rNodes[i % rNodes.length];
        edges.add(NetworkEdge(a: e.id, b: r.id, kind: 'relay'));
      }
    }

    return NetworkGraphData(nodes: nodes, edges: edges);
  }
});
