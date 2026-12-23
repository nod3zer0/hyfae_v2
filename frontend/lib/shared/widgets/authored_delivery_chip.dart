import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../providers/authored_delivery_provider.dart';
import '../theme/app_theme.dart';

class AuthoredDeliveryChip extends ConsumerWidget {
  const AuthoredDeliveryChip({super.key, required this.action});

  final AuthoredAction action;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    final failed = action.status == AuthoredDeliveryStatus.failed;
    final (String label, IconData icon, Color color) = switch (action.status) {
      AuthoredDeliveryStatus.sending => (
        l10n.authoredSending,
        Icons.schedule_outlined,
        HyfaeTokens.textSecondary,
      ),
      AuthoredDeliveryStatus.retrying => (
        l10n.authoredRetrying,
        Icons.refresh,
        HyfaeTokens.textSecondary,
      ),
      AuthoredDeliveryStatus.sent => (
        l10n.authoredSent,
        Icons.check_circle_outline,
        HyfaeTokens.accent,
      ),
      AuthoredDeliveryStatus.failed => (
        l10n.authoredNotSent,
        Icons.error_outline,
        HyfaeTokens.red,
      ),
    };
    final message = failed
        ? action.error ?? l10n.authoredPublicationFailed
        : label;
    final chip = ActionChip(
      avatar: Icon(icon, size: 14, color: color),
      label: Text(
        failed ? '$label · ${l10n.commonRetry}' : label,
        style: HyfaeText.caption.copyWith(color: color),
      ),
      visualDensity: VisualDensity.compact,
      onPressed: failed
          ? () => unawaited(
              ref.read(authoredDeliveryProvider.notifier).retry(action.id),
            )
          : null,
    );
    return Tooltip(message: message, child: chip);
  }
}
