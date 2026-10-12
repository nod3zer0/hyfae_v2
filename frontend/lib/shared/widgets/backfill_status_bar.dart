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
  const BackfillStatusBar({super.key, required this.queryId});

  final String? queryId;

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
          onDismiss: () => ref.read(backfillStatusProvider.notifier).clear(id),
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
            child: CircularProgressIndicator(strokeWidth: 1.5, color: HyfaeColors.accent),
          ),
          const SizedBox(width: 8),
          Text(
            newItemsCount > 0
                ? AppLocalizations.of(context).backfillQueryingFound(newItemsCount)
                : AppLocalizations.of(context).backfillQuerying,
            style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 11),
          ),
        ],
      ),
    );
  }
}

class _HistoryFoundPill extends StatelessWidget {
  const _HistoryFoundPill({required this.count, required this.hasMore, required this.onDismiss});
  final int count;
  final bool hasMore;
  final VoidCallback onDismiss;

  @override
  Widget build(BuildContext context) {
    return Align(
      alignment: Alignment.center,
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 6),
        child: GestureDetector(
          onTap: onDismiss,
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
                const Icon(Icons.history, size: 12, color: HyfaeColors.accent),
                const SizedBox(width: 6),
                Text(
                  hasMore
                      ? AppLocalizations.of(context).backfillHistoryFoundMore(count)
                      : AppLocalizations.of(context).backfillHistoryFound(count),
                  style: const TextStyle(color: HyfaeColors.accent, fontSize: 11, fontWeight: FontWeight.w500),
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
          style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 11),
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
          style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 11),
        ),
      ),
    );
  }
}
