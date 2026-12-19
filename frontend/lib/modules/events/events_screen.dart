import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/local_event.dart';
import '../../shared/providers/events_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/copyable_error_text.dart';
import 'event_card.dart';
import 'event_create_screen.dart';
import 'event_details_screen.dart';

class EventsScreen extends ConsumerStatefulWidget {
  const EventsScreen({super.key});

  @override
  ConsumerState<EventsScreen> createState() => _EventsScreenState();
}

class _EventsScreenState extends ConsumerState<EventsScreen> {
  final _placeController = TextEditingController();
  String _place = '';

  @override
  void dispose() {
    _placeController.dispose();
    super.dispose();
  }

  Future<void> _create() async {
    final created = await Navigator.of(
      context,
    ).push<bool>(MaterialPageRoute(builder: (_) => const EventCreateScreen()));
    if (created == true && mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(AppLocalizations.of(context).eventCreated)),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final events = ref.watch(eventsProvider(_place));
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.eventsTitle),
        actions: [
          IconButton(
            tooltip: l10n.eventCreateTitle,
            onPressed: _create,
            icon: const Icon(Icons.add),
          ),
        ],
      ),
      body: Column(
        children: [
          Padding(
            padding: const EdgeInsets.all(HyfaeTokens.space3),
            child: TextField(
              controller: _placeController,
              decoration: InputDecoration(
                hintText: l10n.eventsPlaceHint,
                prefixIcon: const Icon(Icons.place_outlined),
                suffixIcon: IconButton(
                  tooltip: l10n.eventsApplyPlace,
                  icon: const Icon(Icons.arrow_forward),
                  onPressed: () =>
                      setState(() => _place = _placeController.text.trim()),
                ),
              ),
              onSubmitted: (value) => setState(() => _place = value.trim()),
            ),
          ),
          Expanded(
            child: events.when(
              loading: () => const Center(child: CircularProgressIndicator()),
              error: (error, _) =>
                  Center(child: CopyableErrorText(error.toString())),
              data: (items) {
                if (items.isEmpty) {
                  return Center(child: Text(l10n.eventsEmpty));
                }
                return RefreshIndicator(
                  onRefresh: () async {
                    ref.invalidate(eventsProvider(_place));
                    await ref.read(eventsProvider(_place).future);
                  },
                  child: ListView.builder(
                    physics: const AlwaysScrollableScrollPhysics(),
                    itemCount: items.length,
                    itemBuilder: (context, index) {
                      final LocalEvent event = items[index];
                      return EventCard(
                        event: event,
                        onOpen: () => Navigator.of(context).push(
                          MaterialPageRoute<void>(
                            builder: (_) =>
                                EventDetailsScreen(eventId: event.id),
                          ),
                        ),
                      );
                    },
                  ),
                );
              },
            ),
          ),
        ],
      ),
    );
  }
}
