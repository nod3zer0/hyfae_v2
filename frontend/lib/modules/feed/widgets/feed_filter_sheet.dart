import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/theme/app_theme.dart';
import '../../circles/circle_providers.dart';
import '../feed_filter_provider.dart';
import 'language_picker_section.dart';

/// The feed-filter dial sheet (ui-rework ticket 05, Penpot "Component
/// 1"; re-meant by main-functions ticket 04).
///
/// Four dials — quality, agreement, trust, recency — with a presets row
/// and a save action. This is a **feed filter**, never a rating (map
/// decision Q4). Since ticket 04 the dials are composition params,
/// not sort weights: quality is the soft floor on avgQuality,
/// agreement the split between more-agreeing and more-disagreeing
/// posts, trust the benefit-of-the-doubt share for unrated in-graph
/// authors, recency the window size. The tag feed provider sends them
/// as post.feed's rank params and re-requests on every change — live
/// composition cannot be honored by resorting a fixed batch. No
/// rating state is read or written.
///
/// [showDials] false renders the language section only: the dials ride
/// the composing slices' rank params, so All/Friends/Discovery (deliberately
/// recency-first) host the sheet for the every-slice language filter
/// without promising a recomposition they never do. The presets row and
/// the save-preset field go with the dials (a preset is a dial set).
class FeedFilterSheet extends ConsumerStatefulWidget {
  const FeedFilterSheet({
    super.key,
    this.showDials = true,
    this.showGroups = false,
  });

  final bool showDials;
  final bool showGroups;

  @override
  ConsumerState<FeedFilterSheet> createState() => _FeedFilterSheetState();
}

class _FeedFilterSheetState extends ConsumerState<FeedFilterSheet> {
  late FeedFilter _draft;
  final TextEditingController _saveNameController = TextEditingController();

  @override
  void initState() {
    super.initState();
    _draft = ref.read(feedFilterProvider).filter;
  }

