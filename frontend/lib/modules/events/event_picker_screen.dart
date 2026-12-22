import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/local_event.dart';
import '../../shared/providers/events_provider.dart';
import '../../shared/widgets/copyable_error_text.dart';
import 'event_time.dart';

class EventPickerScreen extends ConsumerWidget {
  const EventPickerScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final events = ref.watch(eventsProvider(const EventFeedQuery()));
    return Scaffold(
      appBar: AppBar(
        title: Text(AppLocalizations.of(context).composeMentionEvent),
      ),
      body: events.when(
        skipError: events.hasValue,
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => Center(child: CopyableErrorText(error.toString())),
        data: (items) => items.isEmpty
            ? Center(child: Text(AppLocalizations.of(context).eventsEmpty))
            : ListView.builder(
                itemCount: items.length,
                itemBuilder: (context, index) {
                  final LocalEvent event = items[index];
                  return ListTile(
                    leading: const Icon(Icons.event),
                    title: Text(event.title),
                    subtitle: Text(formatLocalEventTime(context, event)),
                    onTap: () => Navigator.of(context).pop(event),
                  );
                },
              ),
      ),
    );
  }
}
