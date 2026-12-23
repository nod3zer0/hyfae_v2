import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/providers/events_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/copyable_error_text.dart';
import 'event_details_screen.dart';
import 'event_time.dart';

class EventMentionCard extends ConsumerWidget {
  const EventMentionCard({super.key, required this.coordinate});

  final String coordinate;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final event = ref.watch(eventDetailsProvider(coordinate));
    return event.when(
      skipError: event.hasValue,
      loading: () => const Padding(
        padding: EdgeInsets.symmetric(vertical: 8),
        child: SizedBox(
          width: 18,
          height: 18,
          child: CircularProgressIndicator(strokeWidth: 2),
        ),
      ),
      error: (error, _) => CopyableErrorText(error.toString()),
      data: (value) => Padding(
        padding: const EdgeInsets.only(bottom: 8),
        child: InkWell(
          onTap: () => Navigator.of(context).push(
            MaterialPageRoute<void>(
              builder: (_) => EventDetailsScreen(eventId: coordinate),
            ),
          ),
          child: Container(
            padding: const EdgeInsets.all(HyfaeTokens.space3),
            decoration: BoxDecoration(
              color: HyfaeTokens.surface,
              borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
            ),
            child: Row(
              children: [
                const Icon(Icons.event_available, color: HyfaeTokens.accent),
                const SizedBox(width: HyfaeTokens.space2),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(value.title, style: HyfaeText.label),
                      Text(
                        formatLocalEventTime(context, value),
                        style: HyfaeText.caption,
                      ),
                    ],
                  ),
                ),
                const Icon(Icons.chevron_right),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
