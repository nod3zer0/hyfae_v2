import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/local_event.dart';
import '../../shared/providers/events_provider.dart';
import '../../shared/providers/session_data_cache.dart';
import '../feed/home_feed_provider.dart';

Future<bool> deleteEventWithConfirmation(
  BuildContext context,
  WidgetRef ref,
  LocalEvent event,
) async {
  final l10n = AppLocalizations.of(context);
  final confirmed = await showDialog<bool>(
    context: context,
    builder: (dialogContext) => AlertDialog(
      title: Text(l10n.eventDeleteTitle),
      content: Text(l10n.eventDeleteConfirm(event.title)),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(dialogContext).pop(false),
          child: Text(l10n.commonCancel),
        ),
        FilledButton(
          onPressed: () => Navigator.of(dialogContext).pop(true),
          child: Text(l10n.eventDeleteTitle),
        ),
      ],
    ),
  );
  if (confirmed != true) return false;
  final deleted = await EventService.delete(ref.read(engineProvider), event.id);
  if (!deleted) return false;
  removeDeletedEventFromFeedCaches(ref.read(sessionDataCacheProvider), event);
  ref.invalidate(eventsProvider);
  ref.invalidate(agendaProvider);
  ref.invalidate(homeFeedProvider);
  ref.invalidate(eventDetailsProvider(event.id));
  ref.invalidate(eventDetailsProvider(event.coordinate));
  return true;
}
