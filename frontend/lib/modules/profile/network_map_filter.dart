// network-map-v2 ticket 03: the network map's filters — the Obsidian-
// graph-view slice over ticket 02's read. All filtering is view-level:
// the graph is already loaded, the filters derive a smaller NetworkGraph
// from it, no refetch (a filter that re-queries the engine is a filter
// that can lie about being instant).
import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'network_graph_provider.dart';

/// The map's filter state (network-map-v2 ticket 03). All axes
/// optional, all defaults off — the unfiltered view is the zero state.
///
/// The absent-vs-zero rule from tickets 01/02 carries through: an
/// absent trust is not a zero trust, an absent agreement is not a zero
/// agreement. Each score axis therefore pairs its threshold with an
/// include-absent toggle that only applies while the axis is active;
/// an inactive axis lets everyone through.
class NetworkMapFilter {
  const NetworkMapFilter({
    this.query = '',
    this.minTrust,
    this.includeUntrusted = false,
    this.minAgreement = -1,
    this.maxAgreement = 1,
    this.includeUnrated = false,
    this.tags = const <String>{},
    this.followedOnly = false,
    this.followerOnly = false,
    this.showInboxRelays = true,
    this.showOutboxRelays = true,
  });

  /// Case-insensitive substring over the stored name and public key.
  final String query;

  /// Minimum overall trust, 0..1. Null = the axis is off.
  final double? minTrust;

  /// Whether people with no trust stated pass the trust axis when it
  /// is active. Default false: a trust filter that keeps the untrusted
  /// would be a no-op filter.
  final bool includeUntrusted;

  /// Agreement window, -1..+1. The axis is active when the window is
  /// narrower than the full range.
  final double minAgreement;
  final double maxAgreement;

  /// Whether never-rated people pass the agreement axis when it is
  /// active (the same absent-not-zero rule as [includeUntrusted]).
  final bool includeUnrated;

  /// Selected tags, any-of semantics: a person passes if they carry
  /// any selected tag. Empty set = the axis is off. Any-of (not
  /// all-of) is the Obsidian default and the friendlier mental model —
  /// recorded here as the deliberate scope line.
  final Set<String> tags;

  final bool followedOnly;
  final bool followerOnly;

  /// Relay-kind switches. A relay advertised as both roles passes if
  /// either switch is on; self's "general" relays always pass (a
  /// general relay is neither inbox nor outbox — hiding it answers a
  /// question the switches do not ask).
  final bool showInboxRelays;
  final bool showOutboxRelays;

  bool get queryActive => query.trim().isNotEmpty;

  bool get trustActive => minTrust != null;

  bool get agreementActive => minAgreement > -1 || maxAgreement < 1;

  bool get tagsActive => tags.isNotEmpty;

  bool get isActive =>
      queryActive ||
      trustActive ||
      agreementActive ||
      tagsActive ||
      followedOnly ||
      followerOnly ||
      !showInboxRelays ||
      !showOutboxRelays;

  NetworkMapFilter copyWith({
    String? query,
    Object? minTrust = _unset,
    bool? includeUntrusted,
    double? minAgreement,
    double? maxAgreement,
    bool? includeUnrated,
    Set<String>? tags,
    bool? followedOnly,
    bool? followerOnly,
    bool? showInboxRelays,
    bool? showOutboxRelays,
  }) {
    return NetworkMapFilter(
      query: query ?? this.query,
      minTrust: minTrust == _unset ? this.minTrust : minTrust as double?,
      includeUntrusted: includeUntrusted ?? this.includeUntrusted,
      minAgreement: minAgreement ?? this.minAgreement,
      maxAgreement: maxAgreement ?? this.maxAgreement,
      includeUnrated: includeUnrated ?? this.includeUnrated,
      tags: tags ?? this.tags,
      followedOnly: followedOnly ?? this.followedOnly,
      followerOnly: followerOnly ?? this.followerOnly,
      showInboxRelays: showInboxRelays ?? this.showInboxRelays,
      showOutboxRelays: showOutboxRelays ?? this.showOutboxRelays,
    );
  }

  static const Object _unset = Object();

