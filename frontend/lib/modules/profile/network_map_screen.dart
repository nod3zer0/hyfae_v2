import 'dart:math';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:graphview/GraphView.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import 'network_graph_provider.dart';
import 'network_map_filter.dart';
import 'network_map_filter_sheet.dart';
import 'profile_screen.dart';

/// The network map (network-map-v2 ticket 02): everyone this node knows
/// — direct follows plus anyone a trust value is held about — and the
/// relays those people advertise as inbox/outbox, plus our own relays.
/// The restore of the profile-screen graph removed in ui-rework ticket
/// 25, this time over the real `rendezvous.graph` read instead of the
/// hard-coded fake nodes the old one rendered.
///
/// The layout is force-directed (Fruchterman-Reingold), the Obsidian
/// network view reference the user named: pan/zoom via InteractiveViewer,
/// person nodes tinted by trust, relay nodes shaped apart from people,
/// self visually prominent. Person-to-person edges are deliberately NOT
/// drawn: the read is self-perspective only (followed/follower flags
/// render as node badges instead), and a hairball of third-party
/// relationships the node cannot actually see would be theater.
class NetworkMapScreen extends ConsumerWidget {
  const NetworkMapScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    // The filtered view, not the raw read: the sheet's axes slice the
    // loaded graph without a refetch (network-map-v2 ticket 03).
    final AsyncValue<NetworkGraph> graphAsync =
        ref.watch(filteredGraphProvider);

    Widget body = graphAsync.when(
      loading: () => const Center(
        child: CircularProgressIndicator(color: HyfaeColors.accent),
      ),
      error: (Object error, StackTrace stackTrace) => ListView(
        // RefreshIndicator needs a scrollable even on the error
        // branch — pull-to-retry is the recovery path.
        children: <Widget>[
          const SizedBox(height: 120),
          Icon(Icons.cloud_off, color: HyfaeColors.red, size: 36),
          const SizedBox(height: 12),
          Center(
            child: Text(
              l10n.networkMapLoadFailed(error.toString()),
              style: const TextStyle(color: HyfaeColors.red, fontSize: 13),
              textAlign: TextAlign.center,
            ),
          ),
        ],
      ),
      data: (NetworkGraph graph) {
        if (graph.isEmpty) {
          // Which empty this is: no people known at all, or the
          // filter hiding everyone. The raw read distinguishes
          // them; a blank canvas would not.
          final NetworkGraph? raw = ref.read(networkGraphProvider).value;
          if (raw != null && raw.people.isNotEmpty) {
            return ListView(
              children: <Widget>[
                const SizedBox(height: 120),
                Icon(Icons.filter_alt_off,
                    color: HyfaeColors.textMuted, size: 36),
                const SizedBox(height: 12),
                Center(
                  child: Text(
                    l10n.networkMapFilteredEmpty,
                    style: const TextStyle(color: HyfaeColors.textMuted),
                    textAlign: TextAlign.center,
                  ),
                ),
              ],
            );
          }
          return ListView(
            // Same scrollable rule as the error branch.
            children: <Widget>[
              const SizedBox(height: 120),
              Icon(Icons.hub_outlined, color: HyfaeColors.textMuted, size: 36),
              const SizedBox(height: 12),
              Center(
                child: Text(
                  l10n.networkMapEmpty,
                  style: const TextStyle(color: HyfaeColors.textMuted),
                  textAlign: TextAlign.center,
                ),
              ),
            ],
          );
        }
        return _NetworkGraphView(graph: graph);
      },
    );

    // Pull-to-refresh only on the scrollable branches. Wrapping the
    // graph itself would pit the RefreshIndicator's vertical drag
    // against the InteractiveViewer's pan — and the pan must win on
    // a canvas whose whole point is moving around. The graph branch
    // refreshes through the AppBar-less routes anyway (reopen, or a
    // filter change repopulating the view).
    final bool graphVisible = graphAsync.hasValue &&
        !(graphAsync.value?.isEmpty ?? true) &&
        !graphAsync.isRefreshing;
    if (!graphVisible) {
      body = RefreshIndicator(
        color: HyfaeColors.accent,
        onRefresh: () => ref.read(networkGraphProvider.notifier).refresh(),
        child: body,
      );
    }

    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.networkMapTitle),
        actions: <Widget>[
          IconButton(
            tooltip: l10n.networkMapFilterTooltip,
            icon: Icon(
              Icons.tune,
              color: ref.watch(networkMapFilterProvider).isActive
                  ? HyfaeColors.accent
                  : HyfaeColors.textDim,
            ),
            onPressed: () => showModalBottomSheet<void>(
              context: context,
              builder: (BuildContext sheetContext) =>
                  const NetworkMapFilterSheet(),
            ),
          ),
        ],
      ),
      body: body,
    );
  }
}

