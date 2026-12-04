import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/relay_map_provider.dart';
import '../../shared/providers/tag_counts_provider.dart';
import '../../shared/theme/app_theme.dart';

/// Network-pooling ticket 06: the interactive relay map — this node's
/// local knowledge of the Nostr network, rendered as a graph of relays
/// (state by token color AND size: two signals, never color alone), a tag
/// filter rail, and a relay detail sheet whose verdict copy is
/// scope-honest (a peer verdict is a peer's observation, never a global
/// claim). The header says what the surface is: what this node knows.
///
/// Doctrine: tokens only (no raw colors, no fontSize literals), Semantics
/// labels on the canvas, a list view alongside the canvas so the same
/// data is readable without interpreting geometry, ARB-localized copy.
///
/// The relay atlas body, extractable so the people network map can host
/// it as a second layer (the merged network-map surface).
class RelayMapView extends ConsumerStatefulWidget {
  const RelayMapView({super.key});

  @override
  ConsumerState<RelayMapView> createState() => _RelayMapBodyState();
}

class _RelayMapBodyState extends ConsumerState<RelayMapView> {
  String? _selectedTag;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final mapAsync = ref.watch(relayMapProvider);

    return mapAsync.when(
      loading: () => const Center(child: CircularProgressIndicator()),
      error: (e, _) => _MapError(message: '$e'),
      data: (map) {
        // The map is for live routing, not an inventory of every host
        // the node once heard about. Unconnected relays froze dense
        // maps and answered no reader question, so they never render.
        final connectedRelays = map.relays
            .where((RelayMapRelay relay) => relay.connected)
            .toList(growable: false);
        if (connectedRelays.isEmpty) {
          return Center(
            child: Padding(
              padding: const EdgeInsets.all(24),
              child: Text(
                l10n.relayMapEmpty,
                style: HyfaeText.body,
                textAlign: TextAlign.center,
              ),
            ),
          );
        }
        final relays = _relaysForSelectedTag(map, connectedRelays);
        // Every held, non-blocked census tag joins the relay atlas's
        // own rows: a tag the node holds activity for is in the rail
        // even when no relay has been tied to it yet.
        final List<String> tagChips = relayMapTagChips(
          map,
          ref.watch(tagCountsProvider('')).value ?? const <TagCountView>[],
        );
        // Self-sufficient surface: the body is pushed as its own route
        // and hosted inside other screens, so it carries its own
        // Scaffold — the tag chips' FilterChips need a Material
        // ancestor, and a bare Column under a host without one throws
        // (the harness caught this when the wrapper screen went away).
        // Self-sufficient surface: the body is pushed as its own route
        // AND hosted inside the merged network map's Scaffold, so it
        // carries its own Material (the tag chips' FilterChips need a
        // Material ancestor; a bare Column under a host without one
        // throws — the harness caught this when the wrapper screen went
        // away). Not a nested Scaffold: the host's app bar stays in
        // charge when embedded.
        return Material(
          color: HyfaeTokens.bg,
          child: Column(
            children: <Widget>[
              Padding(
                padding: const EdgeInsets.fromLTRB(12, 8, 12, 4),
                child: Row(
                  children: <Widget>[
                    Expanded(
                      child: Text(
                        l10n.relayMapScopeNote,
                        style: HyfaeText.bodySmall.copyWith(
                          color: HyfaeColors.textMuted,
                        ),
                      ),
                    ),
                  ],
                ),
              ),
              if (tagChips.isNotEmpty)
                SizedBox(
                  height: 40,
                  child: ListView(
                    scrollDirection: Axis.horizontal,
                    children: <Widget>[
                      _TagChip(
                        label: l10n.relayMapAllTags,
                        selected: _selectedTag == null,
                        onTap: () => setState(() => _selectedTag = null),
                      ),
                      for (final String tag in tagChips)
                        _TagChip(
                          label: '#$tag',
                          selected: _selectedTag == tag,
                          onTap: () => setState(() => _selectedTag = tag),
                        ),
                    ],
                  ),
                ),
              Expanded(
                child: _RelayGraph(
                  map: map,
                  relays: relays,
                  onTap: (relay) => _showRelaySheet(context, relay),
                ),
              ),
              // The accessible flat read: the same relays as 48dp tiles,
              // so the data never requires interpreting geometry.
              SizedBox(
                height: 92,
                child: ListView.builder(
                  scrollDirection: Axis.horizontal,
                  padding: const EdgeInsets.all(8),
                  itemCount: relays.length,
                  itemBuilder: (context, i) => _RelayTile(
                    relay: relays[i],
                    onTap: () => _showRelaySheet(context, relays[i]),
                  ),
                ),
              ),
            ],
          ),
        );
      },
    );
  }

  List<RelayMapRelay> _relaysForSelectedTag(
    RelayMapModel map,
    List<RelayMapRelay> connected,
  ) {
    if (_selectedTag == null) {
      return connected;
    }
    final tagRow = map.tags
        .where((t) => t.tag == _selectedTag)
        .expand((t) => t.sources)
        .map((s) => s.relay)
        .toSet();
    return connected.where((r) => tagRow.contains(r.id)).toList();
  }

  void _showRelaySheet(BuildContext context, RelayMapRelay relay) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      constraints: BoxConstraints(
        maxHeight: MediaQuery.of(context).size.height * 0.8,
      ),
      builder: (context) => _RelayDetailSheet(relay: relay, l10n: l10n),
    );
  }
}

