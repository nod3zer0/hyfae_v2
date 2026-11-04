/// The trust-breakdown sheet ("Why this score" from the author trust
/// area): the fan-in map behind one tag's trust number - which of the
/// viewer's trusted people reported about the author, how loudly the
/// viewer's trust lets each voice count, and what fused into the
/// score the post card already shows. The backend
/// (rating.trustBreakdown) answers with the fan-in decomposition of
/// the exact same fused number (own cell decayed, per-peer Discount,
/// count addition), so this map is arithmetic, never an illustration.
///
/// Two-hop honesty, stated on the surface: the math gates each
/// reporter by the viewer's ALREADY-FUSED trust in them. There is no
/// deeper chain in the engine to draw, so the map never fabricates
/// one - "how a friend's own trust formed" is behind the friend-node
/// tap (their profile), exactly as deep as the viewer's authority
/// goes (ui-ux-principles #2: copy, and math, never overclaim reach).
library;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:graphview/GraphView.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/profile.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/npub.dart' as npub;
import '../../shared/widgets/avatar_widget.dart';
import '../profile/profile_screen.dart';
import '../profile/profile_service.dart';
import 'rating_service.dart';
import 'trust_breakdown_provider.dart';

/// Opens the fan-in map for [author] across [tags] (the post's
/// per-tag trust axes, already sorted by the caller). The sheet lives
/// in the trust module because everything below the cards it serves
/// speaks subjective logic here, not as a post-card implementation
/// detail.
Future<void> showTrustBreakdownSheet(
  BuildContext context, {
  required Profile author,
  required List<String> tags,
}) {
  return showModalBottomSheet<void>(
    context: context,
    isScrollControlled: true,
    builder: (_) => TrustBreakdownSheet(author: author, tags: tags),
  );
}

class TrustBreakdownSheet extends ConsumerStatefulWidget {
  const TrustBreakdownSheet({
    super.key,
    required this.author,
    required this.tags,
  });

  final Profile author;
  final List<String> tags;

  @override
  ConsumerState<TrustBreakdownSheet> createState() =>
      _TrustBreakdownSheetState();
}

class _TrustBreakdownSheetState extends ConsumerState<TrustBreakdownSheet> {
  late String _selectedTag = widget.tags.first;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AsyncValue<TrustBreakdownTag?> data = ref.watch(
      trustBreakdownProvider((person: widget.author.pubkey, tag: _selectedTag)),
    );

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
                  child: Text(l10n.trustBreakdownTitle, style: HyfaeText.title),
                ),
                IconButton(
                  tooltip: l10n.trustBreakdownLegendTooltip,
                  onPressed: () => showModalBottomSheet<void>(
                    context: context,
                    isScrollControlled: true,
                    builder: (_) => const _TrustBreakdownLegendSheet(),
                  ),
                  icon: const Icon(
                    Icons.info_outline,
                    size: 18,
                    color: HyfaeTokens.textSecondary,
                  ),
                ),
              ],
            ),
            const SizedBox(height: HyfaeTokens.space2),
            // The axis chooser: every tag this post's author is trusted
            // under, one tap apart - the number the chips sit next to
            // on the card is exactly the number this sheet decomposes.
            Wrap(
              spacing: HyfaeTokens.space2,
              runSpacing: HyfaeTokens.space2,
              children: <Widget>[
                for (final String tag in widget.tags)
                  ChoiceChip(
                    label: Text('#$tag'),
                    selected: tag == _selectedTag,
                    onSelected: (_) => setState(() => _selectedTag = tag),
                  ),
              ],
            ),
            const SizedBox(height: HyfaeTokens.space3),
            data.when(
              loading: () => const SizedBox(
                height: _mapHeight,
                child: Center(child: CircularProgressIndicator()),
              ),
              error: (_, _) => _BreakdownError(
                label: l10n.trustBreakdownError,
                retryLabel: l10n.commonRetry,
                onRetry: () => ref.invalidate(
                  trustBreakdownProvider((
                    person: widget.author.pubkey,
                    tag: _selectedTag,
                  )),
                ),
              ),
              data: (TrustBreakdownTag? tagData) {
                if (tagData == null) {
                  return Text(
                    l10n.trustBreakdownNoEvidence(
                      _selectedTag,
                      _authorLabel(widget.author),
                    ),
                    style: HyfaeText.bodySmall,
                  );
                }
                return Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    _BreakdownSentence(
                      author: widget.author,
                      tag: _selectedTag,
                      data: tagData,
                    ),
                    const SizedBox(height: HyfaeTokens.space3),
                    SizedBox(
                      height: _mapHeight,
                      child: _FanInGraph(author: widget.author, data: tagData),
                    ),
                    const SizedBox(height: HyfaeTokens.space2),
                    Text(
                      l10n.trustBreakdownHowItWorks,
                      style: HyfaeText.caption.copyWith(
                        color: HyfaeTokens.textSecondary,
                      ),
                    ),
                  ],
                );
              },
            ),
          ],
        ),
      ),
    );
  }

  static const double _mapHeight = 300;

  static String _authorLabel(Profile author) =>
      author.nickname ?? npub.shortPubkey(author.pubkey);
}