/// The graph body: builds the GraphView graph from the model and lays
/// it out force-directed. A StatefulWidget only to own the algorithm
/// instance across rebuilds — the graph itself rebuilds from the
/// model each time (a change in data re-runs the layout, which is
/// the honest behaviour: the map is a view of current data, not a
/// cached arrangement of stale data).
class _NetworkGraphView extends StatefulWidget {
  const _NetworkGraphView({required this.graph});

  final NetworkGraph graph;

  @override
  State<_NetworkGraphView> createState() => _NetworkGraphViewState();
}

class _NetworkGraphViewState extends State<_NetworkGraphView> {
  late final _RadialLayoutAlgorithm _algorithm;

  @override
  void initState() {
    super.initState();
    _algorithm = _RadialLayoutAlgorithm();
  }

  @override
  Widget build(BuildContext context) {
    final NetworkGraph graph = widget.graph;

    // Node ids: "person:<pubkey>" for people, "relay:<url>" for peers'
    // relays, "self" and "selfRelay:<url>" for us. Ids never collide:
    // the prefixes differ from every pubkey and URL shape.
    final Graph view = Graph()..isTree = false;
    final Map<String, NetworkGraphPerson> peopleById =
        <String, NetworkGraphPerson>{};
    for (final NetworkGraphPerson person in graph.people) {
      final String id = 'person:${person.pubkey}';
      peopleById[id] = person;
      view.addNode(Node.Id(id));
    }
    final Map<String, NetworkGraphRelay> relaysById =
        <String, NetworkGraphRelay>{};
    for (final NetworkGraphRelay relay in graph.relays) {
      final String id = 'relay:${relay.url}';
      relaysById[id] = relay;
      view.addNode(Node.Id(id));
      for (final String user in relay.users) {
        // An edge only for a user the map shows: the op's users list can
        // name people outside the people set (they follow us; we do not
        // know them), and GraphView edges to absent nodes fabricate
        // nodes of their own.
        if (peopleById.containsKey('person:$user')) {
          view.addEdge(
            Node.Id('person:$user'),
            Node.Id(id),
            paint: Paint()
              ..color = _relayEdgeColor(relay.kind)
              ..strokeWidth = 1.2
              ..style = PaintingStyle.stroke,
          );
        }
      }
    }
    view.addNode(Node.Id('self'));
    // Self knows every person in the people set — that IS the set's
    // definition (follow or held trust) — so every person gets a
    // self edge. This is also a graphview 1.5.1 constraint:
    // getVisibleGraphOnly() builds its layout graph from edges only,
    // so a node with no edge is never positioned (and an all-isolated
    // graph crashes positionCluster on an empty cluster list). A
    // relay-less person stays on the map through their self edge.
    for (final String id in peopleById.keys) {
      view.addEdge(
        Node.Id('self'),
        Node.Id(id),
        paint: Paint()
          ..color = HyfaeColors.border
          ..strokeWidth = 1
          ..style = PaintingStyle.stroke,
      );
    }
    for (final NetworkGraphSelfRelay relay in graph.selfRelays) {
      view.addNode(Node.Id('selfRelay:${relay.url}'));
      view.addEdge(
        Node.Id('self'),
        Node.Id('selfRelay:${relay.url}'),
        paint: Paint()
          ..color = relay.disabled ? HyfaeColors.textMuted : HyfaeColors.borderActive
          ..strokeWidth = 1.2
          ..style = PaintingStyle.stroke,
      );
    }

    return InteractiveViewer(
      constrained: false,
      boundaryMargin: const EdgeInsets.all(80),
      minScale: 0.2,
      maxScale: 3.0,
      child: GraphView(
        graph: view,
        algorithm: _algorithm,
        paint: Paint()
          ..color = HyfaeColors.border
          ..strokeWidth = 1
          ..style = PaintingStyle.stroke,
        builder: (Node node) {
          final String id = node.key!.value as String;
          if (id == 'self') {
            return _SelfNode(label: AppLocalizations.of(context).networkMapYou);
          }
          if (id.startsWith('selfRelay:')) {
            final NetworkGraphSelfRelay relay =
                graph.selfRelays.firstWhere((NetworkGraphSelfRelay r) => 'selfRelay:${r.url}' == id);
            return _RelayNode(url: relay.url, disabled: relay.disabled, isSelf: true);
          }
          if (id.startsWith('relay:')) {
            final NetworkGraphRelay relay = relaysById[id]!;
            return _RelayNode(url: relay.url, disabled: false, isSelf: false);
          }
          final NetworkGraphPerson person = peopleById[id]!;
          return _PersonNode(person: person);
        },
      ),
    );
  }

