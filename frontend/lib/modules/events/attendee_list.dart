import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/author_profiles_provider.dart';
import '../../shared/providers/events_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/npub.dart' as npub;
import '../../shared/widgets/avatar_widget.dart';

class AttendeeList extends ConsumerWidget {
  const AttendeeList({super.key, required this.eventId});

  final String eventId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    final attendees = ref.watch(attendeesProvider(eventId));
    return Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: HyfaeTokens.space4,
        vertical: HyfaeTokens.space2,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(l10n.eventsAttendees, style: HyfaeText.label),
          const SizedBox(height: HyfaeTokens.space2),
          ...attendees.when(
            loading: () => const [Center(child: CircularProgressIndicator())],
            error: (error, _) => [Text(error.toString())],
            data: (items) {
              if (items.isEmpty) {
                return [Text(l10n.eventsNoAttendees, style: HyfaeText.caption)];
              }
              return [
                for (final attendee in items)
                  _AttendeeRow(
                    pubkey: attendee.pubkey,
                    status: attendee.status,
                  ),
              ];
            },
          ),
        ],
      ),
    );
  }
}

class _AttendeeRow extends ConsumerWidget {
  const _AttendeeRow({required this.pubkey, required this.status});

  final String pubkey;
  final String status;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    final profile = ref.watch(avatarAwareAuthorProvider(pubkey));
    final name = profile.name ?? npub.shortPubkey(pubkey);
    return ListTile(
      contentPadding: EdgeInsets.zero,
      dense: true,
      leading: AvatarWidget(
        radius: 16,
        name: profile.name,
        url: profile.avatarUrl,
        authorPubkey: pubkey,
      ),
      title: Text(name),
      trailing: Text(
        status == 'accepted' ? l10n.eventsJoined : l10n.eventsInterested,
        style: HyfaeText.caption,
      ),
    );
  }
}
