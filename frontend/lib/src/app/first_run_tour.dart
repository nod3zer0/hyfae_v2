import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../modules/feed/widgets/interest_picker_sheet.dart';
import '../../shared/providers/first_run_tour_provider.dart';
import '../../shared/theme/app_theme.dart';

/// The compact first-run explanation embedded in Home. It never blocks the
/// feed: picking topics, opening the guide, and dismissing are all complete
/// answers, and the parent owns those navigation/state transitions.
class FirstRunGuideCard extends StatelessWidget {
  const FirstRunGuideCard({
    super.key,
    required this.onPickTopics,
    required this.onOpenGuide,
    required this.onDismiss,
  });

  final VoidCallback onPickTopics;
  final VoidCallback onOpenGuide;
  final VoidCallback onDismiss;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Padding(
      padding: const EdgeInsets.fromLTRB(
        HyfaeTokens.space4,
        HyfaeTokens.space3,
        HyfaeTokens.space4,
        0,
      ),
      child: Container(
        width: double.infinity,
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        decoration: BoxDecoration(
          color: HyfaeColors.card,
          borderRadius: BorderRadius.circular(HyfaeTokens.radiusLg),
          border: Border.all(color: HyfaeColors.border, width: 0.5),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(l10n.firstRunGuideTitle, style: HyfaeText.heading),
            const SizedBox(height: HyfaeTokens.space2),
            Text(l10n.firstRunGuideBody, style: HyfaeText.bodySmall),
            const SizedBox(height: HyfaeTokens.space2),
            Text(l10n.firstRunGuideVisibility, style: HyfaeText.bodySmall),
            const SizedBox(height: HyfaeTokens.space3),
            Wrap(
              spacing: HyfaeTokens.space2,
              runSpacing: HyfaeTokens.space1,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: <Widget>[
                FilledButton(
                  onPressed: onPickTopics,
                  child: Text(l10n.firstRunGuidePickTopics),
                ),
                TextButton(
                  onPressed: onOpenGuide,
                  child: Text(l10n.firstRunGuideSharingAction),
                ),
                TextButton(
                  onPressed: onDismiss,
                  child: Text(l10n.firstRunGuideDismiss),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

/// The practical guide opened from the first-run card or Settings. The class
/// name is historical: this is no longer a paged tour and never gates startup.
class FirstRunTour extends ConsumerWidget {
  const FirstRunTour({super.key});

  Future<void> _pickTopics(BuildContext context, WidgetRef ref) async {
    // Capture the controller before the sheet can replace this route. Pinning
    // still goes through the one standing picker and its one subscription list.
    final FirstRunTourController seen = ref.read(firstRunTourProvider.notifier);
    await showModalBottomSheet<void>(
      context: context,
      backgroundColor: HyfaeTokens.surface,
      isScrollControlled: true,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(
          top: Radius.circular(HyfaeTokens.radiusLg),
        ),
      ),
      builder: (_) => const InterestPickerSheet(),
    );
    unawaited(seen.markSeen());
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.guideTitle)),
      body: ListView(
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        children: <Widget>[
          Center(
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 720),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(l10n.guideIntro, style: HyfaeText.body),
                  const SizedBox(height: HyfaeTokens.space3),
                  FilledButton(
                    onPressed: () => _pickTopics(context, ref),
                    child: Text(l10n.firstRunGuidePickTopics),
                  ),
                  const SizedBox(height: HyfaeTokens.space4),
                  _GuideSection(
                    icon: Icons.tag,
                    title: l10n.guideReadTitle,
                    body: l10n.guideReadBody,
                  ),
                  _GuideSection(
                    icon: Icons.edit_outlined,
                    title: l10n.guidePostTitle,
                    body: l10n.guidePostBody,
                  ),
                  _GuideSection(
                    icon: Icons.compass_calibration_outlined,
                    title: l10n.guideDiscussTitle,
                    body: l10n.guideDiscussBody,
                  ),
                  _GuideSection(
                    icon: Icons.festival_outlined,
                    title: l10n.guideEventsTitle,
                    body: l10n.guideEventsBody,
                  ),
                  _GuideSection(
                    icon: Icons.group_outlined,
                    title: l10n.guideGroupsTitle,
                    body: l10n.guideGroupsBody,
                  ),
                  _GuideSection(
                    icon: Icons.tune_outlined,
                    title: l10n.guideControlTitle,
                    body: l10n.guideControlBody,
                  ),
                  const SizedBox(height: HyfaeTokens.space2),
                  Text(l10n.guideSharingTitle, style: HyfaeText.title),
                  const SizedBox(height: HyfaeTokens.space3),
                  _SharingRow(
                    title: l10n.guideSharingPublicTitle,
                    body: l10n.guideSharingPublicBody,
                  ),
                  _SharingRow(
                    title: l10n.guideSharingLimitedTitle,
                    body: l10n.guideSharingLimitedBody,
                  ),
                  _SharingRow(
                    title: l10n.guideSharingLocalTitle,
                    body: l10n.guideSharingLocalBody,
                  ),
                  _SharingRow(
                    title: l10n.guideSharingResourcesTitle,
                    body: l10n.guideSharingResourcesBody,
                  ),
                  const SizedBox(height: HyfaeTokens.space2),
                  Text(l10n.guidePrivacyNote, style: HyfaeText.bodySmall),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _GuideSection extends StatelessWidget {
  const _GuideSection({
    required this.icon,
    required this.title,
    required this.body,
  });

  final IconData icon;
  final String title;
  final String body;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: HyfaeTokens.space4),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Row(
            children: <Widget>[
              Icon(icon, size: 20, color: HyfaeTokens.accent),
              const SizedBox(width: HyfaeTokens.space2),
              Expanded(child: Text(title, style: HyfaeText.heading)),
            ],
          ),
          const SizedBox(height: HyfaeTokens.space2),
          Text(body, style: HyfaeText.bodySmall),
        ],
      ),
    );
  }
}

class _SharingRow extends StatelessWidget {
  const _SharingRow({required this.title, required this.body});

  final String title;
  final String body;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: HyfaeTokens.space3),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(title, style: HyfaeText.label),
          const SizedBox(height: HyfaeTokens.space1),
          Text(body, style: HyfaeText.bodySmall),
        ],
      ),
    );
  }
}
