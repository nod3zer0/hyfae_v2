import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../providers/notice_subscriptions_provider.dart';
import '../theme/app_theme.dart';

/// The relay-fetch plan's compact state and toggle (notification-
/// forwarding ticket 09): the third subscribe effect carries its plan
/// state wherever a subscription row renders it — the subscription
/// home's tag rows, the watched-thread rows, the management sheet, and
/// the thread screen's watch row. One widget, so the state reads the
/// same everywhere and no surface re-derives its own.
///
/// The state is carried by the words and the glyph, never by color
/// alone; both pairings the widget composes (accent glyph and
/// textSecondary label on the surfaceHigh fill) are asserted pairs in
/// theme_contrast_test.dart. The tooltip and the Semantics label say
/// what the plan actually does, in the copy ui-ux-principles #2
/// requires: notify-only means you hear about new posts and the content
/// is fetched when you open them, fetch-everything means new posts are
/// fetched as they arrive.
class FetchPlanChip extends StatelessWidget {
  const FetchPlanChip({
    super.key,
    required this.notifyOnly,
    required this.onToggle,
  });

  /// The plan's current state: true is notify-only, false is
  /// fetch-everything (the backend's `notifyOnly` field, verbatim).
  final bool notifyOnly;

  /// Fired on tap; the caller knows which state the toggle leads to.
  final VoidCallback onToggle;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String label = notifyOnly
        ? l10n.fetchPlanNotifyOnly
        : l10n.fetchPlanFetchAll;
    final String meaning = notifyOnly
        ? l10n.fetchPlanNotifyOnlyTooltip
        : l10n.fetchPlanFetchAllTooltip;
    return Semantics(
      button: true,
      label: meaning,
      child: Tooltip(
        message: meaning,
        child: InkWell(
          onTap: onToggle,
          borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
          child: Container(
            padding: const EdgeInsets.symmetric(
              horizontal: HyfaeTokens.space2,
              vertical: HyfaeTokens.space1,
            ),
            decoration: BoxDecoration(
              color: HyfaeTokens.surfaceHigh,
              borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
              border: Border.all(color: HyfaeTokens.outline, width: 0.5),
            ),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: <Widget>[
                Icon(
                  notifyOnly
                      ? Icons.notifications_none
                      : Icons.cloud_download_outlined,
                  size: 14,
                  color: HyfaeTokens.accent,
                ),
                const SizedBox(width: HyfaeTokens.space1),
                Text(
                  label,
                  style: HyfaeText.label.copyWith(
                    color: HyfaeTokens.textSecondary,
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

/// Toggles one subject's relay-fetch plan through the subscription ops
/// and reports the outcome honestly: the snackbar names the plan that
/// now holds, and a failed toggle says so instead of letting the chip's
/// flip imply the backend took it. Shared by every surface that renders
/// the chip, so the feedback reads the same everywhere.
Future<void> toggleFetchPlan({
  required WidgetRef ref,
  required BuildContext context,
  required String subject,
  required String value,
  required bool currentNotifyOnly,
}) async {
  final AppLocalizations l10n = AppLocalizations.of(context);
  final ScaffoldMessengerState messenger = ScaffoldMessenger.of(context);
  final bool next = !currentNotifyOnly;
  final bool ok = await ref
      .read(noticeSubscriptionsProvider.notifier)
      .setPlan(subject: subject, value: value, notifyOnly: next);
  if (!context.mounted) return;
  messenger.showSnackBar(
    SnackBar(
      content: Text(
        ok
            ? (next ? l10n.fetchPlanSetNotifyOnly : l10n.fetchPlanSetFetchAll)
            : l10n.fetchPlanChangeFailed,
      ),
    ),
  );
}

/// Watches or unwatches one thread (`retention.subscription.set` /
/// `.remove` with the thread subject) and reports the outcome honestly.
/// Watching starts notify-only - the point of watching is hearing about
/// new replies, and an unbounded thread is exactly the subject whose
/// fetch-everything plan is the expensive one - with the plan chip right
/// there for the switch.
Future<void> setThreadWatch({
  required WidgetRef ref,
  required BuildContext context,
  required String rootId,
  required bool watch,
}) async {
  final AppLocalizations l10n = AppLocalizations.of(context);
  final ScaffoldMessengerState messenger = ScaffoldMessenger.of(context);
  bool ok;
  if (watch) {
    ok = await ref
        .read(noticeSubscriptionsProvider.notifier)
        .setPlan(subject: noticeSubjectThread, value: rootId, notifyOnly: true);
  } else {
    ok = await ref
        .read(noticeSubscriptionsProvider.notifier)
        .remove(subject: noticeSubjectThread, value: rootId);
  }
  if (!context.mounted) return;
  messenger.showSnackBar(
    SnackBar(
      content: Text(
        watch
            ? (ok ? l10n.threadWatchedSnackbar : l10n.threadWatchFailed)
            : (ok ? l10n.threadUnwatchedSnackbar : l10n.threadUnwatchFailed),
      ),
    ),
  );
}