  Color _relayEdgeColor(String kind) {
    switch (kind) {
      case 'inbox':
        return HyfaeColors.amber.withValues(alpha: 0.4);
      case 'outbox':
        return HyfaeColors.accentDim;
      default:
        return HyfaeColors.border;
    }
  }
}

/// A deterministic radial layout for the network map. graphview's
/// FruchtermanReingold starts from an unseeded Random and, with its
/// default force constants, collapses connected nodes onto each
/// other (equilibrium distance smaller than the node chips) — the
/// map re-jumbled on every open and nodes overlapped enough to steal
/// each other's taps. This layout is stable instead: self at the
/// center, people on a ring around self, each relay on an outer ring
/// at the angular mid-point of its users — so a person sits visually
/// next to the relays they advertise, a relay shared by several
/// people sits between them, and the same graph always renders the
/// same picture (the Obsidian-view property the ask named).
class _RadialLayoutAlgorithm extends Algorithm {
  _RadialLayoutAlgorithm() {
    renderer = ArrowEdgeRenderer(noArrow: true);
  }

  static const double _personRadius = 220;
  static const double _relayRadius = 420;

  @override
  Size run(Graph? graph, double shiftX, double shiftY) {
    if (graph == null || graph.nodeCount() == 0) {
      return Size.zero;
    }

    // The layout graph is edge-built (getVisibleGraphOnly), so node
    // identity comes from the node's key. Self is identified by its
    // position in the map's id scheme: 'self'.
    Node? self;
    final List<Node> people = <Node>[];
    final List<Node> relays = <Node>[];
    final List<Node> isolated = <Node>[];

    for (final Node node in graph.nodes) {
      final String id = node.key?.value.toString() ?? '';
      if (id == 'self') {
        self = node;
      } else if (id.startsWith('relay:') || id.startsWith('selfRelay:')) {
        relays.add(node);
      } else if (id.startsWith('person:')) {
        people.add(node);
      } else {
        isolated.add(node);
      }
    }

    // Self (or the first node) anchors the center; an edge-only graph
    // without a self node still lays out around something.
    final Node center = self ?? graph.nodes.first;
    center.position = Offset.zero;

    // People around the center, evenly spaced.
    for (int i = 0; i < people.length; i++) {
      final double angle = (2 * pi * i) / people.length;
      people[i].position = Offset(
        cos(angle) * _personRadius,
        sin(angle) * _personRadius,
      );
    }

    // Each relay at the angular mid-point of its users on the graph
    // edges (successors of self include people and self relays; a
    // person's successors include their relays).
    final Map<Node, List<Node>> relayUsers = <Node, List<Node>>{};
    for (final Node relay in relays) {
      relayUsers[relay] = graph.predecessorsOf(relay);
    }

    // Angular position of a person node, for the mid-point math.
    double angleOf(Node person) {
      final Offset p = person.position;
      return p == Offset.zero ? 0 : atan2(p.dy, p.dx);
    }

    for (final Node relay in relays) {
      final List<Node> users = relayUsers[relay] ?? const <Node>[];
      Offset position;
      if (users.isEmpty) {
        // No visible users: spread evenly around the outer ring.
        final int index = relays.indexOf(relay);
        final double angle = (2 * pi * index) / max(1, relays.length);
        position = Offset(
          cos(angle) * _relayRadius,
          sin(angle) * _relayRadius,
        );
      } else if (users.length == 1) {
        // Sole user: the relay sits radially behind them.
        final double angle = angleOf(users.single);
        position = Offset(
          cos(angle) * _relayRadius,
          sin(angle) * _relayRadius,
        );
        // Distinguish two relays of the same sole user: nudge the
        // angle slightly so they do not stack.
        position = Offset(
          cos(angle + relays.indexOf(relay) * 0.15) * _relayRadius,
          sin(angle + relays.indexOf(relay) * 0.15) * _relayRadius,
        );
      } else {
        // Multiple users: the mid-angle between the first and last
        // user, on the outer ring.
        final List<double> angles = users.map(angleOf).toList();
        angles.sort();
        double mid = (angles.first + angles.last) / 2;
        // Wrap-around: if the users span the negative-x axis, the
        // mean angle crosses zero — the long way round.
        if (angles.last - angles.first > pi) {
          mid += pi;
        }
        position = Offset(cos(mid) * _relayRadius, sin(mid) * _relayRadius);
      }
      relay.position = position;
    }

    // Anything else (unknown id schemes) goes on the outer ring too.
    for (int i = 0; i < isolated.length; i++) {
      final double angle =
          (2 * pi * (i + 0.5)) / max(1, isolated.length);
      isolated[i].position = Offset(
        cos(angle) * _relayRadius,
        sin(angle) * _relayRadius,
      );
    }

    // Normalize into positive space (the FruchtermanReingold run I
    // replaced also shifted coordinates; the layout above produces
    // negative coordinates around the self center — nodes the
    // RenderBox would paint outside its bounds, unreachable by pan).
    final Rect bounds = graph.calculateGraphBounds();
    final double pad = 40;
    final Offset shift = Offset(
      pad - bounds.left,
      pad - bounds.top,
    );
    for (final Node node in graph.nodes) {
      node.position = node.position + shift;
    }

    return Size(
      bounds.width + pad * 2,
      bounds.height + pad * 2,
    );
  }

