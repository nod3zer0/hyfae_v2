import 'package:flutter/material.dart';
import 'package:flutter_map/flutter_map.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:latlong2/latlong.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/models/local_event.dart';
import '../../shared/providers/events_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/copyable_error_text.dart';
import 'event_details_screen.dart';
import 'location_provider.dart';

class EventsMapScreen extends ConsumerStatefulWidget {
  const EventsMapScreen({
    super.key,
    required this.placeTag,
    this.initialGeohash = '',
  });

  final String placeTag;
  final String initialGeohash;

  @override
  ConsumerState<EventsMapScreen> createState() => _EventsMapScreenState();
}

class _EventsMapScreenState extends ConsumerState<EventsMapScreen> {
  @override
  void initState() {
    super.initState();
    BuiltInMapCachingProvider.getOrCreateInstance(
      overrideFreshAge: const Duration(days: 7),
    );
  }

  void _openNearest(LatLng point, List<LocalEvent> events) {
    const distance = Distance();
    LocalEvent? nearest;
    var nearestMeters = double.infinity;
    for (final event in events) {
      final meters = distance(point, decodeGeohash(event.geohash));
      if (meters < nearestMeters) {
        nearestMeters = meters;
        nearest = event;
      }
    }
    if (nearest == null || nearestMeters > 50000) return;
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => EventDetailsScreen(eventId: nearest!.id),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final events = ref.watch(
      eventsProvider(EventFeedQuery(placeTag: widget.placeTag)),
    );
    return events.when(
      skipError: events.hasValue,
      loading: () => const Center(child: CircularProgressIndicator()),
      error: (error, _) => Center(child: CopyableErrorText(error.toString())),
      data: (items) {
        final mappable = items
            .where((event) => event.geohash.isNotEmpty)
            .toList();
        if (mappable.isEmpty) {
          return Center(
            child: Text(AppLocalizations.of(context).eventsMapEmpty),
          );
        }
        final first = mappable.first;
        final initialGeohash =
            mappable.any((event) => event.geohash == widget.initialGeohash)
            ? widget.initialGeohash
            : first.geohash;
        return FlutterMap(
          options: MapOptions(
            initialCenter: decodeGeohash(initialGeohash),
            initialZoom: widget.initialGeohash.isEmpty ? 11 : 13,
            onTap: (_, point) => _openNearest(point, mappable),
          ),
          children: [
            TileLayer(
              urlTemplate: 'https://tile.openstreetmap.org/{z}/{x}/{y}.png',
              userAgentPackageName: 'hyfae',
              tileProvider: NetworkTileProvider(),
            ),
            MarkerLayer(
              markers: [
                for (final event in mappable)
                  Marker(
                    point: decodeGeohash(event.geohash),
                    width: 42,
                    height: 42,
                    child: GestureDetector(
                      onTap: () => Navigator.of(context).push(
                        MaterialPageRoute<void>(
                          builder: (_) => EventDetailsScreen(eventId: event.id),
                        ),
                      ),
                      child: Tooltip(
                        message: event.title,
                        child: const Icon(
                          Icons.event,
                          size: 34,
                          color: HyfaeTokens.accent,
                        ),
                      ),
                    ),
                  ),
              ],
            ),
            SafeArea(
              child: ExpandableAttributionLayer(
                alignment: Alignment.bottomLeft,
                initialExpansionDuration: null,
                forceInitialExpansionDurationElapse: false,
                expandedBuilder: (_) =>
                    const Text('© OpenStreetMap contributors'),
              ),
            ),
          ],
        );
      },
    );
  }
}
