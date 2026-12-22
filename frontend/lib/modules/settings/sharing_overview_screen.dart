import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/sharing_models.dart';
import '../../shared/providers/sharing_provider.dart';
import '../../shared/theme/app_theme.dart';
import 'sharing_format.dart';

class SharingOverviewScreen extends ConsumerWidget {
  const SharingOverviewScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final status = ref.watch(sharingStatusProvider);
    return status.when(
      loading: () => const Center(child: CircularProgressIndicator()),
      error: (error, _) => _StatusError(
        error: error,
        onRetry: () {
          ref.read(sharingStatusProvider.notifier).refresh();
        },
      ),
      data: (snapshot) => RefreshIndicator(
        onRefresh: () => ref.read(sharingStatusProvider.notifier).refresh(),
        child: ListView(
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.all(HyfaeTokens.space4),
          children: <Widget>[
            Text(l10n.sharingOverviewIntro, style: HyfaeText.bodySmall),
            const SizedBox(height: HyfaeTokens.space4),
            _SummaryCard(snapshot: snapshot),
            const SizedBox(height: HyfaeTokens.space4),
            _PlaneCard(snapshot: snapshot),
            const SizedBox(height: HyfaeTokens.space4),
            _CoverageCard(coverage: snapshot.coverage),
          ],
        ),
      ),
    );
  }
}

class _StatusError extends StatelessWidget {
  const _StatusError({required this.error, required this.onRetry});
  final Object error;
  final VoidCallback onRetry;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(HyfaeTokens.space5),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            Text(
              l10n.sharingError(error.toString()),
              textAlign: TextAlign.center,
            ),
            const SizedBox(height: HyfaeTokens.space3),
            FilledButton(onPressed: onRetry, child: Text(l10n.sharingRetry)),
          ],
        ),
      ),
    );
  }
}

class _SummaryCard extends StatelessWidget {
  const _SummaryCard({required this.snapshot});
  final AvailabilitySnapshot snapshot;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(
              children: <Widget>[
                Icon(
                  snapshot.serving
                      ? Icons.cloud_done_outlined
                      : Icons.cloud_off_outlined,
                  color: snapshot.serving
                      ? HyfaeTokens.accent
                      : HyfaeTokens.amber,
                ),
                const SizedBox(width: HyfaeTokens.space2),
                Expanded(
                  child: Text(
                    snapshot.serving ? l10n.sharingServing : l10n.sharingPaused,
                    style: HyfaeText.title,
                  ),
                ),
              ],
            ),
            if (snapshot.reason.isNotEmpty) ...<Widget>[
              const SizedBox(height: HyfaeTokens.space2),
              Text(snapshot.reason, style: HyfaeText.bodySmall),
            ],
            const SizedBox(height: HyfaeTokens.space3),
            Text(
              l10n.sharingPosture(snapshot.posture),
              style: HyfaeText.bodySmall,
            ),
            Text(
              l10n.sharingRelayCount(
                snapshot.connectedRelays,
                snapshot.knownRelays,
              ),
              style: HyfaeText.bodySmall,
            ),
            Text(
              l10n.sharingDailyUsage(
                formatSharingBytes(snapshot.usedBytes),
                formatSharingBytes(snapshot.dailyCapBytes),
              ),
              style: HyfaeText.bodySmall,
            ),
            Text(
              l10n.sharingQueueUsage(
                snapshot.events.active + snapshot.media.active,
                snapshot.serveCapacity,
              ),
              style: HyfaeText.bodySmall,
            ),
          ],
        ),
      ),
    );
  }
}

class _PlaneCard extends StatelessWidget {
  const _PlaneCard({required this.snapshot});
  final AvailabilitySnapshot snapshot;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        child: Column(
          children: <Widget>[
            _PlaneRow(label: l10n.sharingPlaneEvents, plane: snapshot.events),
            _PlaneRow(label: l10n.sharingPlaneMedia, plane: snapshot.media),
            _PlaneRow(label: l10n.sharingPlaneSync, plane: snapshot.sync),
            ListTile(
              contentPadding: EdgeInsets.zero,
              leading: const Icon(
                Icons.upload_outlined,
                color: HyfaeTokens.accent,
              ),
              title: Text(l10n.sharingPlaneMirror),
              subtitle: Text(
                '${sharingStateLabel(l10n, snapshot.mirror.state)} · '
                '${l10n.sharingMirrorCounts(snapshot.mirror.pending, snapshot.mirror.uploaded, snapshot.mirror.failed)}',
              ),
            ),
            if (snapshot.mirror.lastError.isNotEmpty)
              Padding(
                padding: const EdgeInsets.only(bottom: HyfaeTokens.space2),
                child: Text(
                  snapshot.mirror.lastError,
                  style: HyfaeText.bodySmall,
                ),
              ),
          ],
        ),
      ),
    );
  }
}

class _PlaneRow extends StatelessWidget {
  const _PlaneRow({required this.label, required this.plane});
  final String label;
  final PlaneStatus plane;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final details = <String>[
      sharingStateLabel(l10n, plane.state),
      if (plane.active > 0) l10n.sharingActiveCount(plane.active),
      l10n.sharingLastSuccess(sharingTime(l10n, plane.lastSuccessAt)),
      if (plane.reason.isNotEmpty) plane.reason,
    ];
    return ListTile(
      contentPadding: EdgeInsets.zero,
      leading: Icon(
        plane.state == 'serving'
            ? Icons.check_circle_outline
            : Icons.error_outline,
        color: plane.state == 'serving'
            ? HyfaeTokens.accent
            : HyfaeTokens.amber,
      ),
      title: Text(label),
      subtitle: Text(details.join(' · ')),
    );
  }
}

class _CoverageCard extends StatelessWidget {
  const _CoverageCard({required this.coverage});
  final Coverage coverage;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final target = coverage.targetEvents < 0
        ? l10n.sharingCoverageDiscovered(coverage.discoveredEvents)
        : l10n.sharingCoverageCheckpoint(
            coverage.heldEvents,
            coverage.targetEvents,
          );
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(HyfaeTokens.space4),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(l10n.sharingCoverageTitle, style: HyfaeText.heading),
            const SizedBox(height: HyfaeTokens.space2),
            Text(target, style: HyfaeText.body),
            Text(
              l10n.sharingMediaHeld(
                coverage.heldMedia,
                coverage.referencedMedia,
                formatSharingBytes(coverage.mediaBytes),
              ),
              style: HyfaeText.body,
            ),
            Text(
              l10n.sharingMediaPinned(coverage.pinnedMedia),
              style: HyfaeText.bodySmall,
            ),
          ],
        ),
      ),
    );
  }
}