  @override
  void init(Graph? graph) {}

  @override
  void setDimensions(double width, double height) {}
}

/// The self node: accent-filled, visually prominent — the "which are
/// we" answer in the map's own idiom.
class _SelfNode extends StatelessWidget {
  const _SelfNode({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
      decoration: BoxDecoration(
        color: HyfaeColors.accent,
        borderRadius: BorderRadius.circular(20),
      ),
      child: Text(
        label,
        style: const TextStyle(
          color: Colors.white,
          fontSize: 12,
          fontWeight: FontWeight.bold,
        ),
      ),
    );
  }
}

/// A person node: trust-tinted when a trust value exists (an absent
/// trust is not a zero trust — no tint for the merely-known), the
/// follow/follower badges the op reports, tap-through to the profile.
class _PersonNode extends StatelessWidget {
  const _PersonNode({required this.person});

  final NetworkGraphPerson person;

  @override
  Widget build(BuildContext context) {
    // Trust maps to accent opacity: 0.0 stays dim (known, untrusted),
    // 1.0 full accent. The blend is against the node's card color so
    // the text stays readable at every tint level.
    final Color fill = person.trustFound
        ? Color.alphaBlend(
            HyfaeColors.accent.withValues(alpha: 0.15 + 0.45 * person.trust.clamp(0, 1)),
            HyfaeColors.card,
          )
        : HyfaeColors.card;
    final Color border = person.trustFound
        ? Color.alphaBlend(
            HyfaeColors.accent.withValues(alpha: 0.3 + 0.7 * person.trust.clamp(0, 1)),
            HyfaeColors.border,
          )
        : HyfaeColors.border;

    return GestureDetector(
      onTap: () => Navigator.of(context).push(
        MaterialPageRoute<void>(
          builder: (_) => ProfileScreen(authorPubkey: person.pubkey),
        ),
      ),
      child: Container(
        constraints: const BoxConstraints(maxWidth: 120),
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
        decoration: BoxDecoration(
          color: fill,
          borderRadius: BorderRadius.circular(10),
          border: Border.all(color: border, width: person.trustFound ? 1.5 : 0.5),
        ),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            Text(
              person.label,
              textAlign: TextAlign.center,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(
                color: HyfaeColors.text,
                fontSize: 11,
                fontWeight: FontWeight.w500,
              ),
            ),
            if (person.followed || person.follower || person.friend.isNotEmpty)
              const SizedBox(height: 3),
            if (person.followed || person.follower || person.friend.isNotEmpty)
              Row(
                mainAxisSize: MainAxisSize.min,
                children: <Widget>[
                  if (person.followed)
                    const Icon(Icons.arrow_outward, size: 9, color: HyfaeColors.textDim),
                  if (person.follower)
                    const Icon(Icons.arrow_back, size: 9, color: HyfaeColors.textDim),
                  if (person.friend == 'accepted')
                    const Icon(Icons.handshake_outlined, size: 9, color: HyfaeColors.amber),
                ],
              ),
          ],
        ),
      ),
    );
  }
}

/// A relay node: visually distinct from people (rounded-square,
/// monochrome, host-only label), off-verdict rendered for self's own
/// disabled relays — a verdict the user cannot see is a verdict they
/// cannot undo.
class _RelayNode extends StatelessWidget {
  const _RelayNode({
    required this.url,
    required this.disabled,
    required this.isSelf,
  });

  final String url;
  final bool disabled;
  final bool isSelf;

  String get host {
    String h = url;
    for (final String scheme in <String>['wss://', 'ws://', 'https://', 'http://']) {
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

  @override
  Widget build(BuildContext context) {
    final Color color = disabled
        ? HyfaeColors.textMuted
        : (isSelf ? HyfaeColors.accent : HyfaeColors.textDim);
    return Container(
      constraints: const BoxConstraints(maxWidth: 140),
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
      decoration: BoxDecoration(
        color: isSelf ? HyfaeColors.accentGlow : HyfaeColors.surface,
        borderRadius: BorderRadius.circular(4),
        border: Border.all(color: color, width: disabled ? 0.5 : 1),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          Icon(
            disabled ? Icons.power_settings_new : Icons.dns_outlined,
            size: 11,
            color: color,
          ),
          const SizedBox(width: 5),
          Flexible(
            child: Text(
              host,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(color: color, fontSize: 10),
            ),
          ),
        ],
      ),
    );
  }
}
