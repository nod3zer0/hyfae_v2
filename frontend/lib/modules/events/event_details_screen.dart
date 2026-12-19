import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/local_event.dart';
import '../../shared/providers/events_provider.dart';
import '../../shared/widgets/copyable_error_text.dart';
import '../../src/core/identity/identity_provider.dart';
import '../feed/post_screen.dart';
import 'attendee_list.dart';
import 'event_card.dart';
import 'event_delete.dart';

class EventDetailsScreen extends ConsumerWidget {
  const EventDetailsScreen({super.key, required this.eventId});

  final String eventId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final event = ref.watch(eventDetailsProvider(eventId));
    return event.when(
      loading: () =>
          const Scaffold(body: Center(child: CircularProgressIndicator())),
      error: (error, _) => Scaffold(
        appBar: AppBar(
          title: Text(AppLocalizations.of(context).eventDetailsTitle),
        ),
        body: Center(child: CopyableErrorText(error.toString())),
      ),
      data: (value) => PostScreen(
        postId: value.id,
        rootHeader: _EventRoot(event: value),
      ),
    );
  }
}

class _EventRoot extends ConsumerWidget {
  const _EventRoot({required this.event});

  final LocalEvent event;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final self = ref.watch(identityProvider).value?['pubkey'] as String?;
    final own = self != null && event.author == self;
    return Column(
      children: [
        EventCard(
          event: event,
          onDelete: own
              ? () async {
                  final deleted = await deleteEventWithConfirmation(
                    context,
                    ref,
                    event,
                  );
                  if (deleted && context.mounted) {
                    Navigator.of(context).pop();
                  }
                }
              : null,
        ),
        AttendeeList(eventId: event.id),
      ],
    );
  }
}
