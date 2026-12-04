import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/flagger_roster_provider.dart';
import '../../shared/providers/standing_roles_provider.dart';
import '../../shared/theme/hyfae_tokens.dart';
import '../profile/profile_screen.dart';
import 'flagger_detail_screen.dart';
import 'flagger_widgets.dart';
import '../../shared/widgets/copyable_error_text.dart';

/// The tri-state role picker (moderation-standing ticket 06): vouch /
/// standard / exclude for one flagger, replacing the two-state
/// exclusion switch. Vouch writes the published set
/// (moderation.setVouches); exclude writes the device-local policy
/// (moderation.flaggerPolicy.set); standard is the absence of both.
/// The role reads from [standingRolesProvider], which the whole app
/// shares — the profile screen's action row and the follow-list badge
/// render the same state.
class FlaggerRolePicker extends ConsumerStatefulWidget {
  const FlaggerRolePicker({super.key, required this.labeler, this.compact});

  final String labeler;
  final bool? compact;

  @override
  ConsumerState<FlaggerRolePicker> createState() => _FlaggerRolePickerState();
}

class _FlaggerRolePickerState extends ConsumerState<FlaggerRolePicker> {
  bool _pending = false;

  Future<void> _set(FlaggerRole role) async {
    if (_pending) return;
    setState(() => _pending = true);
    final ScaffoldMessengerState messenger = ScaffoldMessenger.of(context);
    final AppLocalizations l10n = AppLocalizations.of(context);
    final controller = ref.read(standingRolesProvider.notifier);
    try {
      if (role == FlaggerRole.vouched) {
        await controller.setVouch(widget.labeler, true);
      } else {
        await controller.setVouch(widget.labeler, false);
        await controller.setExcluded(widget.labeler, role == FlaggerRole.excluded);
      }
    } catch (error) {
      if (!mounted) return;
      messenger.showSnackBar(
        SnackBar(
          content: CopyableErrorText(
            l10n.standingActionFailed(error.toString()),
          ),
        ),
      );
    } finally {
      if (mounted) setState(() => _pending = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final FlaggerRole role = ref
        .watch(standingRolesProvider)
        .roleOf(widget.labeler);
    final Widget control = SegmentedButton<FlaggerRole>(
      key: ValueKey<String>('flagger-role-${widget.labeler}'),
      segments: <ButtonSegment<FlaggerRole>>[
        ButtonSegment<FlaggerRole>(
          value: FlaggerRole.vouched,
          icon: const Icon(Icons.how_to_reg, size: 16),
          label: Text(l10n.standingRoleVouched),
          tooltip: l10n.standingVouchNote,
        ),
        ButtonSegment<FlaggerRole>(
          value: FlaggerRole.standard,
          icon: const Icon(Icons.remove, size: 16),
          label: Text(l10n.standingRoleStandard),
        ),
        ButtonSegment<FlaggerRole>(
          value: FlaggerRole.excluded,
          icon: const Icon(Icons.visibility_off_outlined, size: 16),
          label: Text(l10n.standingRoleExcluded),
          tooltip: l10n.standingExcludeNote,
        ),
      ],
      selected: <FlaggerRole>{role},
      onSelectionChanged: _pending
          ? null
          : (Set<FlaggerRole> selection) => _set(selection.first),
      showSelectedIcon: false,
      style: const ButtonStyle(
        visualDensity: VisualDensity.compact,
        tapTargetSize: MaterialTapTargetSize.shrinkWrap,
      ),
    );
    if (widget.compact == true) {
      // The compact picker carries no visible label at the row's end;
      // like the master switch it replaced, the meaning must survive
      // hover and long-press, not only the semantics tree.
      return Tooltip(
        message: l10n.standingSettingsRoster,
        child: Semantics(label: l10n.standingSettingsRoster, child: control),
      );
    }
    return control;
  }
}

class FlaggerRosterScreen extends ConsumerWidget {
  const FlaggerRosterScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final FlaggerRosterState roster = ref.watch(flaggerRosterProvider);
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.flaggerRosterTitle)),
      body: roster.loading && roster.items.isEmpty
          ? const Center(child: CircularProgressIndicator())
          : RefreshIndicator(
              onRefresh: () =>
                  ref.read(flaggerRosterProvider.notifier).refresh(),
              child: ListView(
                physics: const AlwaysScrollableScrollPhysics(),
                padding: const EdgeInsets.all(HyfaeTokens.space4),
                children: <Widget>[
                  if (roster.error != null)
                    Padding(
                      padding: const EdgeInsets.only(
                        bottom: HyfaeTokens.space3,
                      ),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: <Widget>[
                          Text(roster.error!, style: HyfaeText.bodySmall),
                          TextButton(
                            onPressed: () => ref
                                .read(flaggerRosterProvider.notifier)
                                .refresh(),
                            child: Text(l10n.commonRetry),
                          ),
                        ],
                      ),
                    ),
                  if (roster.actingIncomplete)
                    Padding(
                      padding: const EdgeInsets.only(
                        bottom: HyfaeTokens.space3,
                      ),
                      child: Text(
                        l10n.flaggerActingIncomplete,
                        style: HyfaeText.bodySmall,
                      ),
                    ),
                  if (roster.items.isEmpty && roster.error == null)
                    Padding(
                      padding: const EdgeInsets.symmetric(
                        vertical: HyfaeTokens.space6,
                      ),
                      child: Text(
                        l10n.flaggerRosterEmpty,
                        textAlign: TextAlign.center,
                        style: HyfaeText.bodySmall,
                      ),
                    )
                  else
                    for (final FlaggerRosterItem item in roster.items)
                      _FlaggerRosterCard(
                        key: ValueKey<String>(item.labelerPubkey),
                        item: item,
                      ),
                ],
              ),
            ),
    );
  }
}