  /// The graph filtered down: people that pass every active axis, and
  /// the relay view those people justify. A peer relay drops out when
  /// its kind is switched off OR nobody shown advertises it (a relay
  /// nobody shown uses is noise); self stays, and self's relays follow
  /// the same kind switches.
  NetworkGraph apply(NetworkGraph graph) {
    if (!isActive) {
      return graph;
    }

    final List<NetworkGraphPerson> people = graph.people
        .where(_personPasses)
        .toList();
    final Set<String> shownPubkeys = people
        .map((NetworkGraphPerson p) => p.pubkey)
        .toSet();

    final List<NetworkGraphRelay> relays = graph.relays
        .where(
          (NetworkGraphRelay relay) =>
              _relayKindPasses(relay.kind) &&
              relay.users.any((String u) => shownPubkeys.contains(u)),
        )
        .toList();

    final List<NetworkGraphSelfRelay> selfRelays = graph.selfRelays
        .where((NetworkGraphSelfRelay relay) => _relayKindPasses(relay.kind))
        .toList();

    return NetworkGraph(
      self: graph.self,
      people: people,
      follows: graph.follows.where((NetworkGraphFollow edge) {
        final bool fromShown =
            edge.from == graph.self || shownPubkeys.contains(edge.from);
        return fromShown && shownPubkeys.contains(edge.to);
      }).toList(),
      relays: relays,
      selfRelays: selfRelays,
    );
  }

  bool _personPasses(NetworkGraphPerson p) {
    if (queryActive) {
      final String needle = query.trim().toLowerCase();
      if (!p.name.toLowerCase().contains(needle) &&
          !p.pubkey.toLowerCase().contains(needle)) {
        return false;
      }
    }
    if (trustActive) {
      if (!p.trustFound) {
        if (!includeUntrusted) return false;
      } else if (p.trust < minTrust!) {
        return false;
      }
    }
    if (agreementActive) {
      if (!p.agreementFound) {
        if (!includeUnrated) return false;
      } else if (p.agreement < minAgreement || p.agreement > maxAgreement) {
        return false;
      }
    }
    if (tagsActive && !p.trustTags.keys.any(tags.contains)) {
      return false;
    }
    if (followedOnly && !p.followed) return false;
    if (followerOnly && !p.follower) return false;
    return true;
  }

  bool _relayKindPasses(String kind) {
    switch (kind) {
      case 'inbox':
        return showInboxRelays;
      case 'outbox':
        return showOutboxRelays;
      default:
        // "both" passes if either role is wanted; "general" is not an
        // inbox/outbox classification at all.
        return kind == 'general' || showInboxRelays || showOutboxRelays;
    }
  }

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) return true;
    return other is NetworkMapFilter &&
        other.query == query &&
        other.minTrust == minTrust &&
        other.includeUntrusted == includeUntrusted &&
        other.minAgreement == minAgreement &&
        other.maxAgreement == maxAgreement &&
        other.includeUnrated == includeUnrated &&
        setEquals(other.tags, tags) &&
        other.followedOnly == followedOnly &&
        other.followerOnly == followerOnly &&
        other.showInboxRelays == showInboxRelays &&
        other.showOutboxRelays == showOutboxRelays;
  }

  @override
  int get hashCode => Object.hash(
    query,
    minTrust,
    includeUntrusted,
    minAgreement,
    maxAgreement,
    includeUnrated,
    Object.hashAll(tags),
    followedOnly,
    followerOnly,
    showInboxRelays,
    showOutboxRelays,
  );
}

/// The map's filter state, the FeedFilterSheet controller shape: one
/// Notifier holding a value object, setFilter writes it whole, reset
/// returns to the zero state. No persistence — a map filter is a
/// moment's slice, not a preference.
final networkMapFilterProvider =
    NotifierProvider<NetworkMapFilterController, NetworkMapFilter>(
      NetworkMapFilterController.new,
    );

class NetworkMapFilterController extends Notifier<NetworkMapFilter> {
  @override
  NetworkMapFilter build() => const NetworkMapFilter();

  void setFilter(NetworkMapFilter filter) => state = filter;

  void reset() => state = const NetworkMapFilter();
}

/// The derived, filtered graph — graph x filter, no engine call. The
/// screen watches this instead of the raw graph; the sheet watches the
/// raw one for the tag union (chips come from the data itself, so a
/// tag selected away from must still be offerable).
final filteredGraphProvider = Provider<AsyncValue<NetworkGraph>>((ref) {
  final AsyncValue<NetworkGraph> graphAsync = ref.watch(networkGraphProvider);
  final NetworkMapFilter filter = ref.watch(networkMapFilterProvider);
  return graphAsync.whenData((NetworkGraph graph) => filter.apply(graph));
});
