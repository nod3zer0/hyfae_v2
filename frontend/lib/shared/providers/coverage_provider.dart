import 'dart:async';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../src/core/contracts/backend_contracts.dart';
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

final coverageProvider = FutureProvider<CoverageData>((ref) async {
  final engine = ref.watch(engineProvider);
  engine.send(const EngineRequest(
    module: 'rendezvous',
    operation: 'coverage.get',
    requestId: 100,
    type: EngineOperationType.query,
  ));

  try {
    final event = await engine.events.firstWhere(
      (e) => e.module == 'rendezvous' && e.operation == 'coverage.get' && e.type == 'result',
    ).timeout(const Duration(seconds: 4));

    final perRelay = (event.payload['perRelay'] as List<dynamic>? ?? [])
        .map((e) => RelayCoverageItem(
              relayUrl: e['relayUrl'] as String,
              coveredCount: e['coveredCount'] as int? ?? 0,
              uniqueCount: e['uniqueCount'] as int? ?? 0,
            ))
        .toList();

    return CoverageData(
      totalFollows: event.payload['totalFollows'] as int? ?? 0,
      reachableFollows: event.payload['reachableFollows'] as int? ?? 0,
      coverageRatio: (event.payload['coverageRatio'] as num?)?.toDouble() ?? 0.0,
      perRelay: perRelay,
    );
  } on TimeoutException {
    return CoverageData(
      totalFollows: 0,
      reachableFollows: 0,
      coverageRatio: 0,
      perRelay: [],
    );
  }
});
