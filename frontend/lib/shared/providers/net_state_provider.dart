import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart' show visibleForTesting;
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';

/// One relay row from `net.state` (relays-as-trackers ticket 08): the
/// relay's identity as the view reports it, its liveness as the connection
/// manager sees it, and the measured usefulness ticket 03's ranker credits.
/// `usefulness` is zero for "no evidence", never for a bad report - the
/// status line is what tells a fresh relay from a failing one.
class NetStateRelay {
  const NetStateRelay({
    required this.id,
    this.relayType = 'general',
    required this.connected,
    required this.alive,
    required this.userDisabled,
    required this.wipedForMe,
    required this.subscriptions,
    required this.latencyMs,
    required this.usefulness,
    required this.degraded,
    this.demoted = false,
    required this.temporary,
    this.lastError,
  });

  final String id;
  final String relayType;
  final bool connected;
  final bool alive;
  final bool userDisabled;
  final bool wipedForMe;
  final int subscriptions;
  final int latencyMs;
  final double usefulness;
  final String? lastError;

  /// The failover trigger's verdict (relays-as-trackers ticket 08): the
  /// relay's dial failures filled the window. Rendered "unhealthy".
  final bool degraded;

  /// Automatic migration removed this advertised relay while retaining its pin.
  final bool demoted;

  /// A failover fallback (relays-as-trackers ticket 08): a learned route
  /// the node connected because its whole plan was unreachable. Rendered
  /// temporary — never as a pin.
  final bool temporary;
}

/// One stranger's open welcome window (ticket 05): what this node has
/// already handed them inside the window and when the window rolls. The
/// row is the difference between a gate that is working and a gate that is
/// stuck, which is why the items readout ships without the cap - the cap is
/// a budget constant, the window is the finding.
class NetStateWelcome {
  const NetStateWelcome({
    required this.pubkey,
    required this.itemsUsed,
    required this.windowEndsAt,
  });

  final String pubkey;
  final int itemsUsed;
  final DateTime? windowEndsAt;
}

/// The coordination snapshot (relays-as-trackers ticket 08) parsed as far
/// as the Network section reads it: counters and reasons, never payload -
/// the backend's own no-payload rule is why a copy of this is the shareable
/// half of diagnostics.
class NetStateSnapshot {
  const NetStateSnapshot({
    required this.rawJson,
    required this.relays,
    required this.wantedIds,
    required this.inFlightFetches,
    required this.receivedTotal,
    required this.answeredTotal,
    required this.declined,
    required this.servedItems,
    required this.welcome,
    required this.nameSearches,
    required this.nameSearchHits,
    required this.dTagSearches,
    required this.dTagSearchHits,
    required this.nodeRelayRows,
    required this.nodeRelayHolders,
    required this.ownListPublished,
    required this.ownListRelays,
    this.ownListPublishedAt,
    required this.heldAuthors,
  });

  /// The payload exactly as the op answered it (JSON text), so the copy
  /// button pastes the wire truth and not a re-serialisation of the model
  /// the screen happened to parse.
  final String rawJson;

  final List<NetStateRelay> relays;

  final int wantedIds;
  final int inFlightFetches;

  /// Sum across the per-kind tallies: the panel's question is "is anyone
  /// asking me for anything", and the per-kind split is the answer a
  /// second-longer stare gives - the kinds stay on the wire, the screen
  /// keeps the two totals plus the declined reasons.
  final int receivedTotal;
  final int answeredTotal;

  /// Reason string to count - the field that turns "it just didn't load"
  /// into a sentence (ticket 05's policy reasons, verbatim off the wire).
  final Map<String, int> declined;

  final int servedItems;
  final List<NetStateWelcome> welcome;

  final int nameSearches;
  final int nameSearchHits;
  final int dTagSearches;
  final int dTagSearchHits;

  final int nodeRelayRows;
  final int nodeRelayHolders;
  final bool ownListPublished;
  final List<String> ownListRelays;
  final DateTime? ownListPublishedAt;
  final int heldAuthors;

