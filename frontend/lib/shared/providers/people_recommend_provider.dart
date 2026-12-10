import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';

/// One recommended person: the backend ranks by local evidence only
/// (mutual connections and shared-tag activity); [mutuals] and [tags]
/// are the two reasons the UI can show honestly. [vouches],
/// [vouchedByViewer] and [trust] are the network trust context: how
/// many of the viewer's own vouches also vouch them, whether the
/// viewer themselves vouches them, and the viewer's overall-axis
/// standing (null = unevidenced — never a fabricated 0 rating).
class RecommendedPerson {
  const RecommendedPerson({
    required this.pubkey,
    required this.score,
    required this.mutuals,
    required this.tags,
    this.vouches = 0,
    this.vouchedByViewer = false,
    this.trust,
    this.name,
    this.avatarUrl,
  });

  factory RecommendedPerson.fromJson(Map<String, Object?> row) {
    final List<String> tags = ((row['sharedTags'] ?? row['SharedTags']) as List?)
            ?.whereType<Object?>()
            .map((Object? tag) => tag.toString())
            .where((String tag) => tag.isNotEmpty)
            .toList(growable: false) ??
        const <String>[];
    return RecommendedPerson(
      pubkey: row['pubkey']?.toString() ?? '',
      score: (row['score'] as num?)?.toDouble() ?? 0,
      mutuals: ((row['mutuals'] ?? row['Mutuals']) as num?)?.toInt() ?? 0,
      tags: tags,
      vouches: ((row['vouches'] ?? row['Vouches']) as num?)?.toInt() ?? 0,
      vouchedByViewer: row['vouchedByViewer'] == true,
      trust: (row['trust'] ?? row['Trust']) is num
          ? ((row['trust'] ?? row['Trust']) as num).toDouble()
          : null,
      name: row['name']?.toString(),
      avatarUrl: row['avatarUrl']?.toString(),
    );
  }

  final String pubkey;
  final double score;
  final int mutuals;
  final List<String> tags;
  final int vouches;
  final bool vouchedByViewer;
  final double? trust;
  final String? name;
  final String? avatarUrl;

  String get label {
    final String held = name ?? '';
    if (held.isNotEmpty) return held;
    if (pubkey.length > 8) return pubkey.substring(0, 8);
    return pubkey;
  }
}

/// The backend's people recommendation read (follow-suggestions ticket
/// 01): local-only evidence, followed people excluded server-side. An
/// empty answer is an honest cold start, never an error.
final peopleRecommendProvider = FutureProvider.autoDispose
    .family<List<RecommendedPerson>, String>((ref, viewerPubkey) async {
      final Map<String, Object?> payload = await ref.watch(engineProvider).query(
        module: BackendEndpoints.rendezvousModule,
        operation: BackendEndpoints.rendezvousPeopleRecommend,
        // Boot-window congestion: the read re-issues idempotently.
        retries: 2,
      );
      final Object? raw = payload['people'];
      if (raw is! List) return const <RecommendedPerson>[];
      return raw
          .whereType<Map>()
          .map(
            (row) => RecommendedPerson.fromJson(
              row.cast<String, Object?>(),
            ),
          )
          .where((RecommendedPerson person) => person.pubkey.isNotEmpty)
          .where(
            (RecommendedPerson person) => person.pubkey != viewerPubkey,
          )
          .toList(growable: false);
    });