/// The graph canvas: this node's own position fixed left, relays on a
/// deterministic ring (sorted by ID — the same fixture always paints the
/// same picture, so the screenshot artifact is reviewable run over run).
/// Node state carries by color AND size: alive accent full, congested
/// amber small, wiped/dead red, unknown muted. Connected relays get a
/// solid accent edge from self.
class _RelayGraph extends StatelessWidget {
  const _RelayGraph({
    required this.map,
    required this.relays,
    required this.onTap,
  });

  final RelayMapModel map;
  final List<RelayMapRelay> relays;
  final void Function(RelayMapRelay) onTap;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Semantics(
      label: l10n.relayMapCanvasLabel(relays.length),
      child: LayoutBuilder(
        builder: (context, constraints) {
          final positions = _layout(relays, constraints.biggest);
          return GestureDetector(
            onTapUp: (details) {
              // Generous tap radius (28 logical px) so a map node is at
              // least as tappable as a list tile's icon target.
              double? best;
              RelayMapRelay? hit;
              for (final entry in positions.entries) {
                final d = (entry.value - details.localPosition).distance;
                if (d <= 28 && (best == null || d < best)) {
                  best = d;
                  hit = entry.key;
                }
              }
              if (hit != null) {
                onTap(hit);
              }
            },
            child: CustomPaint(
              painter: _MapPainter(
                positions: positions,
                connected: relays
                    .where((r) => r.connected)
                    .map((r) => r.id)
                    .toSet(),
              ),
              size: Size.infinite,
            ),
          );
        },
      ),
    );
  }

  /// Deterministic radial layout: relays sorted by ID on a ring centered
  /// in the canvas; self sits left of center. A dense set spreads over
  /// additional concentric rings instead of stacking one ring: the
  /// count of rings is the smallest that keeps at least
  /// [_minRingSpacing] of arc between neighbours, so every relay keeps
  /// an identifiable place without growing past the viewport.
  Map<RelayMapRelay, Offset> _layout(List<RelayMapRelay> relays, Size size) {
    final sorted = List<RelayMapRelay>.from(relays)
      ..sort((a, b) => a.id.compareTo(b.id));
    final center = Offset(size.width / 2, size.height / 2);
    final double minSide = math.min(size.width, size.height);
    final double baseRadius = minSide * 0.32;
    final double maxRadius = minSide / 2 - 12;
    final List<double> radii = _ringRadii(
      count: sorted.length,
      baseRadius: baseRadius,
      maxRadius: maxRadius,
    );
    final positions = <RelayMapRelay, Offset>{};
    int placed = 0;
    for (var ring = 0; ring < radii.length; ring++) {
      final int remaining = sorted.length - placed;
      final int ringsLeft = radii.length - ring;
      // Greedy fill keeps the outer rings from taking relays the inner
      // rings could hold; the last ring takes the remainder.
      final int onRing = ring == radii.length - 1
          ? remaining
          : math.min(remaining, (sorted.length / ringsLeft).ceil());
      if (onRing <= 0) continue;
      for (var i = 0; i < onRing; i++) {
        final angle = (2 * math.pi * i) / onRing - math.pi / 2;
        positions[sorted[placed + i]] = Offset(
          center.dx + radii[ring] * math.cos(angle),
          center.dy + radii[ring] * math.sin(angle),
        );
      }
      placed += onRing;
    }
    return positions;
  }

  /// The ring radii for [count] relays. One ring while it can hold them
  /// all at [_minRingSpacing]; otherwise evenly rising radii up to
  /// [maxRadius], the smallest ring set whose summed arc capacity can
  /// hold the count.
  List<double> _ringRadii({
    required int count,
    required double baseRadius,
    required double maxRadius,
  }) {
    if (count <= 1) return <double>[baseRadius];
    final int oneRingCapacity = (2 * math.pi * baseRadius / _minRingSpacing)
        .floor();
    if (count <= oneRingCapacity) return <double>[baseRadius];
    final double spacing = maxRadius > baseRadius ? maxRadius - baseRadius : 0;
    for (int rings = 2; rings <= 24; rings++) {
      double capacity = 0;
      for (int ring = 0; ring < rings; ring++) {
        final double radius = baseRadius + spacing * (ring + 1) / rings;
        capacity += (2 * math.pi * radius / _minRingSpacing).floor();
      }
      if (capacity >= count) {
        return <double>[
          for (int ring = 0; ring < rings; ring++)
            baseRadius + spacing * (ring + 1) / rings,
        ];
      }
    }
    return <double>[maxRadius];
  }

  static const double _minRingSpacing = 34;
}

