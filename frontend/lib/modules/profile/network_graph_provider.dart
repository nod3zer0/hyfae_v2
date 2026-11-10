import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../src/core/contracts/backend_endpoints.dart';

/// One person in the network map (network-map-v2 ticket 02): a node
/// this device's node knows — follows, or holds a trust value about —
/// with the axes the map and its filters slice on. Mirrors the
/// rendezvous.graph response's people row verbatim; parsing is the
/// provider's whole job, aggregation is the backend's.
class NetworkGraphPerson {
  const NetworkGraphPerson({
    required this.pubkey,
    required this.name,
    required this.followed,
    required this.follower,
    required this.trust,
    required this.trustFound,
    required this.trustTags,
    required this.agreement,
    required this.agreementFound,
  });

  final String pubkey;
  final String name;
  final bool followed;
  final bool follower;

  /// Overall (""-tag) trust score. [trustFound] distinguishes "no
  /// trust stated" from "trust stated as zero" — an absent trust is
  /// not a zero trust, and the map must not tint someone it merely
  /// knows nothing about.
  final double trust;
  final bool trustFound;

  /// Per-tag trust scores from the raw self vector — what THIS node
  /// itself stated, never the peers' propagated blend.
  final Map<String, double> trustTags;

  /// This device's own average explicit agreement with the person's
  /// posts. [agreementFound] carries the same absent-vs-zero rule.
  final double agreement;
  final bool agreementFound;

  /// label answers what the node chip renders.
  String get label {
    if (name.isNotEmpty) return name;
    if (pubkey.length > 8) return pubkey.substring(0, 8);
    return pubkey;
  }
}

/// A stored follow relation: from follows to.
class NetworkGraphFollow {
  const NetworkGraphFollow({required this.from, required this.to});

  final String from;
  final String to;
}

/// One relay node in the network map: a relay some known person
/// advertises, with who advertises it and the union of roles given.
class NetworkGraphRelay {
  const NetworkGraphRelay({
    required this.url,
    required this.kind,
    required this.users,
  });

  /// The normalized relay URL.
  final String url;

  /// "inbox", "outbox", or "both" — the union of the advertised roles.
  final String kind;

  /// The pubkeys advertising this relay.
  final List<String> users;

  /// host answers the node chip's label: the URL without its scheme
  /// noise ("wss://" and trailing slash stay off the chip).
  String get host {
    String h = url;
    for (final String scheme in <String>[
      'wss://',
      'ws://',
      'https://',
      'http://',
    ]) {
      if (h.startsWith(scheme)) {
        h = h.substring(scheme.length);
        break;
      }
    }
    if (h.endsWith('/')) {
      h = h.substring(0, h.length - 1);
    }
    return h;
  }
}

/// One of this node's own relays, with the classification and the
/// off-verdict visible ("which are we" includes the ones we turned
/// off — a verdict the user cannot see is a verdict they cannot undo).
class NetworkGraphSelfRelay {
  const NetworkGraphSelfRelay({
    required this.url,
    required this.kind,
    required this.disabled,
  });

  final String url;
  final String kind;
  final bool disabled;

  String get host =>
      NetworkGraphRelay(url: url, kind: kind, users: const <String>[]).host;
}

/// The whole network map (network-map-v2 ticket 02): the people this
/// node knows, their advertised relays, and self's own relays. One
/// `rendezvous.graph` call — what the op returns is what renders, no
/// client-side aggregation. Plain value classes with equality because
/// the filter ticket (03) derives filtered views over this model, and
/// distinct-but-equal rebuilds are wasted frames.
class NetworkGraph {
  const NetworkGraph({
    required this.self,
    required this.people,
    required this.follows,
    required this.relays,
    required this.selfRelays,
  });

  final String self;
  final List<NetworkGraphPerson> people;
  final List<NetworkGraphFollow> follows;
  final List<NetworkGraphRelay> relays;
  final List<NetworkGraphSelfRelay> selfRelays;

  bool get isEmpty => people.isEmpty && relays.isEmpty && selfRelays.isEmpty;
}

/// The network map's data source: one `rendezvous.graph` query, the
/// followsProvider shape (Notifier over AsyncValue, build kicks the
/// fetch, refresh re-runs it — pull-to-refresh invalidates).
final networkGraphProvider =
    NotifierProvider<NetworkGraphController, AsyncValue<NetworkGraph>>(
      NetworkGraphController.new,
    );

