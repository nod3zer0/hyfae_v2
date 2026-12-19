import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/events_provider.dart';
import '../../shared/widgets/copyable_error_text.dart';
import 'event_card.dart';

class EventDetailsScreen extends ConsumerWidget {
  const EventDetailsScreen({super.key, required this.eventId});

  final String eventId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final event = ref.watch(eventDetailsProvider(eventId));
    return Scaffold(
      appBar: AppBar(
        title: Text(AppLocalizations.of(context).eventDetailsTitle),
      ),
      body: event.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => Center(child: CopyableErrorText(error.toString())),
        data: (value) => ListView(children: [EventCard(event: value)]),
      ),
    );
  }
}
