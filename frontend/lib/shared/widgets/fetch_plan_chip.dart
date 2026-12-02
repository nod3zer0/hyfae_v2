import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../providers/notice_subscriptions_provider.dart';

/// Watches or unwatches one thread (`retention.subscription.set` /
/// `.remove` with the durable thread-content subject). Watching resolves
/// and ingests new replies automatically; there is no notify-only plan.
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
        .setPlan(subject: watchSubjectThread, value: rootId);
  } else {
    ok = await ref
        .read(noticeSubscriptionsProvider.notifier)
        .remove(subject: watchSubjectThread, value: rootId);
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
