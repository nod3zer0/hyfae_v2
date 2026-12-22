import 'package:flutter/material.dart';

import '../../l10n/generated/app_localizations.dart';
import '../theme/app_theme.dart';

String relayTierCode(String relayType) => switch (relayType) {
  'inbox' => 'IN',
  'outbox' => 'OUT',
  'temp' || 'temporary' => 'TEMP',
  _ => 'GEN',
};

String relayTierLabel(AppLocalizations l10n, String relayType) =>
    switch (relayType) {
      'inbox' => l10n.relayMapTypeInbox,
      'outbox' => l10n.relayMapTypeOutbox,
      'temp' || 'temporary' => l10n.relayMapTypeTemp,
      _ => l10n.nodeStatusTypeGeneral,
    };

/// The same routing-tier badge in settings, coverage details and diagnostics.
class RelayTierBadge extends StatelessWidget {
  const RelayTierBadge({required this.relayType, super.key});

  final String relayType;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final Color color = switch (relayType) {
      'inbox' => HyfaeTokens.accent,
      'outbox' => HyfaeTokens.amber,
      _ => HyfaeTokens.textSecondary,
    };
    return Tooltip(
      message: relayTierLabel(l10n, relayType),
      child: Container(
        padding: const EdgeInsets.symmetric(
          horizontal: HyfaeTokens.space2,
          vertical: HyfaeTokens.space1,
        ),
        decoration: BoxDecoration(
          color: color.withValues(alpha: 0.12),
          borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
          border: Border.all(color: color),
        ),
        child: Text(
          relayTierCode(relayType),
          style: HyfaeText.caption.copyWith(
            color: color,
            fontWeight: FontWeight.w600,
          ),
        ),
      ),
    );
  }
}