class _MapPainter extends CustomPainter {
  _MapPainter({required this.positions, required this.connected});

  final Map<RelayMapRelay, Offset> positions;
  final Set<String> connected;

  @override
  void paint(Canvas canvas, Size size) {
    final selfCenter = Offset(size.width * 0.18, size.height / 2);

    // Edges from self to every connected relay: solid accent.
    final edge = Paint()
      ..color = HyfaeColors.accent
      ..strokeWidth = 1.5;
    positions.forEach((relay, offset) {
      if (connected.contains(relay.id)) {
        canvas.drawLine(selfCenter, offset, edge);
      }
    });

    // Self node.
    canvas.drawCircle(selfCenter, 10, Paint()..color = HyfaeColors.accent);

    // Relay nodes: state by color AND size — two signals, never color
    // alone.
    for (final entry in positions.entries) {
      final relay = entry.key;
      final color = _stateColor(relay);
      final radius = _stateRadius(relay);
      canvas.drawCircle(entry.value, radius, Paint()..color = color);
    }
  }

  Color _stateColor(RelayMapRelay relay) {
    if (relay.wipedForMe) {
      return HyfaeColors.red;
    }
    if (relay.congested) {
      return HyfaeColors.amber;
    }
    if (relay.alive) {
      return HyfaeColors.accent;
    }
    return HyfaeColors.textMuted;
  }

  double _stateRadius(RelayMapRelay relay) {
    if (relay.connected) {
      return 9;
    }
    if (relay.congested) {
      return 5; // smaller + amber: the second, non-color signal
    }
    return 6;
  }

  @override
  bool shouldRepaint(covariant _MapPainter old) =>
      old.positions != positions || old.connected != connected;
}

/// The 48dp flat alternative to the canvas: every relay as a tile, the
/// same tap, no geometry interpretation required.
class _RelayTile extends StatelessWidget {
  const _RelayTile({required this.relay, required this.onTap});

  final RelayMapRelay relay;
  final void Function() onTap;

  @override
  Widget build(BuildContext context) {
    return Semantics(
      button: true,
      label: relay.id,
      child: GestureDetector(
        onTap: onTap,
        child: Container(
          width: 84,
          height: 48,
          margin: const EdgeInsets.only(right: 8),
          decoration: BoxDecoration(
            color: HyfaeColors.card,
            borderRadius: BorderRadius.circular(10),
            border: Border.all(
              color: relay.connected
                  ? HyfaeColors.borderActive
                  : HyfaeColors.border,
              width: 0.5,
            ),
          ),
          alignment: Alignment.center,
          child: Text(
            _shortId(relay.id),
            style: HyfaeText.bodySmall,
            overflow: TextOverflow.ellipsis,
          ),
        ),
      ),
    );
  }

  String _shortId(String id) {
    final Uri? uri = Uri.tryParse(id);
    final host = uri?.host;
    if (host != null && host.isNotEmpty) {
      return host;
    }
    return id.length > 14 ? id.substring(0, 14) : id;
  }
}

class _TagChip extends StatelessWidget {
  const _TagChip({
    required this.label,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final bool selected;
  final void Function() onTap;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(right: 8),
      child: FilterChip(
        label: Text(label),
        selected: selected,
        onSelected: (_) => onTap(),
        showCheckmark: false,
      ),
    );
  }
}

