import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:intl/intl.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/sharing_models.dart';
import '../../shared/providers/sharing_provider.dart';
import '../../shared/theme/app_theme.dart';

/// Remote creator availability. Presence, advertised support, and measured
/// retrieval are separate claims so a fresh heartbeat never reads as "online"
/// or as proof that media bytes were actually served to this client.
class CreatorAvailabilityCard extends ConsumerWidget {
  const CreatorAvailabilityCard({required this.authorPubkey, super.key});

  final String authorPubkey;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    final availability = ref.watch(creatorAvailabilityProvider(authorPubkey));
    return Card(
      margin: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
      child: Padding(
        padding: const EdgeInsets.all(12),
        child: availability.when(
          loading: () => Row(
            children: <Widget>[
              const SizedBox(
                width: 16,
                height: 16,
                child: CircularProgressIndicator(strokeWidth: 2),
              ),
              const SizedBox(width: 10),
              Expanded(child: Text(l10n.creatorAvailabilityLoading)),
            ],
          ),
          error: (_, _) => _body(context, l10n, null),
          data: (value) => _body(context, l10n, value),
        ),
      ),
    );
  }

  Widget _body(
    BuildContext context,
    AppLocalizations l10n,
    CreatorAvailability? value,
  ) {
    final present = value?.state == 'recently-present';
    final theme = Theme.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Row(
          children: <Widget>[
            Icon(
              present ? Icons.cloud_done_outlined : Icons.cloud_off_outlined,
              size: 20,
              color: present ? HyfaeColors.spore : HyfaeColors.textDim,
            ),
            const SizedBox(width: 10),
            Expanded(
              child: Text(
                present
                    ? l10n.creatorAvailabilityPresent
                    : l10n.creatorAvailabilityUnknown,
                style: theme.textTheme.titleSmall,
              ),
            ),
          ],
        ),
        if (value != null && present) ...<Widget>[
          const SizedBox(height: 8),
          Wrap(
            spacing: 16,
            runSpacing: 6,
            children: <Widget>[
              if (value.eventsSupported)
                _capability(
                  context,
                  Icons.sync_outlined,
                  l10n.creatorAvailabilityEvents,
                ),
              if (value.mediaSupported)
                _capability(
                  context,
                  Icons.perm_media_outlined,
                  l10n.creatorAvailabilityMedia,
                ),
            ],
          ),
          const SizedBox(height: 6),
          Text(
            value.lastSuccessAt > 0
                ? l10n.creatorAvailabilityLastSuccess(
                    DateFormat.yMMMd().add_Hm().format(
                      DateTime.fromMillisecondsSinceEpoch(
                        value.lastSuccessAt * 1000,
                      ).toLocal(),
                    ),
                  )
                : l10n.creatorAvailabilityNoSuccess,
            style: theme.textTheme.bodySmall?.copyWith(
              color: HyfaeColors.textDim,
            ),
          ),
          const SizedBox(height: 4),
          Text(
            l10n.creatorAvailabilityPresenceOnly,
            style: theme.textTheme.bodySmall?.copyWith(
              color: HyfaeColors.textDim,
            ),
          ),
        ],
      ],
    );
  }

  Widget _capability(BuildContext context, IconData icon, String label) {
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: <Widget>[
        Icon(icon, size: 16, color: HyfaeColors.textDim),
        const SizedBox(width: 5),
        Text(label, style: Theme.of(context).textTheme.bodySmall),
      ],
    );
  }
}