/// The one sentence the data cannot speak for itself: who carries
/// this score. Own-only, peers-only, and the open absent case are all
/// copies, not badges - the number alone would invite exactly the
/// "your friends said X" fabrication the two-hop limit forbids.
class _BreakdownSentence extends StatelessWidget {
  const _BreakdownSentence({
    required this.author,
    required this.tag,
    required this.data,
  });

  final Profile author;
  final String tag;
  final TrustBreakdownTag data;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String authorLabel = _TrustBreakdownSheetState._authorLabel(author);
    if (data.ownMass > 0 && data.peers.isEmpty) {
      return Text(
        l10n.trustBreakdownOwnOnly(tag, authorLabel),
        style: HyfaeText.bodySmall,
      );
    }
    if (data.ownMass == 0) {
      return Text(
        l10n.trustBreakdownPeersOnly(tag, authorLabel),
        style: HyfaeText.bodySmall,
      );
    }
    // Both halves speak - the map picture carries it; the score badge
    // gets the uncertainty WORD, never a color alone. The sentence
    // prints the /5 figure the card chip shows first, then the raw
    // cell as the bridge between the two scales (ticket 09 finding 5).
    final String score5 = (data.fusedP * 5).toStringAsFixed(1);
    final String raw = data.fusedP.toStringAsFixed(2);
    return Text(
      data.fusedU >= 0.5
          ? l10n.trustBreakdownBothUncertain(tag, score5, raw)
          : l10n.trustBreakdownBothCertain(tag, score5, raw),
      style: HyfaeText.bodySmall,
    );
  }
}

class _BreakdownError extends StatelessWidget {
  const _BreakdownError({
    required this.label,
    required this.retryLabel,
    required this.onRetry,
  });

  final String label;
  final String retryLabel;
  final VoidCallback onRetry;

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      height: 120,
      child: Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            const Icon(
              Icons.cloud_off_outlined,
              color: HyfaeTokens.textSecondary,
              size: 20,
            ),
            const SizedBox(height: HyfaeTokens.space2),
            Text(label, style: HyfaeText.bodySmall),
            TextButton(onPressed: onRetry, child: Text(retryLabel)),
          ],
        ),
      ),
    );
  }
}

/// The verdict a peer leg reported, on the /5 scale the card chips
/// read: the opinion of its reported evidence row,
/// P = (R + 1) / (R + W + 2) - the same fusion the author node fuses.
String _reportedScore5(TrustBreakdownPeer peer) {
  final double reportedMass = peer.reportedR + peer.reportedW;
  final double p = (peer.reportedR + 1) / (reportedMass + 2);
  return (p * 5).toStringAsFixed(1);
}

/// How much of this leg's reported mass the projection counted, as a
/// localized percent - nothing rendered when the leg reported NOTHING
/// (a zero share of a number that never existed would be a lie).
Widget _countedShareCaption(AppLocalizations l10n, TrustBreakdownPeer peer) {
  final double reportedMass = peer.reportedR + peer.reportedW;
  if (reportedMass <= 0) return const SizedBox.shrink();
  final int percent = (peer.discountedMass / reportedMass * 100).round();
  return Text(
    l10n.trustBreakdownPeerShare('$percent%'),
    textAlign: TextAlign.center,
    style: HyfaeText.caption.copyWith(color: HyfaeTokens.textSecondary),
  );
}

/// Edge paint constants shared by the graph and its legend - one
/// definition, so the legend can never drift from the canvas it
/// explains (the legend rule, generalized). Meaning rides at
/// full-strength strokes, never on tint: a 2.1:1 hairline taught that
/// on the network map and this canvas does not re-learn it.
double _trustEdgeWidth(double trustP) => 1.5 + 4.0 * trustP.clamp(0.0, 1.0);