class NetworkGraphController extends Notifier<AsyncValue<NetworkGraph>> {
  @override
  AsyncValue<NetworkGraph> build() {
    unawaited(_refresh());
    return const AsyncValue<NetworkGraph>.loading();
  }

  Future<void> _refresh() async {
    try {
      final Map<String, dynamic> payload = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.rendezvousModule,
        operation: BackendEndpoints.rendezvousGraph,
        // Ticket 07: store-local read — a timeout is a dropped/congested
        // answer, so the retry asks again instead of just waiting longer.
        retries: 2,
      );
      state = AsyncValue<NetworkGraph>.data(_parse(payload));
    } catch (e, st) {
      state = AsyncValue<NetworkGraph>.error(e, st);
    }
  }

  Future<void> refresh() => _refresh();

  /// The payload parser, public for the provider tests (network-map-v2
  /// ticket 02): the parse is the provider's whole job, so the tests
  /// pin it without a widget tree.
  static NetworkGraph parseForTest(Map<String, dynamic> payload) =>
      _parse(payload);

  static NetworkGraph _parse(Map<String, dynamic> payload) {
    final List<NetworkGraphPerson> people = <NetworkGraphPerson>[];
    final Object? peopleRaw = payload['people'];
    if (peopleRaw is List) {
      for (final dynamic raw in peopleRaw) {
        if (raw is Map) {
          final Map<String, dynamic> row = Map<String, dynamic>.from(raw);
          final Object? tagsRaw = row['trustTags'];
          final Map<String, double> trustTags = <String, double>{};
          if (tagsRaw is Map) {
            tagsRaw.forEach((Object? tag, Object? score) {
              final double? value = (score as num?)?.toDouble();
              if (value != null) {
                trustTags[tag.toString()] = value;
              }
            });
          }
          people.add(
            NetworkGraphPerson(
              pubkey: row['pubkey']?.toString() ?? '',
              name: row['name']?.toString() ?? '',
              followed: row['followed'] == true,
              follower: row['follower'] == true,
              trust: (row['trust'] as num?)?.toDouble() ?? 0,
              trustFound: row['trustFound'] == true,
              trustTags: trustTags,
              agreement: (row['agreement'] as num?)?.toDouble() ?? 0,
              agreementFound: row['agreementFound'] == true,
            ),
          );
        }
      }
    }

    final List<NetworkGraphRelay> relays = <NetworkGraphRelay>[];
    final Object? relaysRaw = payload['relays'];
    if (relaysRaw is List) {
      for (final dynamic raw in relaysRaw) {
        if (raw is Map) {
          final Map<String, dynamic> row = Map<String, dynamic>.from(raw);
          final List<String> users = <String>[];
          final Object? usersRaw = row['users'];
          if (usersRaw is List) {
            for (final dynamic u in usersRaw) {
              final String pubkey = u.toString();
              if (pubkey.isNotEmpty) {
                users.add(pubkey);
              }
            }
          }
          relays.add(
            NetworkGraphRelay(
              url: row['url']?.toString() ?? '',
              kind: row['kind']?.toString() ?? 'both',
              users: users,
            ),
          );
        }
      }
    }

    final List<NetworkGraphSelfRelay> selfRelays = <NetworkGraphSelfRelay>[];
    final Object? selfRelaysRaw = payload['selfRelays'];
    if (selfRelaysRaw is List) {
      for (final dynamic raw in selfRelaysRaw) {
        if (raw is Map) {
          final Map<String, dynamic> row = Map<String, dynamic>.from(raw);
          selfRelays.add(
            NetworkGraphSelfRelay(
              url: row['url']?.toString() ?? '',
              kind: row['kind']?.toString() ?? 'general',
              disabled: row['disabled'] == true,
            ),
          );
        }
      }
    }

    final List<NetworkGraphFollow> follows = <NetworkGraphFollow>[];
    final Object? followsRaw = payload['follows'];
    if (followsRaw is List) {
      for (final dynamic raw in followsRaw) {
        if (raw is Map) {
          final String from = raw['from']?.toString() ?? '';
          final String to = raw['to']?.toString() ?? '';
          if (from.isNotEmpty && to.isNotEmpty) {
            follows.add(NetworkGraphFollow(from: from, to: to));
          }
        }
      }
    }

    return NetworkGraph(
      self: payload['self']?.toString() ?? '',
      people: people,
      follows: follows,
      relays: relays,
      selfRelays: selfRelays,
    );
  }
}
