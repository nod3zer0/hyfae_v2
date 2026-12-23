import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/local_event.dart';
import '../../shared/providers/events_provider.dart';
import '../../shared/widgets/copyable_error_text.dart';
import '../feed/post_screen.dart';
import 'attendee_list.dart';
import 'event_card.dart';

class EventDetailsScreen extends ConsumerWidget {
  const EventDetailsScreen({super.key, required this.eventId});

  final String eventId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final event = ref.watch(eventDetailsProvider(eventId));
    return event.when(
      skipError: event.hasValue,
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

class _EventRoot extends StatelessWidget {
  const _EventRoot({required this.event});

  final LocalEvent event;

  @override
  Widget build(BuildContext context) {
    return Column(
      children: [
        EventCard(
          event: event,
          onDeleted: () {
            if (context.mounted) Navigator.of(context).pop();
          },
        ),
        AttendeeList(eventId: event.id),
      ],
    );
  }
}
