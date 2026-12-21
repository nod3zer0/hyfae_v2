import '../../l10n/generated/app_localizations.dart';
import '../../shared/l10n/relative_time.dart';

String sharingTime(AppLocalizations l10n, int unix) {
  if (unix <= 0) return l10n.sharingNever;
  return formatRelativeCompact(
    DateTime.fromMillisecondsSinceEpoch(unix * 1000),
    languageCode: l10n.localeName,
  );
}

String sharingStateLabel(AppLocalizations l10n, String state) {
  switch (state) {
    case 'serving':
      return l10n.sharingStateServing;
    case 'degraded':
      return l10n.sharingStateDegraded;
    case 'paused':
      return l10n.sharingStatePaused;
    case 'starting':
      return l10n.sharingStateStarting;
    case 'off':
      return l10n.sharingStateOff;
    case 'active':
      return l10n.sharingStateActive;
    case 'mirrored':
      return l10n.sharingStateMirrored;
    default:
      return l10n.sharingStateUnknown;
  }
}

String sharingRequestClassLabel(AppLocalizations l10n, int requestClass) {
  switch (requestClass) {
    case 0:
      return l10n.sharingClassDiscovery;
    case 1:
      return l10n.sharingClassEvents;
    case 2:
      return l10n.sharingClassMedia;
    default:
      return l10n.sharingStateUnknown;
  }
}
