import 'dart:async';
import 'dart:math';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:graphview/GraphView.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/participation_provider.dart';
import '../../shared/theme/app_theme.dart';
import 'network_expertise_matrix.dart';
import 'network_graph_provider.dart';
import 'network_map_filter.dart';
import 'network_map_filter_sheet.dart';
import 'profile_screen.dart';
import '../network/relay_detail_screen.dart';

/// The network map (network-map-v2 ticket 02): everyone this node knows
/// — direct follows plus anyone a trust value is held about — and the
/// relays those people advertise as inbox/outbox, plus our own relays.
/// The restore of the profile-screen graph removed in ui-rework ticket
/// 25, this time over the real `rendezvous.graph` read instead of the
/// hard-coded fake nodes the old one rendered.
///
/// The layout is the deterministic radial one documented on
/// [_RadialLayoutAlgorithm] below (self centered, people on a ring,
/// relays at their users' mid-angle) — the force-directed
/// Fruchterman-Reingold this header used to announce was replaced
/// because its unseeded Random re-jumbled the map on every open; the
/// comment just never got the memo. The Obsidian network-view
/// reference the user named survives in the chrome around it:
/// pan/zoom via InteractiveViewer, person nodes tinted by trust,
/// relay nodes shaped apart from people, self visually prominent.
/// Direct and second-hop person edges reproduce stored follow lists.
/// Person nodes name the direct relationship and, for a second hop,
/// the direct follow(s) leading to it. A rating or trust target without
/// a stored follow still appears, but only through an invisible layout
/// edge: the map never claims that knowing about someone means following
/// them or that trust is transitive.
/// The copy the error branch speaks (live-app-fixes ticket 04): a
/// TimeoutException is a handled state — "Future not completed" rendered as
/// prose is the bug the user reported — so it gets its own sentence;
/// anything else keeps the raw diagnostic detail, which is the only clue a
/// bug report can carry about an error nobody anticipated.
String networkMapErrorCopy(AppLocalizations l10n, Object error) =>
    error is TimeoutException
    ? l10n.networkMapLoadTimedOut
    : l10n.networkMapLoadFailed(error.toString());

class NetworkMapScreen extends ConsumerStatefulWidget {
  const NetworkMapScreen({super.key});

  @override
  ConsumerState<NetworkMapScreen> createState() => _NetworkMapScreenState();
}

enum _MapLayer { people, matrix }

class _NetworkMapScreenState extends ConsumerState<NetworkMapScreen> {
  /// People / Expertise: two views of the SAME filter-sliced node
  /// (ticket 09 finding 7) — the switch changes the body, never the
  /// data, so the filter keeps meaning what the reader set it to mean.
  /// The third layer (the relay atlas) retired here: its every content
  /// already lives on Network coverage — the held-relay rows with
  /// health, the peer-verdict detail screen, the tag atlas with its
  /// observed/adopted provenance — and a second surface that does
  /// nothing the first doesn't is the "weird UX doing nothing of
  /// usefulness" the owner called it. Coverage is where relays live.
  _MapLayer _layer = _MapLayer.people;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    // The filtered view, not the raw read: the sheet's axes slice the
    // loaded graph without a refetch (network-map-v2 ticket 03).
    final AsyncValue<NetworkGraph> graphAsync = ref.watch(
      filteredGraphProvider,
    );
    // One snapshot read for the whole map: the per-peer classification
    // map the node glyphs render from. Watched at the TOP of build,
    // unconditionally — riverpod 3.3.2's stricter build-phase notify
    // turned a watch that only ran inside `when(data:)` (so the watch
    // set appeared and vanished between builds, and a late-arriving
    // data branch could first-listen mid-build) into the
    // "setState() or markNeedsBuild() called during build" crash the
    // live app threw on opening this screen. Same rule the account
    // gate's build-phase note records: a stream of provider work that
    // may not run during this build must not be conditional on the
    // build's own result.
    final Map<String, ParticipationPeer> participations = {
      for (final ParticipationPeer peer
          in ref.watch(participationProvider).value?.peers ??
              const <ParticipationPeer>[])
        peer.pubkey: peer,
    };