Color get _trustEdgeColor => HyfaeColors.amber;

double _contributionEdgeWidth(double share) =>
    1.2 + 5.8 * share.clamp(0.0, 1.0);

/// Support versus distrust: the discounted row's sign. A zero-mass
/// row (the viewer's trust nearly muted this voice) draws the muted
/// hairline - the map must show it rather than hide the peer, because
/// "spoke and was not heard" is part of the explanation.
Color _contributionEdgeColor(TrustBreakdownPeer peer) {
  if (peer.discountedMass <= 0) return HyfaeTokens.textSecondary;
  return peer.discountedR >= peer.discountedW
      ? HyfaeColors.accent
      : HyfaeColors.red;
}

/// The fan-in canvas: [you] - a column of reporters - [author]. one
/// deterministic layout (graphview precedent: the network map's
/// radial algorithm rather than a hand painter), full-strength edge
/// strokes whose width is the weight they carry.
class _FanInGraph extends ConsumerStatefulWidget {
  const _FanInGraph({required this.author, required this.data});

  final Profile author;
  final TrustBreakdownTag data;

  @override
  ConsumerState<_FanInGraph> createState() => _FanInGraphState();
}

class _FanInGraphState extends ConsumerState<_FanInGraph> {
  late final _FanInLayoutAlgorithm _algorithm;
  late final TransformationController _controller;
  bool _fitAttempted = false;
  Size? _fittedViewport;

  // Fixed node extents, not fitted-to-content ones. graphview's render
  // box only builds/reuses node children on full-recalculation layout
  // passes; a plain layout pass (e.g. one a RESIZING child bubbles up)
  // unmounts every node. Tight-sized wrappers are relayout boundaries,
  // so no size drift inside a node (a name resolving to its profile
  // form, an avatar image arriving) can ever trigger that wipe - and
  // the layout algorithm gets deterministic extents to space against.
  static const Size _youNodeExtent = Size(104, 44);
  // The peer node grew its input captions (ticket 09: trust, reported
  // verdict, counted share) - the fixed extent covers them with slack
  // for a two-line wrap, because the graphview wipe rule above makes
  // ANY overflow a relayout nobody wants.
  // Taller than plain name+avatar since ticket 09: every reporter
  // node carries its two input captions (trust / reported / counted),
  // and the tight fixed extent must cover the caption row's wrapped
  // second line or the column overflows its relayout boundary.
  static const Size _peerNodeExtent = Size(148, 172);
  static const Size _authorNodeExtent = Size(148, 122);

