import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/local_event.dart';
import '../../shared/providers/events_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/copyable_error_text.dart';
import '../../shared/widgets/data_refresh_button.dart';
import 'agenda_screen.dart';
import 'calendar_screen.dart';
import 'event_card.dart';
import 'event_create_screen.dart';
import 'event_details_screen.dart';
import 'events_map_screen.dart';
import 'location_picker_screen.dart';
import 'location_provider.dart';
import 'proximity_alerts_screen.dart';

class EventsScreen extends ConsumerStatefulWidget {
  const EventsScreen({super.key});

  @override
  ConsumerState<EventsScreen> createState() => _EventsScreenState();
}

class _EventsScreenState extends ConsumerState<EventsScreen> {
  final _placeController = TextEditingController();
  String _place = '';
  String _nearGeohash = '';
  int _radiusMeters = 25000;
  int _index = 0;

  EventFeedQuery get _query => EventFeedQuery(
    placeTag: _place,
    nearGeohash: _nearGeohash,
    radiusMeters: _radiusMeters,
  );

  @override
  void dispose() {
    _placeController.dispose();
    super.dispose();
  }

  Future<void> _useMyLocation() async {
    try {
      final point = await ref.read(currentLocationProvider)();
      if (mounted) {
        setState(
          () =>
              _nearGeohash = encodeGeohash(point.latitude, point.longitude, 5),
        );
      }
    } catch (error) {
      if (mounted) {
        ScaffoldMessenger.of(
          context,
        ).showSnackBar(SnackBar(content: Text(error.toString())));
      }
    }
  }

  Future<void> _chooseLocation() async {
    final selection = await Navigator.of(context).push<EventLocationSelection>(
      MaterialPageRoute(builder: (_) => const LocationPickerScreen()),
    );
    if (selection != null && mounted) {
      setState(() => _nearGeohash = selection.geohash);
    }
  }

