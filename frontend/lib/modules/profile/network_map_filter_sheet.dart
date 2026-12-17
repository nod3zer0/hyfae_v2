// network-map-v2 ticket 03: the network map's filter sheet — the
// FeedFilterSheet interaction shape over the map's own axes: one
// bottom sheet, controller-owned draft, live apply (the two-step
// apply read as inert on the feed — the same lesson applies here).
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/theme/hyfae_tokens.dart';
import 'network_graph_provider.dart';
import 'network_map_filter.dart';

/// The tag union over the loaded graph's people — the chip set comes
/// from the data itself (the friendTrustOf precedent), not from a
/// hand-maintained list. Watched from the raw graph, not the filtered
/// one: a tag deselected by the current filter must stay selectable.
@visibleForTesting
Set<String> graphTagUnion(NetworkGraph graph) {
  final Set<String> tags = <String>{};
  for (final NetworkGraphPerson p in graph.people) {
    tags.addAll(p.trustTags.keys);
  }
  return tags;
}

class NetworkMapFilterSheet extends ConsumerStatefulWidget {
  const NetworkMapFilterSheet({super.key});

  @override
  ConsumerState<NetworkMapFilterSheet> createState() =>
      _NetworkMapFilterSheetState();
}

class _NetworkMapFilterSheetState extends ConsumerState<NetworkMapFilterSheet> {
  late NetworkMapFilter _draft;
  late final TextEditingController _searchController;

  @override
  void initState() {
    super.initState();
    _draft = ref.read(networkMapFilterProvider);
    _searchController = TextEditingController(text: _draft.query);
  }

  @override
  void dispose() {
    _searchController.dispose();
    super.dispose();
  }