  /// The wire parser, public for provider and screen tests (the
  /// networkGraphProvider.parseForTest idiom): parsing is this model's
  /// whole job, so tests pin it without an engine or a poll timer.
  static NetStateSnapshot parseForTest(Map<String, Object?> payload) {
    final Map<dynamic, dynamic> reading =
        payload['reading'] as Map<dynamic, dynamic>? ??
        const <dynamic, dynamic>{};
    final Map<dynamic, dynamic> pending =
        reading['pending'] as Map<dynamic, dynamic>? ??
        const <dynamic, dynamic>{};
    final Map<dynamic, dynamic> providing =
        payload['providing'] as Map<dynamic, dynamic>? ??
        const <dynamic, dynamic>{};
    final Map<dynamic, dynamic> indexing =
        payload['indexing'] as Map<dynamic, dynamic>? ??
        const <dynamic, dynamic>{};
    final Map<dynamic, dynamic> ownList =
        indexing['ownList'] as Map<dynamic, dynamic>? ??
        const <dynamic, dynamic>{};

    final relays = <NetStateRelay>[];
    for (final Object? row
        in reading['relays'] as List<Object?>? ?? const <Object?>[]) {
      if (row is! Map) continue;
      final Object? id = row['relay'];
      if (id is! String || id.isEmpty) continue;
      relays.add(
        NetStateRelay(
          id: id,
          relayType: row['relayType'] as String? ?? 'general',
          connected: row['connected'] == true,
          alive: row['alive'] == true,
          userDisabled: row['userDisabled'] == true,
          wipedForMe: row['wipedForMe'] == true,
          subscriptions: _intOf(row['subscriptions']),
          latencyMs: _intOf(row['latencyMs']),
          usefulness: _doubleOf(row['usefulness']),
          degraded: row['degraded'] == true,
          demoted: row['demoted'] == true,
          temporary: row['temporary'] == true,
          lastError: switch (row['lastError']) {
            (String s) when s.isNotEmpty => s,
            _ => null,
          },
        ),
      );
    }

    final declined = <String, int>{};
    final Object? declinedRaw = providing['declined'];
    if (declinedRaw is Map) {
      declinedRaw.forEach((Object? k, Object? v) {
        if (k is String && v is num) declined[k] = v.toInt();
      });
    }

    final welcome = <NetStateWelcome>[];
    for (final Object? row
        in providing['welcome'] as List<Object?>? ?? const <Object?>[]) {
      if (row is! Map) continue;
      final Object? pubkey = row['pubkey'];
      if (pubkey is! String || pubkey.isEmpty) continue;
      welcome.add(
        NetStateWelcome(
          pubkey: pubkey,
          itemsUsed: _intOf(row['itemsUsed']),
          windowEndsAt: _timeOf(row['windowEndsAt']),
        ),
      );
    }

    return NetStateSnapshot(
      rawJson: jsonEncode(payload),
      relays: relays,
      wantedIds: _intOf(pending['wantedIds']),
      inFlightFetches: _intOf(pending['inFlightFetches']),
      receivedTotal: _sumKinds(providing['wantsReceived']),
      answeredTotal: _sumKinds(providing['answered']),
      declined: declined,
      servedItems: _intOf(providing['servedItems']),
      welcome: welcome,
      nameSearches: _intOf(providing['nameSearches']),
      nameSearchHits: _intOf(providing['nameSearchHits']),
      dTagSearches: _intOf(providing['dtagSearches']),
      dTagSearchHits: _intOf(providing['dtagSearchHits']),
      nodeRelayRows: _intOf(indexing['nodeRelayRows']),
      nodeRelayHolders: _intOf(indexing['nodeRelayHolders']),
      ownListPublished: ownList['published'] == true,
      ownListRelays: <String>[
        for (final Object? r in ownList['relays'] as List<Object?>? ?? const [])
          if (r is String) r,
      ],
      ownListPublishedAt: _timeOf(ownList['publishedAt']),
      heldAuthors: _intOf(indexing['heldAuthors']),
    );
  }
}

int _intOf(Object? v) => v is num ? v.toInt() : 0;

double _doubleOf(Object? v) => v is num ? v.toDouble() : 0.0;

DateTime? _timeOf(Object? v) =>
    v is String && v.isNotEmpty ? DateTime.tryParse(v) : null;

int _sumKinds(Object? v) {
  if (v is! Map) return 0;
  int total = 0;
  for (final Object? x in v.values) {
    if (x is num) total += x.toInt();
  }
  return total;
}

/// The live coordination snapshot (relays-as-trackers ticket 08): what this
/// node reads, serves and holds, produced by the one NetState and read by
/// the Network section on the diagnostics screen.
///
/// Polled - deliberately, and only while a reader watches: the op reads the
/// relay-directory rows through the store, so a metronome would do that read
/// with no screen open. The cadence below is the screen's own heartbeat;
/// refresh invalidation after the answer, not on a timer edge, so a slow op
/// can never stack reads.
final netStateProvider = FutureProvider<NetStateSnapshot>((ref) async {
  final timer = Timer(netStateRefresh, ref.invalidateSelf);
  ref.onDispose(timer.cancel);

  final payload = await ref
      .watch(engineProvider)
      .query(
        module: BackendEndpoints.netModule,
        operation: BackendEndpoints.netState,
        // Boot-burst contention (wasm-reload ticket): the poll fires on
        // screen mount, which the restore replay window overlaps; an
        // idempotent read re-issues rather than caching a timeout for 45s.
        retries: 2,
      );
  return NetStateSnapshot.parseForTest(payload);
}, retry: (_, _) => null);

/// The poll cadence behind [netStateProvider]. A widget test's fake clock would
/// otherwise leak a pending timer past its own teardown.
@visibleForTesting
Duration netStateRefresh = const Duration(seconds: 45);