    Widget body = graphAsync.when(
      loading: () => const Center(
        child: CircularProgressIndicator(color: HyfaeColors.accent),
      ),
      error: (Object error, StackTrace stackTrace) => ListView(
        // RefreshIndicator needs a scrollable even on the error
        // branch — pull-to-retry is the recovery path. The button
        // beside it (AsyncScreenView's affordance, the same one the
        // thread and saved screens carry) is the discoverable half:
        // a reader who never thinks to pull down still gets the
        // retry the failure owes.
        children: <Widget>[
          const SizedBox(height: 120),
          Icon(Icons.cloud_off, color: HyfaeColors.red, size: 36),
          const SizedBox(height: 12),
          Center(
            child: Text(
              networkMapErrorCopy(l10n, error),
              // Red words are a defect class (the hue clears the 3:1 a
              // graphic owes, never the 4.5 a word does — the mute
              // snack-bar comment in profile_screen.dart carries the
              // measurement). Red stays on the icon above; the
              // sentence telling the user the load FAILED is the one
              // thing on this branch that must be readable.
              style: HyfaeText.body,
              textAlign: TextAlign.center,
            ),
          ),
          const SizedBox(height: 12),
          Center(
            child: TextButton.icon(
              onPressed: () => ref.invalidate(networkGraphProvider),
              icon: const Icon(
                Icons.refresh,
                size: 18,
                color: HyfaeColors.accent,
              ),
              label: Text(
                l10n.commonRetry,
                style: const TextStyle(color: HyfaeColors.accent),
              ),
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
                Icon(
                  Icons.filter_alt_off,
                  color: HyfaeColors.textMuted,
                  size: 36,
                ),
                const SizedBox(height: 12),
                Center(
                  // A sentence the reader must read (the map is NOT
                  // broken — the own filter hid everyone) cannot wear
                  // the decoration tier: textMuted is for timestamps
                  // and routing metadata. The icon keeps it; the words
                  // wear the content tier.
                  child: Text(
                    l10n.networkMapFilteredEmpty,
                    style: HyfaeText.bodySmall,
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
                // Same tier rule as the filtered copy above: this line
                // is the only thing telling the reader how the map
                // grows, so it is content, not decoration.
                child: Text(
                  l10n.networkMapEmpty,
                  style: HyfaeText.bodySmall,
                  textAlign: TextAlign.center,
                ),
              ),
            ],
          );
        }
        // `_NetworkGraphView` gets the one participations snapshot read
        // at the top of this build (the watch-set note there).
        return _NetworkGraphView(graph: graph, participations: participations);
      },
    );

    // Pull-to-refresh only on the scrollable branches. Wrapping the
    // graph itself would pit the RefreshIndicator's vertical drag
    // against the InteractiveViewer's pan — and the pan must win on
    // a canvas whose whole point is moving around. The graph branch
    // refreshes through the AppBar-less routes anyway (reopen, or a
    // filter change repopulating the view).
    final bool graphVisible =
        graphAsync.hasValue &&
        !(graphAsync.value?.isEmpty ?? true) &&
        !graphAsync.isRefreshing;
    if (_layer == _MapLayer.matrix) {
      // The matrix is scrollable in every state (its empty/error
      // branches are ListViews by construction), so pull-to-refresh
      // wraps it safely - the graph's InteractiveViewer-drag reason
      // not to reverse does not apply here.
      body = RefreshIndicator(
        color: HyfaeColors.accent,
        onRefresh: () => ref.read(networkGraphProvider.notifier).refresh(),
        child: graphAsync.when(
          loading: () => ListView(
            children: const <Widget>[
              SizedBox(height: 120),
              Center(
                child: CircularProgressIndicator(color: HyfaeColors.accent),
              ),
            ],
          ),
          error: (Object error, StackTrace stackTrace) => ListView(
            children: <Widget>[
              const SizedBox(height: 120),
              const Icon(Icons.cloud_off, color: HyfaeColors.red, size: 36),
              const SizedBox(height: 12),
              Center(
                child: Text(
                  networkMapErrorCopy(l10n, error),
                  // Same red-words defect-class rule as the map branch:
                  // the icon carries the hue, the sentence that says the
                  // load FAILED stays on the readable tier.
                  style: HyfaeText.body,
                  textAlign: TextAlign.center,
                ),
              ),
            ],
          ),
          data: (NetworkGraph graph) =>
              NetworkExpertiseMatrix(people: graph.people),
        ),
      );
    } else if (!graphVisible) {
      body = RefreshIndicator(
        color: HyfaeColors.accent,
        onRefresh: () => ref.read(networkGraphProvider.notifier).refresh(),
        child: body,
      );
    }

    // The first-open hint (the engagement pass): the encodings nothing
    // on the canvas names, one sentence, dismissed with Got it and
    // never shown again — the legend sheet stays the deep reference.
    final bool hintSeen = ref.watch(networkMapHintSeenProvider);
    final Widget scaffoldBody = !hintSeen && _layer != _MapLayer.matrix
        ? Column(
            children: <Widget>[
              Material(
                color: HyfaeColors.card,
                child: Padding(
                  padding: const EdgeInsets.symmetric(
                    horizontal: HyfaeTokens.space3,
                    vertical: HyfaeTokens.space2,
                  ),
                  child: Row(
                    children: <Widget>[
                      Expanded(
                        child: Text(
                          l10n.networkMapHint,
                          style: HyfaeText.caption.copyWith(
                            color: HyfaeTokens.textSecondary,
                          ),
                        ),
                      ),
                      TextButton(
                        onPressed: () => ref
                            .read(networkMapHintSeenProvider.notifier)
                            .dismiss(),
                        child: Text(
                          l10n.networkMapHintDismiss,
                          style: HyfaeText.caption.copyWith(
                            color: HyfaeColors.accent,
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
              Expanded(child: body),
            ],
          )
        : body;

    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.networkMapTitle),
        bottom: PreferredSize(
          preferredSize: const Size.fromHeight(52),
          child: Padding(
            padding: const EdgeInsets.only(bottom: HyfaeTokens.space2),
            child: SegmentedButton<_MapLayer>(
              segments: <ButtonSegment<_MapLayer>>[
                ButtonSegment<_MapLayer>(
                  value: _MapLayer.people,
                  icon: const Icon(Icons.hub_outlined),
                  label: Text(l10n.networkMapViewMap),
                ),
                ButtonSegment<_MapLayer>(
                  value: _MapLayer.matrix,
                  icon: const Icon(Icons.grid_on),
                  label: Text(l10n.networkMapViewExpertise),
                ),
              ],
              selected: <_MapLayer>{_layer},
              onSelectionChanged: (Set<_MapLayer> selected) {
                setState(() => _layer = selected.first);
              },
            ),
          ),
        ),
        actions: <Widget>[
          // The legend (the action-priority pass, after the harness
          // first photographed the map): trust tints, three glyph
          // badges, three edge colours and the ghosted-off relay all
          // carry meaning nothing else on the canvas names — the
          // compass pass's rule, generalized from charts to any
          // canvas: an encoding the colour cannot explain alone gets
          // a legend.
          IconButton(
            tooltip: l10n.networkMapLegendTooltip,
            icon: const Icon(Icons.info_outline, color: HyfaeColors.textDim),
            onPressed: () => showModalBottomSheet<void>(
              context: context,
              builder: (_) => const _NetworkMapLegendSheet(),
            ),
          ),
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
      body: scaffoldBody,
    );
  }
}

/// The graph body: builds the GraphView graph from the model and lays
/// it out with the deterministic radial algorithm. A StatefulWidget
/// to own the algorithm instance across rebuilds — the graph itself
/// rebuilds from the model each time (a change in data re-runs the
/// layout, which is the honest behaviour: the map is a view of current
/// data, not a cached arrangement of stale data) — and the viewport's
/// transformation controller.
class _NetworkGraphView extends StatefulWidget {
  const _NetworkGraphView({required this.graph, required this.participations});

  final NetworkGraph graph;

  /// Per-peer participation rows (the no-fabrication contract): the
  /// glyph renders only when the ledger holds evidence for the peer.
  final Map<String, ParticipationPeer> participations;

  @override
  State<_NetworkGraphView> createState() => _NetworkGraphViewState();
}

class _NetworkGraphViewState extends State<_NetworkGraphView> {
  late final _RadialLayoutAlgorithm _algorithm;
  late final TransformationController _viewController;

  /// Whether the opening centering has run (or been given up on). After
  /// it, the transform belongs to the user's pan/zoom: a data change
  /// re-running the layout must NOT yank the viewport back to self.
  bool _openingCentered = false;
  int _centeringAttempts = 0;

  @override
  void initState() {
    super.initState();
    _algorithm = _RadialLayoutAlgorithm();
    _viewController = TransformationController();
  }

  @override
  void dispose() {
    _viewController.dispose();
    super.dispose();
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
    final Map<String, List<String>> viaByPubkey = <String, List<String>>{};
    for (final NetworkGraphFollow edge in graph.follows) {
      final NetworkGraphPerson? parent = peopleById['person:${edge.from}'];
      if (parent != null && peopleById.containsKey('person:${edge.to}')) {
        viaByPubkey.putIfAbsent(edge.to, () => <String>[]).add(parent.label);
      }
    }
    for (final List<String> parents in viaByPubkey.values) {
      parents.sort();
    }
    final Map<String, NetworkGraphRelay> relaysById =
        <String, NetworkGraphRelay>{};
    for (final NetworkGraphRelay relay in graph.relays) {
      final String id = 'relay:${relay.url}';
      relaysById[id] = relay;
      view.addNode(Node.Id(id));
      bool visibleUserEdge = false;
      for (final String user in relay.users) {
        // An edge only for a user the map shows: the op's users list can
        // name people outside the people set (they follow us; we do not
        // know them), and GraphView edges to absent nodes fabricate
        // nodes of their own.
        if (peopleById.containsKey('person:$user')) {
          visibleUserEdge = true;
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
      if (!visibleUserEdge) {
        // A relay with no visible user still belongs on the map.
        // GraphView drops an unconnected node, so the layout edge is
        // invisible — the same honest non-claim the person-without-follow
        // edge uses: presence, not a relationship.
        view.addEdge(
          Node.Id('self'),
          Node.Id(id),
          paint: Paint()
            ..color = HyfaeColors.border.withValues(alpha: 0)
            ..strokeWidth = 0
            ..style = PaintingStyle.stroke,
        );
      }
    }
    view.addNode(Node.Id('self'));
    for (final NetworkGraphFollow edge in graph.follows) {
      final String fromId = edge.from == graph.self
          ? 'self'
          : 'person:${edge.from}';
      final String toId = 'person:${edge.to}';
      if ((fromId == 'self' || peopleById.containsKey(fromId)) &&
          peopleById.containsKey(toId)) {
        view.addEdge(
          Node.Id(fromId),
          Node.Id(toId),
          paint: Paint()
            ..color = HyfaeColors.accent
            ..strokeWidth = 1.4
            ..style = PaintingStyle.stroke,
        );
      }
    }
    // graphview's radial layout includes only nodes with an edge. Persons
    // admitted solely by a rating or trust value have no follow to draw;
    // their zero-width self edge is structural layout, never a social
    // connection the map claims to know.
    for (final String id in peopleById.keys) {
      view.addEdge(
        Node.Id('self'),
        Node.Id(id),
        paint: Paint()
          ..color = HyfaeColors.border
          ..strokeWidth = 0.0
          ..style = PaintingStyle.stroke,
      );
    }
    for (final NetworkGraphSelfRelay relay in graph.selfRelays) {
      view.addNode(Node.Id('selfRelay:${relay.url}'));
      view.addEdge(
        Node.Id('self'),
        Node.Id('selfRelay:${relay.url}'),
        paint: Paint()
          ..color = relay.disabled
              ? HyfaeColors.textMuted
              : HyfaeColors.borderActive
          ..strokeWidth = 1.2
          ..style = PaintingStyle.stroke,
      );
    }

    // Center self on the first paint: with no transformation
    // controller an unconstrained InteractiveViewer opens the
    // ~900×900 canvas aligned top-LEFT, and self — the layout's
    // center, the map's "which are we" answer — sat at the viewport
    // edge while half the people and relays opened off-screen (seen
    // on the pass's own harness frame, which also clipped the only
    // amber inbox edges).
    if (!_openingCentered) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        _centerSelfOnOpen();
      });
    }

    return InteractiveViewer(
      transformationController: _viewController,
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
            return KeyedSubtree(
              key: _selfNodeKey,
              child: _SelfNode(
                label: AppLocalizations.of(context).networkMapYou,
              ),
            );
          }
          if (id.startsWith('selfRelay:')) {
            final NetworkGraphSelfRelay relay = graph.selfRelays.firstWhere(
              (NetworkGraphSelfRelay r) => 'selfRelay:${r.url}' == id,
            );
            return _RelayNode(
              url: relay.url,
              disabled: relay.disabled,
              isSelf: true,
            );
          }
          if (id.startsWith('relay:')) {
            final NetworkGraphRelay relay = relaysById[id]!;
            return _RelayNode(url: relay.url, disabled: false, isSelf: false);
          }
          final NetworkGraphPerson person = peopleById[id]!;
          final AppLocalizations l10n = AppLocalizations.of(context);
          final List<String> parents =
              viaByPubkey[person.pubkey] ?? const <String>[];
          final String relationship = person.followed
              ? l10n.networkMapFollowing
              : parents.isEmpty
              ? l10n.networkMapNotFollowed
              : l10n.networkMapFollowedVia(parents.join(', '));
          return _PersonNode(
            person: person,
            relationship: relationship,
            participation: widget.participations[person.pubkey],
          );
        },
      ),
    );
  }

  /// Centers the opening viewport on self using canvas-local coordinates.
  /// GraphView positions nodes by their top-left, so the measured half-size
  /// belongs in the translation. Retries only while the first layout is
  /// pending; after this, pan/zoom and data changes own the viewport.
  void _centerSelfOnOpen() {
    if (!mounted || _openingCentered) {
      return;
    }
    final BuildContext? selfContext = _selfNodeKey.currentContext;
    final RenderObject? selfBox = selfContext?.findRenderObject();
    final Offset? selfTopLeft = _algorithm.selfPosition;
    if (selfTopLeft == null || selfBox is! RenderBox || !selfBox.hasSize) {
      if (_centeringAttempts++ < 4) {
        WidgetsBinding.instance.addPostFrameCallback((_) {
          _centerSelfOnOpen();
        });
      } else {
        _openingCentered = true;
      }
      return;
    }
    final Size? viewport = context.size;
    if (viewport == null || viewport.isEmpty) {
      _openingCentered = true;
      return;
    }
    final Offset selfCenter =
        selfTopLeft + Offset(selfBox.size.width / 2, selfBox.size.height / 2);
    // Fit the people ring, including chip room, inside the smaller viewport
    // dimension. Relay rings remain reachable by panning.
    final double s =
        ((min(viewport.width, viewport.height) - 2 * 24) /
                (2 * (_algorithm.personRingUsed + 70)))
            .clamp(0.2, 1.0)
            .toDouble();
    _openingCentered = true;
    _viewController.value = Matrix4.identity()
      ..setEntry(0, 0, s)
      ..setEntry(1, 1, s)
      ..setEntry(0, 3, viewport.width / 2 - selfCenter.dx * s)
      ..setEntry(1, 3, viewport.height / 2 - selfCenter.dy * s);
  }

  final GlobalKey _selfNodeKey = GlobalKey();
  Color _relayEdgeColor(String kind) {
    switch (kind) {
      case 'inbox':
        // Full amber, no owned tint: the 0.4 alpha it shipped with
        // blends to ~#59451F on this canvas, 2.1:1 against the
        // background — under the 3:1 a meaningful line owes, invisible
        // at 1.2px on a phone. Full amber measures 7.1:1, which a
        // hairline holds (the same "a line may hold the hue" verdict
        // the hairline edges already rely on).
        return HyfaeColors.amber;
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

  // The people ring's BASE radius — the minimum. The actual radius
  // grows with the person count (see the run loop) so the chips keep
  // their spacing; the viewport's opening transform measures the laid
  // out canvas rather than assuming this constant.
  static const double personRingRadius = 120;
  static const double _relayRadiusBase = 420;

  /// The relay ring base for [personRingRadiusUsed]: relays sit one
  /// band beyond the people ring whatever its size.
  static double relayRadiusFor(double personRingUsed) =>
      personRingUsed + (_relayRadiusBase - personRingRadius);

  /// 120px person chips need real room: the spacing is the chip width
  /// plus a gap, measured off the node's own constraints. The ring
  /// radius grows to hold the count at this spacing.
  static const double _minPersonSpacing = 132;

  /// Self's canvas position from the most recent run, for the
  /// viewport's opening centering ([_NetworkGraphViewState] reads
  /// it in a post-frame callback after GraphView's layout pass).
  Offset? selfPosition;

  /// The person ring's radius AS USED by the most recent run — the
  /// grown value when the person count overflows the base ring. The
  /// viewport's opening scale fits this, not the constant: a
  /// constant-based scale was the "glyphs only at open" bug (the
  /// grown ring sat far off-view), and a canvas-extent-based scale
  /// over-fits on small graphs (the layout pad dominates).
  double personRingUsed = personRingRadius;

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

    // People around the center, evenly spaced on the ONE ring — the
    // ring's RADIUS grows to keep the chips apart. A multi-ring spread
    // was tried and reverted: at 120 people it put chips on rings out
    // to radius 1870 while the opening scale fits the 220 ring — the
    // map OPENED showing only the glyph band (people-on-screen
    // measured 0; the owner's "shows glyphs, pan makes it empty"). The
    // viewport is fixed-size; a fixed radius cannot hold an unbounded
    // count, so the radius is the count's function: circumference =
    // count x chip spacing, never below the base 220. The opening
    // scale then zooms OUT to fit the people ring (the centering
    // reads the measured layout, not this constant), so every person
    // is on-screen at open — the map's whole point.
    final double ringRadius = max(
      personRingRadius,
      people.length * _minPersonSpacing / (2 * pi),
    );
    personRingUsed = ringRadius;
    for (int i = 0; i < people.length; i++) {
      final double angle = (2 * pi * i) / people.length;
      people[i].position = Offset(
        cos(angle) * ringRadius,
        sin(angle) * ringRadius,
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

    // Dense relay sets do not stack on one ring: each relay keeps its
    // computed angle, but the ring index spreads colliding neighbours
    // outward. The pan/zoom viewport owns the larger canvas. The ring
    // base sits one band beyond the (possibly grown) people ring.
    // Colliding relays — same user set, same mid-angle — would paint
    // exactly on top of each other (the stacked-chip clusters the live
    // screenshot shows): every relay its users advertise lands on one
    // spot. Rank each relay among the ones sharing its angle and fan
    // the group over an arc wide enough for the glyph chip, so two
    // relays of the same person sit side by side, not stacked.
    final Map<String, int> angleRank = <String, int>{};
    final Map<String, int> angleGroupSize = <String, int>{};
    {
      final Map<String, List<int>> groups = <String, List<int>>{};
      for (int i = 0; i < relays.length; i++) {
        final List<Node> users = relayUsers[relays[i]] ?? const <Node>[];
        final List<double> angles = users.map(angleOf).toList()..sort();
        final String key = users.isEmpty
            // The empty-user branch spreads by index already; group key
            // only needs to be unique per relay there.
            ? 'empty:$i'
            : '${angles.first}:${angles.last}';
        groups.putIfAbsent(key, () => <int>[]).add(i);
      }
      for (final List<int> members in groups.values) {
        for (final int i in members) {
          angleRank[relays[i].key!.value as String] = members.indexOf(i);
          angleGroupSize[relays[i].key!.value as String] = members.length;
        }
      }
    }
    final List<double> relayRadii = _relayRadii(relays.length, ringRadius);
    for (final Node relay in relays) {
      final List<Node> users = relayUsers[relay] ?? const <Node>[];
      final int index = relays.indexOf(relay);
      final double radius = relayRadii[index % relayRadii.length];
      // The glyph chip is ~26px; at the outer ring's radius the arc a
      // chip needs is a small angle — one spacing step per rank, never
      // zero, so a group of any size stays readable.
      final int rank = angleRank[relay.key!.value as String] ?? 0;
      final int groupSize = angleGroupSize[relay.key!.value as String] ?? 1;
      final double spreadStep = 0.35;
      final double fan = (rank - (groupSize - 1) / 2) * spreadStep;
      Offset position;
      if (users.isEmpty) {
        // No visible users: spread evenly around the outer ring.
        final double angle = (2 * pi * index) / max(1, relays.length);
        position = Offset(cos(angle) * radius, sin(angle) * radius);
      } else if (users.length == 1) {
        // Sole user: the relay sits radially behind them, fanned
        // among the relays that share them.
        final double angle = angleOf(users.single) + fan;
        position = Offset(cos(angle) * radius, sin(angle) * radius);
      } else {
        // Multiple users: the mid-angle between the first and last
        // user, on the outer ring, fanned among same-angle relays.
        final List<double> angles = users.map(angleOf).toList();
        angles.sort();
        double mid = (angles.first + angles.last) / 2;
        // Wrap-around: if the users span the negative-x axis, the
        // mean angle crosses zero — the long way round.
        if (angles.last - angles.first > pi) {
          mid += pi;
        }
        final double angle = mid + fan;
        position = Offset(cos(angle) * radius, sin(angle) * radius);
      }
      relay.position = position;
    }

    // Anything else (unknown id schemes) goes on the outer rings too.
    for (int i = 0; i < isolated.length; i++) {
      final double angle = (2 * pi * (i + 0.5)) / max(1, isolated.length);
      final double radius = relayRadii[i % relayRadii.length];
      isolated[i].position = Offset(cos(angle) * radius, sin(angle) * radius);
    }

    // Normalize into positive space (the FruchtermanReingold run I
    // replaced also shifted coordinates; the layout above produces
    // negative coordinates around the self center — nodes the
    // RenderBox would paint outside its bounds, unreachable by pan).
    final Rect bounds = graph.calculateGraphBounds();
    final double pad = 40;
    final Offset shift = Offset(pad - bounds.left, pad - bounds.top);
    for (final Node node in graph.nodes) {
      node.position = node.position + shift;
    }
    // The anchor the viewport centers on at open: the layout's center
    // (self, or the first node when an edge-only graph has none),
    // after the positive-space shift.
    selfPosition = center.position;

    return Size(bounds.width + pad * 2, bounds.height + pad * 2);
  }

  @override
  void init(Graph? graph) {}

  @override
  void setDimensions(double width, double height) {}

  /// The relay ring radii for [count] relays off [personRingUsed].
  /// The first ring holds as many as its circumference can space at
  /// [_minRelaySpacing]; extra rings sit one ring pitch farther out, so
  /// colliding neighbours separate instead of overlapping.
  static List<double> _relayRadii(int count, double personRingUsed) {
    if (count <= 0) return const <double>[];
    final double base = relayRadiusFor(personRingUsed);
    final int firstRingCapacity = (2 * pi * base / _minRelaySpacing).floor();
    final int rings = count <= firstRingCapacity
        ? 1
        : ((count / firstRingCapacity).ceil());
    return <double>[
      for (int ring = 0; ring < rings; ring++) base + ring * _relayRingPitch,
    ];
  }

  static const double _minRelaySpacing = 34;
  static const double _relayRingPitch = 70;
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
        // The accent-fill rule the pass-5 sweep set on every primary
        // action: the page's darkest token on accent (bg measures
        // 6.60:1 on it), never white — white on this green sits in the
        // 2.5:1 range, worse than the borderline greys it was meant to
        // beat. The token keeps Inter + the 12px/w600 intent.
        style: HyfaeText.bodySmall.copyWith(
          color: HyfaeTokens.bg,
          fontWeight: FontWeight.w600,
        ),
      ),
    );
  }
}

/// A person node: trust-tinted when a trust value exists (an absent
/// trust is not a zero trust — no tint for the merely-known), the
/// follow/follower badges the op reports, tap-through to the profile.
class _PersonNode extends StatelessWidget {
  const _PersonNode({
    required this.person,
    required this.relationship,
    required this.participation,
  });

  final NetworkGraphPerson person;
  final String relationship;

  /// The participation classification this device has observed for this
  /// peer — passed down from the screen's one snapshot read rather than
  /// watched per node: a provider watch inside GraphView's node builder
  /// rebuilt the canvas every poll tick and starved the node subtree.
  final ParticipationPeer? participation;

  @override
  Widget build(BuildContext context) {
    // Trust maps to accent opacity: 0.0 stays dim (known, untrusted),
    // 1.0 full accent. The blend is against the node's card color so
    // the text stays readable at every tint level.
    final Color fill = person.trustFound
        ? Color.alphaBlend(
            HyfaeColors.accent.withValues(
              alpha: 0.15 + 0.45 * person.trust.clamp(0, 1),
            ),
            HyfaeColors.card,
          )
        : HyfaeColors.card;
    final Color border = person.trustFound
        ? Color.alphaBlend(
            HyfaeColors.accent.withValues(
              alpha: 0.3 + 0.7 * person.trust.clamp(0, 1),
            ),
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
          border: Border.all(
            color: border,
            width: person.trustFound ? 1.5 : 0.5,
          ),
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
            const SizedBox(height: 3),
            Text(
              relationship,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              textAlign: TextAlign.center,
              style: const TextStyle(color: HyfaeColors.textDim, fontSize: 11),
            ),
            // The participation badge (fix-continuation's Display
            // section): the seed/leech classification this device has
            // observed for this peer, one glyph beside the relationship
            // line. Absent without ledger evidence — the map never
            // fabricates a 0.
            if (participation?.classification.isNotEmpty == true)
              _ParticipationGlyph(
                classification: participation!.classification,
              ),
            if (person.follower) ...<Widget>[
              const SizedBox(height: 3),
              const Row(
                mainAxisSize: MainAxisSize.min,
                children: <Widget>[
                  Icon(Icons.arrow_back, size: 9, color: HyfaeColors.textDim),
                ],
              ),
            ],
          ],
        ),
      ),
    );
  }
}