class _FlaggerRosterCard extends ConsumerWidget {
  const _FlaggerRosterCard({super.key, required this.item});

  final FlaggerRosterItem item;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Container(
      margin: const EdgeInsets.only(bottom: HyfaeTokens.space3),
      decoration: BoxDecoration(
        color: HyfaeTokens.surfaceHigh,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
        border: Border.all(color: HyfaeTokens.outline),
      ),
      child: Material(
        type: MaterialType.transparency,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Padding(
              padding: const EdgeInsets.fromLTRB(
                HyfaeTokens.space3,
                HyfaeTokens.space3,
                HyfaeTokens.space2,
                HyfaeTokens.space2,
              ),
              // Stacked, not side-by-side: the role picker's three
              // icon+label segments are the row's widest child, and at
              // the roster's phone width sharing one line squeezed the
              // identity to an 11px column (the harness's overflow
              // stripes). The identity reads on its own line; the
              // picker sits under it, full width.
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  InkWell(
                    onTap: () => Navigator.of(context).push(
                      MaterialPageRoute<void>(
                        builder: (_) =>
                            ProfileScreen(authorPubkey: item.labelerPubkey),
                      ),
                    ),
                    borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
                    child: Padding(
                      padding: const EdgeInsets.all(HyfaeTokens.space1),
                      child: FlaggerIdentity(labeler: item.labelerPubkey),
                    ),
                  ),
                  const SizedBox(height: HyfaeTokens.space1),
                  FlaggerRolePicker(
                    labeler: item.labelerPubkey,
                    compact: true,
                  ),
                ],
              ),
            ),
            Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: HyfaeTokens.space3,
              ),
              child: FlaggerTrustSummary(
                overallTrust: item.overallTrust,
                flagTrust: item.flagTrust,
                acting: item.actingPostFlags > 0,
              ),
            ),
            // The role, named in the row the picker sits beside: the
            // picker's three segments are tight, and the role word is
            // what a screen reader or a glance gets without reading the
            // selected segment's tooltip.
            Padding(
              padding: const EdgeInsets.fromLTRB(
                HyfaeTokens.space3,
                HyfaeTokens.space1,
                HyfaeTokens.space3,
                0,
              ),
              child: Text(
                switch (ref.watch(standingRolesProvider).roleOf(
                  item.labelerPubkey,
                )) {
                  FlaggerRole.vouched => l10n.standingRoleVouched,
                  FlaggerRole.standard => l10n.standingRoleStandard,
                  FlaggerRole.excluded => l10n.standingRoleExcluded,
                },
                style: HyfaeText.bodySmall.copyWith(
                  color: HyfaeTokens.textSecondary,
                ),
              ),
            ),
            ExpansionTile(
              title: Text(l10n.flaggerTagScopes, style: HyfaeText.body),
              childrenPadding: const EdgeInsets.fromLTRB(
                HyfaeTokens.space3,
                0,
                HyfaeTokens.space3,
                HyfaeTokens.space2,
              ),
              children: <Widget>[
                FlaggerExclusionScopes(
                  labeler: item.labelerPubkey,
                  excludedTags: item.excludedTags,
                  includeMaster: false,
                ),
                Align(
                  alignment: Alignment.centerRight,
                  child: TextButton.icon(
                    onPressed: () => Navigator.of(context).push(
                      MaterialPageRoute<void>(
                        settings: const RouteSettings(name: 'flagger-detail'),
                        builder: (_) =>
                            FlaggerDetailScreen(labeler: item.labelerPubkey),
                      ),
                    ),
                    icon: const Icon(Icons.fact_check_outlined),
                    label: Text(l10n.flaggerDetails),
                  ),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}
