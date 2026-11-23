import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../theme/app_theme.dart';
import '../providers/backfill_status_provider.dart';

/// Non-blocking feedback for an in-flight Archive Mode (wantlist) backfill query —
/// "Querying network..." while waiting, a "History found" pill once new items land,
/// and "End of available network history" if nothing responds within the backend's
/// deterministic timeout window. Shows nothing once the query resolves and is
/// dismissed (or a fresh screen build never had one to begin with).
class BackfillStatusBar extends ConsumerWidget {
  const BackfillStatusBar({super.key, required this.queryId, this.onReveal});

  final String? queryId;

  /// The tap on the "History found (N)" pill: the count the bar
  /// advertises is the reader's door to it — the tapped reveal asks the
  /// host to re-read the held page in place, the same frame the pill is
  /// tapped, instead of the tap only dismissing the advertisement (the
  /// reader tapped a count and got nothing). Null keeps the old
  /// dismiss-only tap.
  final VoidCallback? onReveal;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final id = queryId;
    if (id == null) return const SizedBox.shrink();

    final status = ref.watch(backfillStatusProvider)[id];
    if (status == null) return const SizedBox.shrink();

    switch (status.state) {
      case BackfillState.started:
      case BackfillState.receiving:
        return _QueryingBar(newItemsCount: status.newItemsCount);
      case BackfillState.completed:
        return _HistoryFoundPill(
          count: status.newItemsCount,
          hasMore: status.hasMore,
          onTap: onReveal ??
              () => ref.read(backfillStatusProvider.notifier).clear(id),
        );
      case BackfillState.timeout:
        return _TimeoutBar(
          onDismiss: () => ref.read(backfillStatusProvider.notifier).clear(id),
        );
      case BackfillState.settled:
        // No v3 push will resolve this row (the provider's header gap):
        // the fetch itself keeps running backend-side, but the bar says
        // so honestly instead of spinning forever.
        return _SettledBar(
          onDismiss: () => ref.read(backfillStatusProvider.notifier).clear(id),
        );
    }
  }
}

class _QueryingBar extends StatelessWidget {
  const _QueryingBar({required this.newItemsCount});
  final int newItemsCount;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
      color: HyfaeColors.card,
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          const SizedBox(
            width: 12,
            height: 12,
            child: CircularProgressIndicator(
              strokeWidth: 1.5,
              color: HyfaeColors.accent,
            ),
          ),
          const SizedBox(width: 8),
          // All three status lines in this widget carried the same defect:
          // the decoration tier at a raw 11px on the card's surfaceHigh
          // fill, which theme_contrast_test.dart measures at 2.05:1. These
          // are not decoration - they are the sentences that say the list
          // below is still filling, or that nothing more is coming. A
          // status the user cannot read is worse than no status, because
          // the empty feed then looks like the whole network, which is the
          // lie the decentralized-copy rule exists to prevent.
          Text(
            newItemsCount > 0
                ? AppLocalizations.of(
                    context,
                  ).backfillQueryingFound(newItemsCount)
                : AppLocalizations.of(context).backfillQuerying,
            style: HyfaeText.caption.copyWith(color: HyfaeTokens.textPrimary),
          ),
        ],
      ),
    );
  }
}

class _HistoryFoundPill extends StatelessWidget {
  const _HistoryFoundPill({
    required this.count,
    required this.hasMore,
    required this.onTap,
  });
  final int count;
  final bool hasMore;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Align(
      alignment: Alignment.center,
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 6),
        child: GestureDetector(
          onTap: onTap,
          child: Container(
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
            decoration: BoxDecoration(
              color: HyfaeColors.accentDim,
              borderRadius: BorderRadius.circular(16),
              border: Border.all(color: HyfaeColors.accent, width: 0.5),
            ),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                const Icon(
                  Icons.history,
                  size: 12,
                  color: HyfaeTokens.chipLabelSelected,
                ),
                const SizedBox(width: 6),
                Text(
                  hasMore
                      ? AppLocalizations.of(
                          context,
                        ).backfillHistoryFoundMore(count)
                      : AppLocalizations.of(
                          context,
                        ).backfillHistoryFound(count),
                  // accentDim fill: the selected-chip pairing, 2.17:1 as
                  // shipped (theme_contrast_test.dart).
                  style: const TextStyle(
                    color: HyfaeTokens.chipLabelSelected,
                    fontSize: 11,
                    fontWeight: FontWeight.w500,
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _TimeoutBar extends StatelessWidget {
  const _TimeoutBar({required this.onDismiss});
  final VoidCallback onDismiss;

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      onTap: onDismiss,
      child: Container(
        width: double.infinity,
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
        color: HyfaeColors.card,
        child: Text(
          AppLocalizations.of(context).backfillEndOfHistory,
          textAlign: TextAlign.center,
          // See _QueryingBar: a status line is read, and this one is the
          // only thing saying no more content is coming.
          style: HyfaeText.caption.copyWith(color: HyfaeTokens.textPrimary),
        ),
      ),
    );
  }
}

/// The no-push degrade (see BackfillState.settled): the query is still
/// running backend-side, but no event will ever move this row, so the
/// bar says what is actually true instead of a spinner forever.
class _SettledBar extends StatelessWidget {
  const _SettledBar({required this.onDismiss});
  final VoidCallback onDismiss;

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      onTap: onDismiss,
      child: Container(
        width: double.infinity,
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
        color: HyfaeColors.card,
        child: Text(
          AppLocalizations.of(context).backfillStillFetching,
          textAlign: TextAlign.center,
          // See _QueryingBar: a status line is read, and this one is the
          // only thing saying no more content is coming.
          style: HyfaeText.caption.copyWith(color: HyfaeTokens.textPrimary),
        ),
      ),
    );
  }
}