/// A relay node: visually distinct from people (rounded-square,
/// monochrome). Thinned to a GLYPH-ONLY chip (the owner's "the network
/// map is unnecessarily chaotic" — sixty-plus relay chips with their
/// host names painted the outer ring into an unreadable wall of
/// overlapping boxes): the 11px icon on its tinted square says kind
/// (inbox amber / outbox dim / off power) and nothing else. The host
/// name is not gone — it is where it is nameable and clickable: the
/// Network coverage map's hubs and rows open the relay detail, which
/// is the surface that names relays; the People map's job is who, and
/// the glyph beside a person says "this peer announces relays" without
/// trying to read like a word.
class _RelayNode extends StatelessWidget {
  const _RelayNode({
    required this.url,
    required this.disabled,
    required this.isSelf,
  });

  final String url;
  final bool disabled;
  final bool isSelf;

  @override
  Widget build(BuildContext context) {
    final Color color = disabled
        ? HyfaeColors.textMuted
        : (isSelf ? HyfaeColors.accent : HyfaeColors.textDim);
    final String host = NetworkGraphRelay(
      url: url,
      kind: 'both',
      users: const <String>[],
    ).host;
    // graphview 1.5.1 unmounts keyed node children when Tooltip's hover
    // overlay triggers a child-only relayout. Keep the chip layout-stable:
    // semantics and long-press name it without inserting a hover overlay.
    return Semantics(
      label: host,
      button: true,
      child: GestureDetector(
        onTap: () => Navigator.of(context).push(
          MaterialPageRoute<void>(
            builder: (_) => RelayDetailScreen(relayId: url),
          ),
        ),
        onLongPress: () {
          ScaffoldMessenger.of(context)
            ..hideCurrentSnackBar()
            ..showSnackBar(SnackBar(content: Text(host)));
        },
        child: MouseRegion(
          cursor: SystemMouseCursors.click,
          child: Container(
            width: 26,
            height: 26,
            padding: const EdgeInsets.all(5),
            decoration: BoxDecoration(
              color: isSelf ? HyfaeColors.accentGlow : HyfaeColors.surface,
              borderRadius: BorderRadius.circular(4),
              border: Border.all(color: color, width: disabled ? 0.5 : 1),
            ),
            child: Icon(
              disabled ? Icons.power_settings_new : Icons.dns_outlined,
              size: 12,
              color: color,
            ),
          ),
        ),
      ),
    );
  }
}

