import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../engine/engine_helper.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import "../engine_provider.dart";

/// One direction's raw counters for one participation window
/// (relays-as-trackers ticket 05).
class ParticipationSide {
  const ParticipationSide({
    required this.items,
    required this.bytes,
    required this.requests,
    required this.answered,
    required this.declined,
  });

  final int items;
  final int bytes;
  final int requests;
  final int answered;
  final int declined;
}

/// One window: both directions' counters and the two ratios.
class ParticipationWindow {
  const ParticipationWindow({
    required this.out,
    required this.inbound,
    required this.servedRatio,
    required this.exchangeRatio,
  });

  final ParticipationSide out;
  final ParticipationSide inbound;
  /// out / (out + in): 1 is a pure seed, 0 a pure leech, -1 no evidence.
  final double servedRatio;
  /// out / in, capped at the backend's display ceiling.
  final double exchangeRatio;
}

/// One counterparty's participation readout.
class ParticipationPeer {
  const ParticipationPeer({
    required this.pubkey,
    required this.day,
    required this.week,
    required this.month,
    required this.classification,
    required this.relayHelpBonus,
  });

  final String pubkey;
  final ParticipationWindow day;
  final ParticipationWindow week;
  final ParticipationWindow month;
  /// "seed", "balanced", "leech", or "" — neutral, the little-evidence
  /// answer.
  final String classification;
  /// The coordination plane's share of the blended score, capped at a
  /// quarter.
  final double relayHelpBonus;
}

/// The participation ledger's whole readout: the local node's own totals
/// plus one row per counterparty with observed exchange.
class ParticipationSnapshot {
  const ParticipationSnapshot({
    required this.self,
    required this.peers,
  });

  final ParticipationPeer self;
  final List<ParticipationPeer> peers;
}

/// Parses the backend's `rendezvous.participation` payload into the typed
/// snapshot. Exposed for the provider's tests: the wire contract is what
/// this function accepts, and the section renders what it returns.
ParticipationSnapshot parseParticipationPayload(Map<String, Object?> payload) {
  final Object? self = payload['self'];
  final Object? peers = payload['peers'];
  final List<ParticipationPeer> rows = <ParticipationPeer>[];
  for (final Object? row in peers as List<Object?>? ?? const <Object?>[]) {
    if (row is! Map) continue;
    final ParticipationPeer parsed = _parsePeer(row);
    if (parsed.pubkey.isEmpty) continue;
    rows.add(parsed);
  }
  rows.sort((ParticipationPeer a, ParticipationPeer b) => a.pubkey.compareTo(b.pubkey));
  return ParticipationSnapshot(
    self: _parsePeer(self),
    peers: rows,
  );
}

ParticipationSide _parseSide(Object? side) {
  final Map<dynamic, dynamic> m = side as Map<dynamic, dynamic>? ?? const {};
  return ParticipationSide(
    items: _int(m['items']),
    bytes: _int(m['bytes']),
    requests: _int(m['requests']),
    answered: _int(m['answered']),
    declined: _int(m['declined']),
  );
}

ParticipationWindow _parseWindow(Object? window) {
  final Map<dynamic, dynamic> m = window as Map<dynamic, dynamic>? ?? const {};
  return ParticipationWindow(
    out: _parseSide(m['out']),
    inbound: _parseSide(m['in']),
    servedRatio: _double(m['servedRatio']),
    exchangeRatio: _double(m['exchangeRatio']),
  );
}

ParticipationPeer _parsePeer(Object? peer) {
  final Map<dynamic, dynamic> m = peer as Map<dynamic, dynamic>? ?? const {};
  return ParticipationPeer(
    pubkey: m['pubkey'] as String? ?? '',
    day: _parseWindow(m['day']),
    week: _parseWindow(m['week']),
    month: _parseWindow(m['month']),
    classification: m['classification'] as String? ?? '',
    relayHelpBonus: _double(m['relayHelpBonus']),
  );
}

int _int(Object? v) => switch (v) {
      (int i) => i,
      (double d) => d.toInt(),
      (String s) => int.tryParse(s) ?? 0,
      _ => 0,
    };

double _double(Object? v) => switch (v) {
      (double d) => d,
      (int i) => i.toDouble(),
      (String s) => double.tryParse(s) ?? 0,
      _ => 0,
    };

/// The diagnostics screen's participation readout, fetched from the
/// backend's `rendezvous.participation` op (relays-as-trackers ticket 08).
/// A fresh account reads as all-neutral — the backend's empty shape is a
/// valid answer, not an error, and the section renders it honestly.
final participationProvider = FutureProvider<ParticipationSnapshot>((ref) async {
  final timer = Timer(const Duration(minutes: 1), ref.invalidateSelf);
  ref.onDispose(timer.cancel);

  final Map<String, Object?> payload = await EngineHelper.sendQuery(
    engine: ref.watch(engineProvider),
    module: BackendEndpoints.rendezvousModule,
    operation: BackendEndpoints.participationGet,
  );

  return parseParticipationPayload(payload);
}, retry: (_, _) => null);

/// One counterparty's row out of the snapshot, the profile's read
/// (fix-continuation's Display section: participation shows on the
/// profile too, not only diagnostics). Null when the peer carries no
/// observed exchange in any window — an absent row is the honest
/// answer, never a fabricated 0 the ledger never earned.
final peerParticipationProvider =
    Provider.family<ParticipationPeer?, String>((ref, pubkey) {
  final ParticipationSnapshot? snap = ref.watch(participationProvider).value;
  if (snap == null) {
    return null;
  }
  for (final ParticipationPeer peer in snap.peers) {
    if (peer.pubkey == pubkey) {
      return peer;
    }
  }
  return null;
});