  @override
  void initState() {
    super.initState();
    _algorithm = _FanInLayoutAlgorithm();
    _controller = TransformationController();
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final TrustBreakdownTag data = widget.data;
    final Graph graph = Graph()..isTree = false;
    final Node authorNode = Node.Id('author');
    final Node youNode = Node.Id('you');
    graph.addNode(youNode);
    graph.addNode(authorNode);

    // Normalization: the widest voice defines the scale so several
    // muted rows do not all collapse onto the floor.
    double maxMass = data.ownMass;
    for (final TrustBreakdownPeer peer in data.peers) {
      if (peer.discountedMass > maxMass) maxMass = peer.discountedMass;
    }
    double shareOf(double mass) =>
        maxMass > 0 ? (mass / maxMass).clamp(0.0, 1.0) : 0;

    if (data.ownMass > 0) {
      graph.addEdge(
        youNode,
        authorNode,
        paint: Paint()
          ..color = HyfaeColors.accentDim
          ..strokeWidth = _contributionEdgeWidth(shareOf(data.ownMass))
          ..style = PaintingStyle.stroke,
      );
    }
    final Map<String, TrustBreakdownPeer> peersById =
        <String, TrustBreakdownPeer>{};
    for (final TrustBreakdownPeer peer in data.peers) {
      final Node peerNode = Node.Id('peer:${peer.pubkey}');
      peersById[peerNode.key!.value as String] = peer;
      graph.addNode(peerNode);
      graph.addEdge(
        youNode,
        peerNode,
        paint: Paint()
          ..color = _trustEdgeColor
          ..strokeWidth = _trustEdgeWidth(peer.trustP)
          ..style = PaintingStyle.stroke,
      );
      graph.addEdge(
        peerNode,
        authorNode,
        paint: Paint()
          ..color = _contributionEdgeColor(peer)
          ..strokeWidth = _contributionEdgeWidth(shareOf(peer.discountedMass))
          ..style = PaintingStyle.stroke,
      );
    }

    return LayoutBuilder(
      builder: (BuildContext context, BoxConstraints constraints) {
        // Fit on open, and REFIT when the viewport itself changes: the
        // first-fit transform belongs to the size it was computed for,
        // so a window resize left in place clips the author column
        // (the sheet's own narrow-width shot caught exactly that).
        // Between resizes the transform stays the user's pan/zoom.
        final Size viewportNow = Size(
          constraints.maxWidth,
          constraints.maxHeight,
        );
        if (_fittedViewport == null ||
            (viewportNow.width - _fittedViewport!.width).abs() > 1 ||
            (viewportNow.height - _fittedViewport!.height).abs() > 1) {
          _fitAttempted = false;
          WidgetsBinding.instance.addPostFrameCallback((_) => _fitOnOpen());
        }

        return ClipRect(
          child: InteractiveViewer(
            transformationController: _controller,
            constrained: false,
            boundaryMargin: const EdgeInsets.all(64),
            minScale: 0.2,
            maxScale: 2.5,
            child: GraphView(
              graph: graph,
              algorithm: _algorithm,
              paint: Paint()
                ..color = HyfaeColors.borderActive
                ..strokeWidth = 1
                ..style = PaintingStyle.stroke,
              builder: (Node node) {
                final String id = node.key!.value as String;
                if (id == 'you') {
                  return SizedBox(
                    width: _youNodeExtent.width,
                    height: _youNodeExtent.height,
                    child: Center(
                      child: _YouNode(
                        label: AppLocalizations.of(context).networkMapYou,
                      ),
                    ),
                  );
                }
                if (id == 'author') {
                  return SizedBox(
                    width: _authorNodeExtent.width,
                    height: _authorNodeExtent.height,
                    child: Center(
                      child: _AuthorNode(author: widget.author, data: data),
                    ),
                  );
                }
                final TrustBreakdownPeer peer = peersById[id]!;
                return SizedBox(
                  width: _peerNodeExtent.width,
                  height: _peerNodeExtent.height,
                  child: Center(child: _PeerNode(peer: peer)),
                );
              },
            ),
          ),
        );
      },
    );
  }

  /// Fit the whole three-column canvas into the viewport once: the
  /// open position is designed (the network map's rule) - a fan-in
  /// map that opens on one column is a canvas nobody reads. After the
  /// first fit the transform belongs to the user's pan/zoom.
  void _fitOnOpen() {
    if (!mounted || _fitAttempted) return;
    final Size? content = _algorithm.contentSize;
    final Size? viewport = context.size;
    if (content == null ||
        content == Size.zero ||
        viewport == null ||
        viewport.isEmpty) {
      WidgetsBinding.instance.addPostFrameCallback((_) => _fitOnOpen());
      return;
    }
    _fitAttempted = true;
    _fittedViewport = viewport;
    const double margin = 24;
    final double s = (viewport.width - 2 * margin) / content.width;
    final double s2 = (viewport.height - 2 * margin) / content.height;
    final double scale = (s < s2 ? s : s2).clamp(0.2, 1.0);
    _controller.value = Matrix4.identity()
      ..setEntry(0, 0, scale)
      ..setEntry(1, 1, scale)
      ..setEntry(0, 3, (viewport.width - content.width * scale) / 2)
      ..setEntry(1, 3, (viewport.height - content.height * scale) / 2);
  }
}

/// The three-column fan-in layout: you at left, one row per reporter
/// in the middle column (row order is the engine's - heaviest voice
/// first, like the rows behind the map), the author at right center.
/// Deterministic in graphview terms: no Random, so the same data
/// opens the same picture every time.
class _FanInLayoutAlgorithm extends Algorithm {
  _FanInLayoutAlgorithm() {
    renderer = ArrowEdgeRenderer(noArrow: true);
  }

  // The three columns at 200px: the map is fit-to-viewport on open, and
  // a 600+px canvas on a phone fit-scales every label below legibility
  // (the first 390dp shot read ~5px type). 200 keeps the fan readable as
  // opened while the three voices still separate cleanly.
  static const double _columnSpacing = 200;
  static const double _peerSpacing = 128;

  Size? contentSize;

