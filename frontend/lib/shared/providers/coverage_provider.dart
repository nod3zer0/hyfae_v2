import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../engine/engine_helper.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../engine_provider.dart';

class CoverageData {
  final int totalFollows;
  final int reachableFollows;
  final double coverageRatio;
  final List<RelayCoverageItem> perRelay;

  CoverageData({
    required this.totalFollows,
    required this.reachableFollows,
    required this.coverageRatio,
    required this.perRelay,
  });
}

class RelayCoverageItem {
  final String relayUrl;
  final int coveredCount;
  final int uniqueCount;

  RelayCoverageItem({
    required this.relayUrl,
    required this.coveredCount,
    required this.uniqueCount,
  });
}

/// Relay coverage on Node Status.
///
/// Deliberately propagates failures rather than defaulting to zeros: "0%
/// coverage" is a meaningful statement about the network, and rendering it for
/// an engine error ("unknown module") made a broken backend indistinguishable
/// from an uncovered one. The caller's error branch is the honest state.
final coverageProvider = FutureProvider<CoverageData>((ref) async {
  final payload = await ref.watch(engineProvider).query(
    module: BackendEndpoints.rendezvousModule,
    operation: BackendEndpoints.rendezvousCoverageGet,
    // Boot-window congestion: the read re-issues idempotently.
    retries: 2,
  );

  final perRelay = (payload['perRelay'] as List<dynamic>? ?? [])
      .map((e) => RelayCoverageItem(
            relayUrl: e['relayUrl'] as String,
            coveredCount: e['coveredCount'] as int? ?? 0,
            uniqueCount: e['uniqueCount'] as int? ?? 0,
          ))
      .toList();

  return CoverageData(
    totalFollows: payload['totalFollows'] as int? ?? 0,
    reachableFollows: payload['reachableFollows'] as int? ?? 0,
    coverageRatio: (payload['coverageRatio'] as num?)?.toDouble() ?? 0.0,
    perRelay: perRelay,
  );
  // No silent background retry: the card has an explicit Refresh button, and
  // Riverpod's default (10 attempts, exponential to 6.4s) just hammers an
  // engine that answered `unknown module` — noise without information.
}, retry: (_, _) => null);