/// The map's legend (the pass that first photographed the canvas):
/// one row per encoding the canvas uses — the trust tint ramp, the
/// direction/friend badges, the two relay edge colours, the
/// ghosted-off self relay. The swatches are built from the same
/// token math as the nodes and edges themselves, so the legend can
/// never drift from the map it explains.
class _NetworkMapLegendSheet extends StatelessWidget {
  const _NetworkMapLegendSheet();

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return SafeArea(
      child: Padding(
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(
              children: <Widget>[
                Expanded(
                  child: Text(
                    l10n.networkMapLegendTitle,
                    style: HyfaeText.title,
                  ),
                ),
                IconButton(
                  onPressed: () => Navigator.of(context).pop(),
                  icon: const Icon(
                    Icons.close,
                    size: 18,
                    color: HyfaeTokens.textSecondary,
                  ),
                ),
              ],
            ),
            const SizedBox(height: HyfaeTokens.space3),
            // Self, in its accent pill.
            _row(
              Container(
                padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
                decoration: BoxDecoration(
                  color: HyfaeColors.accent,
                  borderRadius: BorderRadius.circular(10),
                ),
                child: Text(
                  l10n.networkMapYou,
                  style: HyfaeText.caption.copyWith(color: HyfaeTokens.bg),
                ),
              ),
              l10n.networkMapLegendYouRow,
            ),
            // The trust blend at a mid value — the same 0.15+0.45·t
            // fill and 0.3+0.7·t border math _PersonNode paints.
            _row(
              Container(
                width: 36,
                height: 20,
                decoration: BoxDecoration(
                  color: Color.alphaBlend(
                    HyfaeColors.accent.withValues(alpha: 0.45),
                    HyfaeColors.card,
                  ),
                  borderRadius: BorderRadius.circular(10),
                  border: Border.all(
                    color: Color.alphaBlend(
                      HyfaeColors.accent.withValues(alpha: 0.72),
                      HyfaeColors.border,
                    ),
                    width: 1.5,
                  ),
                ),
              ),
              l10n.networkMapLegendTrustedRow,
            ),
            // Relationship words are on every person card, not solely
            // in this legend; the still-existing inbound arrow names followers.
            _row(
              Text(l10n.networkMapFollowing, style: HyfaeText.caption),
              l10n.networkMapLegendFollowRow,
            ),
            _row(
              const Icon(
                Icons.arrow_back,
                size: 13,
                color: HyfaeColors.textDim,
              ),
              l10n.networkMapLegendFollowerRow,
            ),
            _row(
              Container(width: 36, height: 2, color: HyfaeColors.accent),
              l10n.networkMapLegendFollowEdgeRow,
            ),
            // The two relay edge colours, as edge-width strokes.
            _row(
              Container(width: 36, height: 2, color: HyfaeColors.amber),
              l10n.networkMapLegendInboxRow,
            ),
            _row(
              Container(width: 36, height: 2, color: HyfaeColors.accentDim),
              l10n.networkMapLegendOutboxRow,
            ),
            // The ghosted-off self relay: the muted power glyph on its
            // thin hairline, the same "off" the map itself renders.
            _row(
              Container(
                padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 3),
                decoration: BoxDecoration(
                  color: HyfaeColors.accentGlow,
                  borderRadius: BorderRadius.circular(4),
                  border: Border.all(color: HyfaeColors.textMuted, width: 0.5),
                ),
                child: const Icon(
                  Icons.power_settings_new,
                  size: 11,
                  color: HyfaeColors.textMuted,
                ),
              ),
              l10n.networkMapLegendDisabledRow,
            ),
          ],
        ),
      ),
    );
  }

  Widget _row(Widget sample, String label) {
    return Padding(
      padding: const EdgeInsets.only(bottom: HyfaeTokens.space2),
      child: Row(
        children: <Widget>[
          SizedBox(width: 48, child: Center(child: sample)),
          const SizedBox(width: HyfaeTokens.space2),
          Expanded(child: Text(label, style: HyfaeText.bodySmall)),
        ],
      ),
    );
  }
}

