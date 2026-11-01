import 'dart:async';

import 'package:flutter/foundation.dart' show visibleForTesting;
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';

/// One hyfae node whose kind-11003 announcement this node still believes
/// (relays-as-trackers ticket 10, surfaced by the peer plane): a pubkey whose
/// posts can be fetched directly from its author, plus the relays the
/// announcement says it listens on.
class PeerBookEntry {
  const PeerBookEntry({required this.pubkey, required this.relays});

  final String pubkey;

  /// The relays the announcement names, in the order the peer published them
  /// — the peer's own ranking (the dialer asks the first one first), so the
  /// panel keeps that order rather than silently re-sorting somebody else's
  /// ranking. Empty when the announcement named none: on this transport the
  /// pubkey itself is the rendezvous, so an empty listen set is a way to be
  /// reached, not a broken row.
  final List<String> relays;
}

/// The peer-capability address book (relays-as-trackers tickets 04d/10): who
/// announced running hyfae and is still inside the freshness floor.
///
/// Self is deliberately not an entry: the backend answers with the dial
/// path's own read (net.peers over AnnouncedPeers), which excludes this node
/// by the same rule that stops a fetch from dialing itself — a "who could I
/// ask" list that includes the asker answers a different question, and the
/// net.state count's inclusion of self is why the two live behind two ops.
final peerBookProvider = FutureProvider<List<PeerBookEntry>>((ref) async {
  // The book moves on announcement time, not frame time. One cheap view read
  // per period (net.peers never touches the store, unlike net.state's
  // directory count) is the whole traffic; the lag this buys — a peer's
  // first announcement can take one period to surface its mark — is fine for
  // a mark that means "fetchable directly", never a gate. Scheduled after
  // the answer rather than as a metronome so a slow op cannot stack reads.
  final timer = Timer(peerBookRefresh, ref.invalidateSelf);
  ref.onDispose(timer.cancel);

  final payload = await EngineHelper.sendQuery(
    engine: ref.watch(engineProvider),
    module: BackendEndpoints.netModule,
    operation: BackendEndpoints.netPeers,
  );

  // The wire carries one row per announced relay; the surface wants one row
  // per peer. Grouped HERE rather than by whoever renders, because the order
  // rule (publisher's own relay ranking, preserved) has exactly one place it
  // can drift from if it lives twice.
  final byPeer = <String, List<String>>{};
  for (final row in payload['peers'] as List<Object?>? ?? const <Object?>[]) {
    if (row is! Map) continue;
    final peer = row['peer'];
    if (peer is! String || peer.isEmpty) continue;
    // Rows with an unknown transport are kept as membership (the mark asks
    // "did they announce hyfae", not "do I speak their dial protocol") but
    // contribute no relay line.
    final addr = row['addr'];
    byPeer.putIfAbsent(peer, () => <String>[]);
    if (addr is String && addr.isNotEmpty && !byPeer[peer]!.contains(addr)) {
      byPeer[peer]!.add(addr);
    }
  }
  final entries =
      byPeer.entries
          .map((e) => PeerBookEntry(pubkey: e.key, relays: e.value))
          .toList()
        // Deterministic panel order; the relay order inside each entry stays the
        // publisher's own.
        ..sort((a, b) => a.pubkey.compareTo(b.pubkey));
  return entries;
}, retry: (_, _) => null);

/// The poll cadence behind [peerBookProvider]. A static the way
/// suggest_tags_provider's debounce is one: a widget test's fake clock would
/// otherwise leak a pending 45s timer past its own teardown.
@visibleForTesting
Duration peerBookRefresh = const Duration(seconds: 45);

/// Positive-only membership question for the author-row mark: true ONLY on
/// an answer that names this pubkey. Loading, an engine error, and a real
/// absence all read false — the mark is a claim about the author, and
/// "we could not check" is not permission to make it. The negative is
/// equally unclaimable, which is why nothing renders for it either: no mark
/// never means "this author does not run hyfae".
final runsHyfaeProvider = Provider.family<bool, String>((ref, String pubkey) {
  final book = ref.watch(peerBookProvider).value;
  if (book == null) return false;
  return book.any((e) => e.pubkey == pubkey);
});

/// A peer's stored display name for the panel row, null-shaped when nothing
/// was ever ingested or the ask failed — the kind-0 is an enrichment, and the
/// honest fallback is the npub short form (the network-map nameless-target
/// rule), never a spinner and never an error row under a peer that is
/// dialable either way. The reject is swallowed for the same reason
/// ProfileService.fetchMissing swallows its own.
final peerProfileNameProvider = FutureProvider.family<String?, String>((
  ref,
  String pubkey,
) async {
  try {
    final payload = await EngineHelper.sendQuery(
      engine: ref.watch(engineProvider),
      module: BackendEndpoints.profileModule,
      operation: BackendEndpoints.profileGet,
      payload: <String, Object?>{'pubkey': pubkey},
    );
    final name = payload['name']?.toString().trim() ?? '';
    return name.isEmpty ? null : name;
  } catch (_) {
    return null;
  }
});
