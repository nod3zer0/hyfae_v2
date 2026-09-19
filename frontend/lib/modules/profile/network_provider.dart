import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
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

/// Social-graph read for the profile graph tab and the chat contacts list.
///
/// The 2 s-timeout hardcoded fallback ("mycelium_king" et al.) is gone: it
/// fabricated follows, and `dm_home_screen` merges `kind == 'follow'` nodes
/// into the real contact list, so users could tap into a chat with a person
/// who does not exist. A failed graph fetch now shows its error. `network` has
/// no v3 module; the graph tab's removal and a real graph-read op are
/// ticket 25 / the map's fog list.
final networkGraphProvider = FutureProvider<NetworkGraphData>((ref) async {
  final payload = await EngineHelper.sendQuery(
    engine: ref.watch(engineProvider),
    module: 'network',
    operation: BackendEndpoints.networkGraphGet,
  );

  final success = payload['success'];
  if (success == false) {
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
}, retry: (_, _) => null);