  @override
  void dispose() {
    _saveNameController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final FeedFilterState filterState = ref.watch(feedFilterProvider);

    return SafeArea(
      child: Padding(
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        // Scrollable: on a small viewport the presets row plus the
        // save/Done row sat below the fold, and a filter whose only
        // commit action is unreachable reads as broken.
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Row(
                children: <Widget>[
                  Expanded(
                    child: Text(l10n.filterFeedTitle, style: HyfaeText.title),
                  ),
                  if (widget.showDials && !_draft.isNeutral)
                    TextButton(
                      // Live-apply the reset too: neutral is a real dial
                      // position, not an unknown state.
                      onPressed: () => _update(FeedFilter.neutral),
                      child: Text(l10n.filterReset),
                    ),
                ],
              ),
              if (widget.showDials) ...<Widget>[
                const SizedBox(height: HyfaeTokens.space2),
                _Dial(
                  label: l10n.filterDialQuality,
                  value: _draft.quality,
                  onChanged: (v) => _update(_draft.copyWith(quality: v)),
                ),
                _Dial(
                  label: l10n.filterDialAgreement,
                  value: _draft.agreement,
                  onChanged: (v) => _update(_draft.copyWith(agreement: v)),
                ),
                _Dial(
                  label: l10n.filterDialTrust,
                  value: _draft.trust,
                  onChanged: (v) => _update(_draft.copyWith(trust: v)),
                ),
                _Dial(
                  label: l10n.filterDialRecency,
                  value: _draft.recency,
                  onChanged: (v) => _update(_draft.copyWith(recency: v)),
                ),
                _Dial(
                  label: l10n.filterFeedReach,
                  value: _draft.reach,
                  onChanged: (v) => _update(_draft.copyWith(reach: v)),
                ),
                Text(
                  _draft.reach < 0.35
                      ? l10n.filterReachNear
                      : _draft.reach > 0.65
                      ? l10n.filterReachWider
                      : l10n.filterReachBalanced,
                  style: HyfaeText.caption,
                ),
                const SizedBox(height: HyfaeTokens.space3),
                SwitchListTile(
                  contentPadding: EdgeInsets.zero,
                  title: Text(l10n.filterMediaOnly),
                  value: _draft.mediaOnly,
                  onChanged: (value) =>
                      _update(_draft.copyWith(mediaOnly: value)),
                ),
              ],

              if (widget.showGroups) ...<Widget>[
                const _GroupFilterSelector(),
                const SizedBox(height: HyfaeTokens.space3),
              ],

              // Languages you understand (i18n ticket 07): the feed-side
              // language filter. Deliberately NOT part of FeedFilter: the
              // dials are composition params for the tag feed's ranking,
              // this is an orthogonal every-slice filter — a preset must
              // not be able to capture half a filter. The editor itself is
              // the shared LanguagePickerSection (ticket 09): the settings
              // screen hosts the same widget, one source of truth.
              const LanguagePickerSection(),
              const SizedBox(height: HyfaeTokens.space3),

              // Presets row (composing-only with the dials: a preset is a
              // dial set, meaningless on a language-only sheet)
              if (widget.showDials &&
                  filterState.presets.isNotEmpty) ...<Widget>[
                Text(l10n.filterPresetsHeader, style: HyfaeText.label),
                const SizedBox(height: HyfaeTokens.space1),
                Wrap(
                  spacing: HyfaeTokens.space2,
                  runSpacing: HyfaeTokens.space1,
                  children: <Widget>[
                    for (final MapEntry<String, FeedFilter> entry
                        in filterState.presets.entries)
                      InputChip(
                        label: Text(entry.key),
                        selected: entry.value == _draft,
                        onSelected: (_) => _update(entry.value),
                        onDeleted: () => ref
                            .read(feedFilterProvider.notifier)
                            .deletePreset(entry.key),
                      ),
                  ],
                ),
                const SizedBox(height: HyfaeTokens.space3),
              ],

              // Save-as-preset + apply row. The save field is composing-only
              // (it saves a dial set); the Done close stays on every sheet.
              Row(
                children: <Widget>[
                  if (widget.showDials) ...<Widget>[
                    Expanded(
                      child: TextField(
                        controller: _saveNameController,
                        style: HyfaeText.body,
                        decoration: InputDecoration(
                          hintText: l10n.filterPresetNameHint,
                          isDense: true,
                        ),
                      ),
                    ),
                    const SizedBox(width: HyfaeTokens.space2),
                    OutlinedButton(
                      onPressed: () async {
                        await ref
                            .read(feedFilterProvider.notifier)
                            .savePreset(_saveNameController.text);
                        if (mounted) _saveNameController.clear();
                      },
                      child: Text(l10n.filterSavePreset),
                    ),
                    const SizedBox(width: HyfaeTokens.space2),
                  ],
                  // The dials already live-apply, so this only closes the
                  // sheet — kept as a button rather than swipe-to-dismiss
                  // because an explicit close reads clearer than a gesture.
                  FilledButton(
                    onPressed: () => Navigator.of(context).pop(),
                    child: Text(l10n.filterDone),
                  ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }

  /// Every dial move writes straight through to the provider: the feed
  /// screen watches feedFilterProvider and re-sorts as it changes, so
  /// the effect of moving a dial is visible immediately, not only after
  /// a separate Apply tap (the user's report: "filter window also does
  /// nothing" — a two-step apply read as inert when the Apply row sat
  /// below the fold or the sheet was dismissed before tapping it).
  void _update(FeedFilter next) {
    setState(() => _draft = next);
    ref.read(feedFilterProvider.notifier).setFilter(next);
  }
}

/// One dial: label, slider (0..1, center 0.5 = neutral), and a value
/// readout. Snaps near center so "neutral" is easy to hit.
class _Dial extends StatelessWidget {
  const _Dial({
    required this.label,
    required this.value,
    required this.onChanged,
  });

  final String label;
  final double value;
  final ValueChanged<double> onChanged;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: <Widget>[
        SizedBox(width: 88, child: Text(label, style: HyfaeText.bodySmall)),
        Expanded(
          child: SliderTheme(
            data: SliderTheme.of(context).copyWith(
              trackHeight: 3,
              activeTrackColor: HyfaeTokens.accentDim,
              inactiveTrackColor: HyfaeTokens.spore,
              thumbColor: HyfaeTokens.accent,
              overlayColor: HyfaeTokens.accentGlow,
            ),
            child: Slider(
              value: value,
              onChanged: (double v) {
                // Snap to center within +/- 0.04 — neutral should be
                // effortless to recover.
                if ((v - 0.5).abs() < 0.04) v = 0.5;
                onChanged(v);
              },
            ),
          ),
        ),
        SizedBox(
          width: 40,
          child: Text(
            value == 0.5 ? '—' : (value > 0.5 ? '+' : '−'),
            style: HyfaeText.caption,
            textAlign: TextAlign.end,
          ),
        ),
      ],
    );
  }
}

class _GroupFilterSelector extends ConsumerWidget {
  const _GroupFilterSelector();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    final groups = ref.watch(localGroupsProvider).value ?? const [];
    final selected = ref.watch(feedGroupFilterProvider);
    final selectedExists = groups.any((group) => group.recordId == selected);
    final effectiveCount = selectedExists
        ? ref.watch(effectiveGroupMembersProvider(selected!)).value?.length
        : null;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(l10n.circlesGroupFilterLabel, style: HyfaeText.label),
        DropdownButtonFormField<String>(
          initialValue: selectedExists ? selected : '',
          isExpanded: true,
          items: [
            DropdownMenuItem(value: '', child: Text(l10n.circlesNoGroupFilter)),
            for (final group in groups)
              DropdownMenuItem(
                value: group.recordId,
                child: Text(
                  group.trustTags.isEmpty
                      ? group.name
                      : '${group.name} · ${group.trustTags.map((t) => '#$t').join(' ')}',
                ),
              ),
          ],
          onChanged: (value) => ref
              .read(feedGroupFilterProvider.notifier)
              .select(value == null || value.isEmpty ? null : value),
        ),
        if (selectedExists) ...[
          const SizedBox(height: HyfaeTokens.space1),
          Text(
            effectiveCount == null
                ? '…'
                : l10n.circlesEffectiveMemberCount(effectiveCount),
            style: HyfaeText.caption,
          ),
        ],
      ],
    );
  }
}