  @override
  Size run(Graph? graph, double shiftX, double shiftY) {
    if (graph == null || graph.nodeCount() == 0) return Size.zero;

    Node? you;
    Node? author;
    final List<Node> peers = <Node>[];
    for (final Node node in graph.nodes) {
      final String id = node.key?.value.toString() ?? '';
      if (id == 'you') {
        you = node;
      } else if (id == 'author') {
        author = node;
      } else {
        peers.add(node);
      }
    }

    final double midY = peers.isEmpty
        ? 0
        : (peers.length - 1) * _peerSpacing / 2;
    you?.position = Offset(0, midY);
    author?.position = Offset(2 * _columnSpacing, midY);
    for (int i = 0; i < peers.length; i++) {
      peers[i].position = Offset(_columnSpacing, i * _peerSpacing);
    }

    // Break the self→author line's exact horizontal overlap with the
    // peer column when both paths exist: same offset the network map
    // gives stacked relays, so the direct voice and the peer rows do
    // not draw on top of one another.
    if (peers.isNotEmpty && you != null && author != null) {
      final double nudge = _peerSpacing * 0.22;
      you.position = Offset(0, midY - nudge);
      author.position = Offset(2 * _columnSpacing, midY - nudge);
    }

    final Rect bounds = graph.calculateGraphBounds();
    const double pad = 36;
    final Offset shift = Offset(pad - bounds.left, pad - bounds.top);
    for (final Node node in graph.nodes) {
      node.position = node.position + shift;
    }
    contentSize = Size(bounds.width + pad * 2, bounds.height + pad * 2);
    return contentSize!;
  }

  @override
  void init(Graph? graph) {}

  @override
  void setDimensions(double width, double height) {}
}

class _YouNode extends StatelessWidget {
  const _YouNode({required this.label});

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
        // The accent-fill pairing is the app's bg ink (6.60:1),
        // never white - the same rule the map's self node carries.
        style: HyfaeText.bodySmall.copyWith(
          color: HyfaeTokens.bg,
          fontWeight: FontWeight.w600,
        ),
      ),
    );
  }
}

/// A reporter node: the person's profile face (one avatar component,
/// tap-through to their profile - the map's honest answer to "but
/// WHY do I trust them"), their name when this device knows one, and
/// the friend badge the op marks them with.
class _PeerNode extends ConsumerWidget {
  const _PeerNode({required this.peer});

  final TrustBreakdownPeer peer;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return FutureBuilder<({String name, String avatarUrl})>(
      future: ProfileService.get(
        engine: ref.watch(engineProvider),
        pubkey: peer.pubkey,
      ),
      builder:
          (
            BuildContext context,
            AsyncSnapshot<({String name, String avatarUrl})> snap,
          ) {
            final String name = (snap.hasData && snap.data!.name.isNotEmpty)
                ? snap.data!.name
                : npub.shortPubkey(peer.pubkey);
            // profile.get answers absence with '' - and AvatarWidget
            // reads any non-null string as an image URL, so '' must be
            // flattened to null here or it issues a network fetch for
            // nothing.
            final String? avatarUrl = (snap.data?.avatarUrl ?? '').isNotEmpty
                ? snap.data!.avatarUrl
                : null;
            return Semantics(
              button: true,
              label: name,
              child: GestureDetector(
                onTap: () => Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    builder: (_) => ProfileScreen(authorPubkey: peer.pubkey),
                  ),
                ),
                child: Container(
                  constraints: const BoxConstraints(maxWidth: 132),
                  padding: const EdgeInsets.symmetric(
                    horizontal: 10,
                    vertical: 8,
                  ),
                  decoration: BoxDecoration(
                    color: HyfaeColors.card,
                    borderRadius: BorderRadius.circular(10),
                    border: Border.all(color: HyfaeColors.border, width: 0.5),
                  ),
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    children: <Widget>[
                      AvatarWidget(url: avatarUrl, radius: 16, name: name),
                      const SizedBox(height: 4),
                      Text(
                        name,
                        textAlign: TextAlign.center,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: HyfaeText.label,
                      ),
                      if (peer.friend) ...<Widget>[
                        const SizedBox(height: 3),
                        Icon(
                          Icons.handshake_outlined,
                          size: 13,
                          color: HyfaeColors.amber,
                          semanticLabel: l10n.networkMapLegendFriendRow,
                        ),
                      ],
                      // The leg's INPUT numbers (ticket 09 finding 6):
                      // the trust your end of the edge carries, the
                      // verdict the peer reported, and how much of it
                      // the projection counted. Words and figures, all
                      // on the /5 scale the card chip reads.
                      const SizedBox(height: 3),
                      Text(
                        l10n.trustBreakdownPeerRow(
                          (peer.trustP * 5).toStringAsFixed(1),
                          _reportedScore5(peer),
                        ),
                        textAlign: TextAlign.center,
                        style: HyfaeText.caption.copyWith(
                          color: HyfaeTokens.textSecondary,
                        ),
                      ),
                      _countedShareCaption(l10n, peer),
                    ],
                  ),
                ),
              ),
            );
          },
    );
  }
}