/// The relay detail sheet: state, facts, and the scope-honest verdict
/// framing — a peer verdict is the reporter's observation, never a
/// global claim.
class _RelayDetailSheet extends StatelessWidget {
  const _RelayDetailSheet({required this.relay, required this.l10n});

  final RelayMapRelay relay;
  final AppLocalizations l10n;

  @override
  Widget build(BuildContext context) {
    return DraggableScrollableSheet(
      expand: false,
      initialChildSize: 0.5,
      builder: (context, controller) => ListView(
        controller: controller,
        padding: const EdgeInsets.all(16),
        children: <Widget>[
          Text(_title(), style: HyfaeText.title),
          const SizedBox(height: 8),
          _row(l10n.relayMapState, _stateLine()),
          if (relay.type.isNotEmpty) _row(l10n.relayMapRelayType, _typeLine()),
          _row(l10n.relayMapLatency, '${relay.latencyMs} ms'),
          _row(l10n.relayMapSubCount, '${relay.subCount}'),
          if (relay.pinned) _row(l10n.relayMapPinned, ''),
          if (relay.maxSubscriptions != null)
            _row(l10n.relayMapMaxSubscriptions, '${relay.maxSubscriptions}'),
          if (relay.paymentRequired == true)
            _row(l10n.relayMapPaymentRequired, ''),
          if (relay.authRequired == true) _row(l10n.relayMapAuthRequired, ''),
          if (relay.peerVerdicts.isNotEmpty) ...<Widget>[
            const SizedBox(height: 12),
            Text(l10n.relayMapVerdictsTitle, style: HyfaeText.heading),
            Text(
              l10n.relayMapVerdictScope,
              style: HyfaeText.bodySmall.copyWith(color: HyfaeColors.textMuted),
            ),
            const SizedBox(height: 4),
            for (final entry in relay.peerVerdicts.entries)
              _row(_shortReporter(entry.key), _verdictWord(entry.value)),
          ],
          if (relay.monitorTopics.isNotEmpty)
            _row(l10n.relayMapMonitorTopics, relay.monitorTopics.join(', ')),
        ],
      ),
    );
  }

  String _title() {
    final Uri? uri = Uri.tryParse(relay.id);
    if (uri != null && uri.host.isNotEmpty) {
      return uri.host;
    }
    return relay.id;
  }

  String _shortReporter(String pubkey) =>
      pubkey.length > 10 ? '${pubkey.substring(0, 10)}…' : pubkey;

  String _verdictWord(String verdict) {
    switch (verdict) {
      case 'dead':
        return l10n.relayMapVerdictDead;
      case 'wiped-content':
        return l10n.relayMapVerdictWipedContent;
      case 'wiped-identity':
        return l10n.relayMapVerdictWipedIdentity;
      default:
        return verdict;
    }
  }

  String _stateLine() {
    if (relay.wipedForMe) {
      return l10n.relayMapStateWiped;
    }
    if (relay.congested) {
      return l10n.relayMapStateCongested;
    }
    if (relay.connected) {
      return l10n.relayMapStateConnected;
    }
    if (relay.alive) {
      return l10n.relayMapStateAlive;
    }
    return l10n.relayMapStateUnknown;
  }

  String _typeLine() {
    switch (relay.type) {
      case 'inbox':
        return l10n.relayMapTypeInbox;
      case 'outbox':
        return l10n.relayMapTypeOutbox;
      case 'temp':
        return l10n.relayMapTypeTemp;
      default:
        return relay.type;
    }
  }

  Widget _row(String label, String value) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 4),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          SizedBox(
            width: 140,
            child: Text(
              label,
              style: HyfaeText.bodySmall.copyWith(color: HyfaeColors.textMuted),
            ),
          ),
          Expanded(child: Text(value, style: HyfaeText.body)),
        ],
      ),
    );
  }
}

class _MapError extends StatelessWidget {
  const _MapError({required this.message});

  final String message;

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(24),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            Text(
              AppLocalizations.of(context).relayMapError,
              style: HyfaeText.body,
            ),
            const SizedBox(height: 8),
            SelectableText(
              message,
              style: HyfaeText.bodySmall.copyWith(color: HyfaeColors.textMuted),
            ),
          ],
        ),
      ),
    );
  }
}
