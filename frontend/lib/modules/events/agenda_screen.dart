import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/events_provider.dart';
import '../../shared/widgets/copyable_error_text.dart';
import '../../src/core/identity/identity_provider.dart';
import 'event_card.dart';
import 'event_create_screen.dart';
import 'event_delete.dart';
import 'event_details_screen.dart';

class AgendaScreen extends ConsumerWidget {
  const AgendaScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    final events = ref.watch(agendaProvider);
    final self = ref.watch(identityProvider).value?['pubkey'] as String?;
    return events.when(
      loading: () => const Center(child: CircularProgressIndicator()),
      error: (error, _) => Center(child: CopyableErrorText(error.toString())),
      data: (items) {
        if (items.isEmpty) return Center(child: Text(l10n.agendaEmpty));
        return RefreshIndicator(
          onRefresh: () async {
            ref.invalidate(agendaProvider);
            await ref.read(agendaProvider.future);
          },
          child: ListView.builder(
            physics: const AlwaysScrollableScrollPhysics(),
            itemCount: items.length,
            itemBuilder: (context, index) {
              final event = items[index];
              final own = event.author == self;
              final role = own
                  ? l10n.eventOrganizing
                  : event.ownStatus == 'accepted'
                  ? l10n.eventsJoined
                  : l10n.eventsInterested;
              return EventCard(
                event: event,
                roleLabel: role,
                onEdit: own
                    ? () async {
                        await Navigator.of(context).push<bool>(
                          MaterialPageRoute(
                            builder: (_) =>
                                EventCreateScreen(initialEvent: event),
                          ),
                        );
                        ref.invalidate(agendaProvider);
                      }
                    : null,
                onOpen: () => Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    builder: (_) => EventDetailsScreen(eventId: event.id),
                  ),
                ),
                onDelete: own
                    ? () async {
                        await deleteEventWithConfirmation(context, ref, event);
                        ref.invalidate(agendaProvider);
                      }
                    : null,
              );
            },
          ),
        );
      },
    );
  }
}