  Future<void> _create() async {
    final created = await Navigator.of(
      context,
    ).push<bool>(MaterialPageRoute(builder: (_) => const EventCreateScreen()));
    if (created == true && mounted) {
      ref.invalidate(eventsProvider);
      ref.invalidate(agendaProvider);
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(AppLocalizations.of(context).eventCreated)),
      );
    }
  }

  Future<void> _refreshVisibleEvents() {
    return switch (_index) {
      0 => ref.read(eventsProvider(_query).notifier).refresh(),
      1 || 2 => ref.read(agendaProvider.notifier).refresh(),
      _ =>
        ref
            .read(eventsProvider(EventFeedQuery(placeTag: _place)).notifier)
            .refresh(),
    };
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.eventsTitle),
        actions: [
          DataRefreshButton(onRefresh: _refreshVisibleEvents),
          IconButton(
            tooltip: l10n.eventsProximityAlerts,
            icon: const Icon(Icons.notifications_active_outlined),
            onPressed: () => Navigator.of(context).push(
              MaterialPageRoute<void>(
                builder: (_) => const ProximityAlertsScreen(),
              ),
            ),
          ),
        ],
      ),
      body: Column(
        children: [
          if (_index == 0 || _index == 3)
            Padding(
              padding: const EdgeInsets.all(HyfaeTokens.space3),
              child: Column(
                children: [
                  TextField(
                    controller: _placeController,
                    decoration: InputDecoration(
                      hintText: l10n.eventsPlaceHint,
                      prefixIcon: const Icon(Icons.place_outlined),
                      suffixIcon: IconButton(
                        tooltip: l10n.eventsApplyPlace,
                        icon: const Icon(Icons.arrow_forward),
                        onPressed: () => setState(
                          () => _place = _placeController.text.trim(),
                        ),
                      ),
                    ),
                    onSubmitted: (value) =>
                        setState(() => _place = value.trim()),
                  ),
                  if (_index == 0) ...[
                    const SizedBox(height: HyfaeTokens.space2),
                    Wrap(
                      spacing: HyfaeTokens.space2,
                      runSpacing: HyfaeTokens.space1,
                      crossAxisAlignment: WrapCrossAlignment.center,
                      children: [
                        OutlinedButton.icon(
                          onPressed: _useMyLocation,
                          icon: const Icon(Icons.my_location, size: 18),
                          label: Text(l10n.eventsUseMyLocation),
                        ),
                        OutlinedButton.icon(
                          onPressed: _chooseLocation,
                          icon: const Icon(Icons.map_outlined, size: 18),
                          label: Text(l10n.eventsChooseLocation),
                        ),
                        DropdownButton<int>(
                          value: _radiusMeters,
                          items: [
                            for (final km in [1, 5, 25, 100, 250])
                              DropdownMenuItem(
                                value: km * 1000,
                                child: Text(l10n.eventsRadiusKm(km)),
                              ),
                          ],
                          onChanged: (value) => setState(
                            () => _radiusMeters = value ?? _radiusMeters,
                          ),
                        ),
                        if (_nearGeohash.isNotEmpty) ...[
                          InputChip(
                            label: Text(_nearGeohash),
                            onDeleted: () => setState(() => _nearGeohash = ''),
                          ),
                          ActionChip(
                            avatar: const Icon(
                              Icons.notifications_active_outlined,
                              size: 18,
                            ),
                            label: Text(l10n.eventsCreateProximityAlert),
                            onPressed: () => Navigator.of(context).push<void>(
                              MaterialPageRoute(
                                builder: (_) => ProximityAlertEditScreen(
                                  initialGeohash: _nearGeohash,
                                  initialRadiusMeters: _radiusMeters,
                                ),
                              ),
                            ),
                          ),
                        ],
                      ],
                    ),
                  ],
                ],
              ),
            ),
          Expanded(
            child: switch (_index) {
              0 => _discover(),
              1 => const AgendaScreen(),
              2 => const CalendarScreen(),
              _ => EventsMapScreen(key: ValueKey(_place), placeTag: _place),
            },
          ),
        ],
      ),
      bottomNavigationBar: NavigationBar(
        selectedIndex: _index,
        onDestinationSelected: (index) => setState(() => _index = index),
        destinations: [
          NavigationDestination(
            icon: const Icon(Icons.travel_explore),
            label: l10n.eventsDiscover,
          ),
          NavigationDestination(
            icon: const Icon(Icons.view_agenda_outlined),
            label: l10n.eventsAgenda,
          ),
          NavigationDestination(
            icon: const Icon(Icons.calendar_month),
            label: l10n.eventsCalendar,
          ),
          NavigationDestination(
            icon: const Icon(Icons.map_outlined),
            label: l10n.eventsMap,
          ),
        ],
      ),
      floatingActionButton: FloatingActionButton.extended(
        onPressed: _create,
        icon: const Icon(Icons.add),
        label: Text(l10n.eventCreateTitle),
      ),
    );
  }

  Widget _discover() {
    final events = ref.watch(eventsProvider(_query));
    return events.when(
      skipError: events.hasValue,
      loading: () => const Center(child: CircularProgressIndicator()),
      error: (error, _) => Center(child: CopyableErrorText(error.toString())),
      data: (items) {
        if (items.isEmpty) {
          return Center(child: Text(AppLocalizations.of(context).eventsEmpty));
        }
        return RefreshIndicator(
          onRefresh: () => ref.read(eventsProvider(_query).notifier).refresh(),
          child: ListView.builder(
            physics: const AlwaysScrollableScrollPhysics(),
            itemCount: items.length,
            itemBuilder: (context, index) {
              final LocalEvent event = items[index];
              return EventCard(
                event: event,
                onOpen: () => Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    builder: (_) => EventDetailsScreen(eventId: event.id),
                  ),
                ),
              );
            },
          ),
        );
      },
    );
  }
}