/// The author node: their profile face plus the score the fan-in
/// produced - the very number the card shows - with the uncertainty
/// carried as a WORD when the pot is still thin (never by color).
class _AuthorNode extends StatelessWidget {
  const _AuthorNode({required this.author, required this.data});

  final Profile author;
  final TrustBreakdownTag data;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String name = _TrustBreakdownSheetState._authorLabel(author);
    return Semantics(
      button: true,
      label: name,
      child: GestureDetector(
        onTap: () => Navigator.of(context).push(
          MaterialPageRoute<void>(
            builder: (_) => ProfileScreen(authorPubkey: author.pubkey),
          ),
        ),
        child: Container(
          constraints: const BoxConstraints(maxWidth: 148),
          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
          decoration: BoxDecoration(
            color: HyfaeColors.card,
            borderRadius: BorderRadius.circular(10),
            border: Border.all(color: HyfaeColors.accent, width: 1.2),
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: <Widget>[
              AvatarWidget(url: author.avatarUrl, radius: 18, name: name),
              const SizedBox(height: 4),
              Text(
                name,
                textAlign: TextAlign.center,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: HyfaeText.label,
              ),
              const SizedBox(height: 4),
              // The /5 figure - the same scale every card chip reads,
              // so the map's answer matches the number that opened it
              // (ticket 09 finding 5).
              Text(
                '${(data.fusedP * 5).toStringAsFixed(1)} / 5',
                style: HyfaeText.title.copyWith(color: HyfaeColors.accent),
              ),
              if (data.fusedU >= 0.5)
                Text(
                  l10n.trustBreakdownUncertain,
                  style: HyfaeText.label.copyWith(
                    color: HyfaeTokens.textSecondary,
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }
}

/// The map's legend: one row per encoding the canvas uses, swatches
/// built from the SAME edge helpers the graph drew with - the legend
/// cannot drift from the map it reads.
class _TrustBreakdownLegendSheet extends StatelessWidget {
  const _TrustBreakdownLegendSheet();

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);

    Widget edge(Color color, double width) {
      return SizedBox(
        width: 36,
        height: 24,
        child: Center(
          child: Container(width: 36, height: width, color: color),
        ),
      );
    }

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
                    l10n.trustBreakdownLegendTitle,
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
              l10n.trustBreakdownLegendYouRow,
            ),
            _row(
              edge(_trustEdgeColor, _trustEdgeWidth(0.6)),
              l10n.trustBreakdownLegendTrustEdgeRow,
            ),
            _row(
              edge(HyfaeColors.accent, _contributionEdgeWidth(0.6)),
              l10n.trustBreakdownLegendSupportRow,
            ),
            _row(
              edge(HyfaeColors.red, _contributionEdgeWidth(0.6)),
              l10n.trustBreakdownLegendDistrustRow,
            ),
            _row(
              edge(HyfaeTokens.textSecondary, _contributionEdgeWidth(0.0)),
              l10n.trustBreakdownLegendMutedRow,
            ),
            _row(
              edge(HyfaeColors.accentDim, _contributionEdgeWidth(0.6)),
              l10n.trustBreakdownLegendOwnRow,
            ),
            _row(
              Icon(
                Icons.handshake_outlined,
                size: 13,
                color: HyfaeColors.amber,
              ),
              l10n.networkMapLegendFriendRow,
            ),
            // The counting rule the node captions read from - one
            // sentence, no swatch needed (ticket 09 finding 6).
            Padding(
              padding: const EdgeInsets.only(top: HyfaeTokens.space2),
              child: Text(
                l10n.trustBreakdownLegendFormula,
                style: HyfaeText.caption.copyWith(
                  color: HyfaeTokens.textSecondary,
                ),
              ),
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
