import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../engine/engine_helper.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../engine_provider.dart';
import 'tag_counts_provider.dart';

/// Network-pooling ticket 06: the relay-map readout's Dart-side models,
/// mirroring the backend's `relay.map` payload shapes exactly. Everything
/// is a local-truth readout — the surface that renders it must never
/// claim a global view (ui-ux-principles #2, the tag census's own rule).

/// One relay as the map renders it.
class RelayMapRelay {
  final String id;
  final String type; // inbox | outbox | temp | ''
  final bool connected;
  final bool pinned;
  final bool alive;
  final int latencyMs;
  final int subCount;
  final bool congested;
  final bool wipedForMe;
  final int? maxSubscriptions;
  final int? maxLimit;
  final bool? authRequired;
  final bool? paymentRequired;
  final List<String> monitorTopics;
  final Map<String, String> peerVerdicts;

  const RelayMapRelay({
    required this.id,
    required this.type,
    required this.connected,
    required this.pinned,
    required this.alive,
    required this.latencyMs,
    required this.subCount,
    required this.congested,
    required this.wipedForMe,
    this.maxSubscriptions,
    this.maxLimit,
    this.authRequired,
    this.paymentRequired,
    this.monitorTopics = const <String>[],
    this.peerVerdicts = const <String, String>{},
  });

  factory RelayMapRelay.fromJson(Map<String, dynamic> json) {
    final Map<String, dynamic>? facts = json['facts'] as Map<String, dynamic>?;
    final Map<String, dynamic>? verdicts =
        json['peerVerdicts'] as Map<String, dynamic>?;
    return RelayMapRelay(
      id: json['id'] as String,
      type: json['type'] as String? ?? '',
      connected: json['connected'] == true,
      pinned: json['pinned'] == true,
      alive: json['alive'] == true,
      latencyMs: (json['latencyMs'] as num?)?.toInt() ?? 0,
      subCount: (json['subCount'] as num?)?.toInt() ?? 0,
      congested: json['congested'] == true,
      wipedForMe: json['wipedForMe'] == true,
      maxSubscriptions: (facts?['maxSubscriptions'] as num?)?.toInt(),
      maxLimit: (facts?['maxLimit'] as num?)?.toInt(),
      authRequired: facts?['authRequired'] == null
          ? null
          : facts!['authRequired'] == true,
      paymentRequired: facts?['paymentRequired'] == null
          ? null
          : facts!['paymentRequired'] == true,
      monitorTopics: ((json['monitorTopics'] as List<dynamic>? ?? <dynamic>[])
          .map((e) => e as String)
          .toList()),
      peerVerdicts: verdicts == null
          ? const <String, String>{}
          : verdicts.map((k, v) => MapEntry(k, v as String)),
    );
  }
}

/// One tag row of the atlas, with the distinction the map must render
/// honestly: observed means this node watched traffic; adopted means a
/// peer signal or monitor report brought it in.
class RelayMapTag {
  final String tag;
  final List<RelayMapTagSource> sources;

  const RelayMapTag({required this.tag, required this.sources});

  factory RelayMapTag.fromJson(Map<String, dynamic> json) {
    return RelayMapTag(
      tag: json['tag'] as String,
      sources: ((json['sources'] as List<dynamic>? ?? <dynamic>[]))
          .map((e) => RelayMapTagSource.fromJson(e as Map<String, dynamic>))
          .toList(),
    );
  }
}

class RelayMapTagSource {
  final String relay;
  final String kind; // observed | adopted
  final String adoptedVia;

  const RelayMapTagSource({
    required this.relay,
    required this.kind,
    this.adoptedVia = '',
  });

  factory RelayMapTagSource.fromJson(Map<String, dynamic> json) {
    return RelayMapTagSource(
      relay: json['relay'] as String,
      kind: json['kind'] as String,
      adoptedVia: json['adoptedVia'] as String? ?? '',
    );
  }
}

/// The whole readout.
class RelayMapModel {
  final String selfPubkey;
  final List<String> publishTargets;
  final List<String> pins;
  final List<RelayMapRelay> relays;
  final List<RelayMapTag> tags;

  const RelayMapModel({
    required this.selfPubkey,
    required this.publishTargets,
    required this.pins,
    required this.relays,
    required this.tags,
  });

  factory RelayMapModel.fromJson(Map<String, dynamic> json) {
    final Map<String, dynamic>? self = json['self'] as Map<String, dynamic>?;
    return RelayMapModel(
      selfPubkey: self?['pubkey'] as String? ?? '',
      publishTargets:
          ((self?['publishTargets'] as List<dynamic>? ?? <dynamic>[]))
              .map((e) => e as String)
              .toList(),
      pins: ((self?['pins'] as List<dynamic>? ?? <dynamic>[]))
          .map((e) => e as String)
          .toList(),
      relays: ((json['relays'] as List<dynamic>? ?? <dynamic>[]))
          .map((e) => RelayMapRelay.fromJson(e as Map<String, dynamic>))
          .toList(),
      tags: ((json['tags'] as List<dynamic>? ?? <dynamic>[]))
          .map((e) => RelayMapTag.fromJson(e as Map<String, dynamic>))
          .toList(),
    );
  }
}

final relayMapProvider = AsyncNotifierProvider<RelayMapNotifier, RelayMapModel>(
  RelayMapNotifier.new,
);

/// The map's tag-chip rail: the `relay.map` tag atlas first (its
/// observed/adopted rows), then every held, non-blocked, displayable
/// census tag the atlas does not already name. No top-N slice — a
/// held tag is represented even when the atlas has no relay for it;
/// selecting such a chip is an honest empty slice, not a missing tag.
@visibleForTesting
List<String> relayMapTagChips(RelayMapModel map, List<TagCountView> census) {
  final List<String> chips = <String>[
    for (final RelayMapTag tag in map.tags)
      if (tag.tag.isNotEmpty) tag.tag,
  ];
  final Set<String> seen = Set<String>.of(chips);
  for (final TagCountView row in census) {
    if (row.blocked || row.count <= 0 || row.tag.isEmpty) continue;
    if (seen.add(row.tag)) {
      chips.add(row.tag);
    }
  }
  return chips;
}

class RelayMapNotifier extends AsyncNotifier<RelayMapModel> {
  @override
  Future<RelayMapModel> build() => _fetch();

  Future<RelayMapModel> _fetch() async {
    final payload = await EngineHelper.sendQuery(
      engine: ref.read(engineProvider),
      module: BackendEndpoints.relayModule,
      operation: BackendEndpoints.relayMap,
    );
    return RelayMapModel.fromJson(payload);
  }

  /// Re-queries and publishes the result, keeping any failure visible in
  /// [state] so the map renders the error rather than a stale graph.
  Future<void> refresh() async {
    state = const AsyncValue<RelayMapModel>.loading();
    state = await AsyncValue.guard(_fetch);
  }
}
