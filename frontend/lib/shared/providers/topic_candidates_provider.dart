import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';

/// One relay candidate for a tag (topic.candidates, ADR 0013): a relay
/// one or more trusted peers signalled as serving the tag well, with
/// the reader's combined WoT weight behind it.
class TopicCandidateView {
  const TopicCandidateView({
    required this.relay,
    required this.weight,
    required this.signalerCount,
  });

  factory TopicCandidateView.fromJson(Map<String, Object?> row) {
    final Object? signalers = row['signalers'] ?? row['Signalers'];
    final Object? weight = row['weight'] ?? row['Weight'];
    return TopicCandidateView(
      relay: (row['relay'] ?? row['Relay'])?.toString() ?? '',
      weight: weight is num ? weight.toDouble() : 0,
      signalerCount: signalers is List ? signalers.length : 0,
    );
  }

  final String relay;

  /// The reader's combined per-tag trust in the signalers — one hop,
  /// never propagated (ADR 0008/0009).
  final double weight;

  /// How many trusted peers signalled this relay.
  final int signalerCount;
}

/// The relay candidates known for a tag, WoT-weighted, most trusted
/// first (ui-rework ticket 10's discovery read). Returns an empty list
/// until someone this node trusts signals a relay for the tag — an
/// honest empty surface, not an error.
final topicCandidatesProvider = FutureProvider.autoDispose
    .family<List<TopicCandidateView>, String>((ref, tag) async {
  final Map<String, Object?> payload = await ref.watch(engineProvider).query(
    module: BackendEndpoints.topicModule,
    operation: BackendEndpoints.topicCandidates,
    payload: <String, Object?>{'tag': tag},
    // Boot-window congestion: the read re-issues idempotently.
    retries: 2,
  );
  final Object? raw = payload['candidates'];
  if (raw is! List) return const <TopicCandidateView>[];
  return raw
      .whereType<Map>()
      .map((row) => TopicCandidateView.fromJson(row.cast<String, Object?>()))
      .toList(growable: false);
});