/// The network map's first-open hint state (the engagement pass): the
/// encodings the canvas carries get one sentence the reader can
/// dismiss, kept in prefs so the map opens clean on every visit after.
final networkMapHintSeenProvider =
    NotifierProvider<NetworkMapHintSeenController, bool>(
      NetworkMapHintSeenController.new,
    );

class NetworkMapHintSeenController extends Notifier<bool> {
  static const String _key = 'network_map_hint_seen';

  @override
  bool build() {
    SharedPreferences.getInstance().then((SharedPreferences prefs) {
      if (!ref.mounted) return;
      state = prefs.getBool(_key) ?? false;
    });
    return false;
  }

  Future<void> dismiss() async {
    state = true;
    final SharedPreferences prefs = await SharedPreferences.getInstance();
    await prefs.setBool(_key, true);
  }
}

/// One applied tag's participation glyph on a map node: seed (up arrow,
/// accent), leech (down arrow, amber), balanced (double arrow, dim) —
/// the same classifications the diagnostics participation section
/// names, rendered as the icon plus a Semantics label so the glyph is
/// never meaning-by-color alone.
class _ParticipationGlyph extends StatelessWidget {
  const _ParticipationGlyph({required this.classification});

  final String classification;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final (IconData icon, String label) = switch (classification) {
      'seed' => (Icons.north_east, l10n.diagnosticsNetworkClassificationSeed),
      'leech' => (Icons.south_east, l10n.diagnosticsNetworkClassificationLeech),
      _ => (Icons.sync_alt, l10n.diagnosticsNetworkClassificationBalanced),
    };
    return Semantics(
      label: label,
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          Icon(icon, size: 10, color: HyfaeColors.accent),
          const SizedBox(width: 3),
          Text(
            label,
            style: HyfaeText.caption.copyWith(color: HyfaeColors.textDim),
          ),
        ],
      ),
    );
  }
}
