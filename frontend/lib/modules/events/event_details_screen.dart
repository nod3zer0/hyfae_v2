import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/events_provider.dart';
import '../../shared/widgets/copyable_error_text.dart';
import '../../shared/providers/comment_thread_provider.dart';
import '../../shared/widgets/comment_thread_widget.dart';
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
        data: (value) => ListView(
          padding: const EdgeInsets.only(bottom: 16),
          children: [
            EventCard(event: value),
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 16),
              child: CommentThreadWidget(
                root: CommentRoot(
                  eventId: value.id,
                  kind: 31923,
                  authorPub: value.author,
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