  void _update(NetworkMapFilter next) {
    setState(() => _draft = next);
    ref.read(networkMapFilterProvider.notifier).setFilter(next);
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AsyncValue<NetworkGraph> graphAsync = ref.watch(networkGraphProvider);
    final NetworkGraph? graph = graphAsync.value;
    final Set<String> tagUnion = graph == null
        ? const <String>{}
        : graphTagUnion(graph);

    return SafeArea(
      child: Padding(
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Row(
                children: <Widget>[
                  Expanded(
                    child: Text(
                      l10n.networkMapFilterTitle,
                      style: HyfaeText.title,
                    ),
                  ),
                  if (_draft.isActive)
                    TextButton(
                      onPressed: () {
                        _searchController.clear();
                        _update(const NetworkMapFilter());
                      },
                      child: Text(l10n.filterReset),
                    ),
                ],
              ),
              const SizedBox(height: HyfaeTokens.space2),
              TextField(
                controller: _searchController,
                autofocus: false,
                textInputAction: TextInputAction.search,
                decoration: InputDecoration(
                  prefixIcon: const Icon(Icons.search),
                  hintText: l10n.networkMapSearchHint,
                  suffixIcon: _draft.query.isEmpty
                      ? null
                      : IconButton(
                          tooltip: l10n.filterReset,
                          icon: const Icon(Icons.clear),
                          onPressed: () {
                            _searchController.clear();
                            _update(_draft.copyWith(query: ''));
                          },
                        ),
                ),
                onChanged: (String value) =>
                    _update(_draft.copyWith(query: value)),
              ),

              // -- Trust ------------------------------------------------
              _SectionLabel(l10n.networkMapFilterTrust),
              Row(
                children: <Widget>[
                  Expanded(
                    child: _ThresholdSlider(
                      value: _draft.minTrust ?? 0,
                      min: 0,
                      max: 1,
                      // Floor (0) turns the axis off: a trust floor of
                      // zero trusts nobody more than no filter at all.
                      onChanged: (double v) => _update(
                        v <= 0
                            ? _draft.copyWith(minTrust: null)
                            : _draft.copyWith(minTrust: v),
                      ),
                    ),
                  ),
                  SizedBox(
                    width: 36,
                    child: Text(
                      _draft.trustActive
                          ? _draft.minTrust!.toStringAsFixed(1)
                          : '—',
                      style: HyfaeText.caption,
                      textAlign: TextAlign.end,
                    ),
                  ),
                ],
              ),
              SwitchListTile(
                dense: true,
                title: Text(
                  l10n.networkMapFilterUntrusted,
                  style: HyfaeText.bodySmall,
                ),
                value: _draft.includeUntrusted,
                onChanged: (bool v) =>
                    _update(_draft.copyWith(includeUntrusted: v)),
              ),

              // -- Agreement ---------------------------------------------
              _SectionLabel(l10n.networkMapFilterAgreement),
              Row(
                children: <Widget>[
                  Expanded(
                    child: _ThresholdSlider(
                      value: _draft.minAgreement,
                      min: -1,
                      max: 1,
                      // Floor (-1) turns the axis off, same rule as
                      // trust's: a window that admits everything is no
                      // window.
                      onChanged: (double v) => _update(
                        v <= -1
                            ? _draft.copyWith(minAgreement: -1)
                            : _draft.copyWith(minAgreement: v),
                      ),
                    ),
                  ),
                  SizedBox(
                    width: 36,
                    child: Text(
                      _draft.agreementActive
                          ? _draft.minAgreement.toStringAsFixed(1)
                          : '—',
                      style: HyfaeText.caption,
                      textAlign: TextAlign.end,
                    ),
                  ),
                ],
              ),
              SwitchListTile(
                dense: true,
                title: Text(
                  l10n.networkMapFilterUnrated,
                  style: HyfaeText.bodySmall,
                ),
                value: _draft.includeUnrated,
                onChanged: (bool v) =>
                    _update(_draft.copyWith(includeUnrated: v)),
              ),

              // -- Tags ---------------------------------------------------
              if (tagUnion.isNotEmpty) ...<Widget>[
                _SectionLabel(l10n.networkMapFilterTags),
                Wrap(
                  spacing: HyfaeTokens.space2,
                  runSpacing: HyfaeTokens.space1,
                  children: <Widget>[
                    for (final String tag in tagUnion)
                      FilterChip(
                        label: Text(tag),
                        selected: _draft.tags.contains(tag),
                        onSelected: (bool selected) {
                          final Set<String> next = Set<String>.of(_draft.tags);
                          selected ? next.add(tag) : next.remove(tag);
                          _update(_draft.copyWith(tags: next));
                        },
                      ),
                  ],
                ),
                const SizedBox(height: HyfaeTokens.space2),
              ],

              // -- Relationship -------------------------------------------
              _SectionLabel(l10n.networkMapFilterRelationship),
              SwitchListTile(
                dense: true,
                title: Text(
                  l10n.networkMapFilterFollowed,
                  style: HyfaeText.bodySmall,
                ),
                value: _draft.followedOnly,
                onChanged: (bool v) =>
                    _update(_draft.copyWith(followedOnly: v)),
              ),
              SwitchListTile(
                dense: true,
                title: Text(
                  l10n.networkMapFilterFollower,
                  style: HyfaeText.bodySmall,
                ),
                value: _draft.followerOnly,
                onChanged: (bool v) =>
                    _update(_draft.copyWith(followerOnly: v)),
              ),

              // -- Relay kinds ---------------------------------------------
              _SectionLabel(l10n.networkMapFilterRelayKinds),
              SwitchListTile(
                dense: true,
                title: Text(
                  l10n.networkMapFilterInbox,
                  style: HyfaeText.bodySmall,
                ),
                value: _draft.showInboxRelays,
                onChanged: (bool v) =>
                    _update(_draft.copyWith(showInboxRelays: v)),
              ),
              SwitchListTile(
                dense: true,
                title: Text(
                  l10n.networkMapFilterOutbox,
                  style: HyfaeText.bodySmall,
                ),
                value: _draft.showOutboxRelays,
                onChanged: (bool v) =>
                    _update(_draft.copyWith(showOutboxRelays: v)),
              ),

              const SizedBox(height: HyfaeTokens.space3),
              // The live count, the "a filter that hides everything must
              // say so" rule. Read from the filtered provider so it moves
              // with every change.
              Consumer(
                builder: (BuildContext context, WidgetRef ref, _) {
                  final NetworkMapFilter filter = ref.watch(
                    networkMapFilterProvider,
                  );
                  final NetworkGraph? full = graphAsync.value;
                  if (full == null) {
                    return const SizedBox.shrink();
                  }
                  final int shown = filter.apply(full).people.length;
                  return Text(
                    l10n.networkMapShowingCount(shown, full.people.length),
                    style: HyfaeText.caption,
                  );
                },
              ),
              const SizedBox(height: HyfaeTokens.space2),
              // The dials already live-apply; the button is the explicit
              // close (the feed sheet's same reasoning).
              SizedBox(
                width: double.infinity,
                child: FilledButton(
                  onPressed: () => Navigator.of(context).pop(),
                  child: Text(l10n.filterDone),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _SectionLabel extends StatelessWidget {
  const _SectionLabel(this.label);

  final String label;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(top: HyfaeTokens.space2),
      child: Text(label, style: HyfaeText.label),
    );
  }
}

/// One slider row. The min/max are passed in so the trust (0..1) and
/// agreement (-1..1) axes share the shape. [onChanged] receives the
/// raw position; the floor position maps to null (axis off) — a
/// fully-open window is no window, and dragging back to the floor is
/// how an axis gets turned off.
class _ThresholdSlider extends StatelessWidget {
  const _ThresholdSlider({
    required this.value,
    required this.min,
    required this.max,
    required this.onChanged,
  });

  final double value;
  final double min;
  final double max;
  final void Function(double position) onChanged;

  @override
  Widget build(BuildContext context) {
    return SliderTheme(
      data: SliderTheme.of(context).copyWith(
        trackHeight: 3,
        activeTrackColor: HyfaeTokens.accentDim,
        inactiveTrackColor: HyfaeTokens.spore,
        thumbColor: HyfaeTokens.accent,
        overlayColor: HyfaeTokens.accentGlow,
      ),
      child: Slider(
        value: value.clamp(min, max),
        min: min,
        max: max,
        onChanged: onChanged,
      ),
    );
  }
}
