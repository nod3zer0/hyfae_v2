import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/ffi/hyfae_engine.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import '../models/local_event.dart';

final eventsProvider = FutureProvider.autoDispose
    .family<List<LocalEvent>, String>((ref, placeTag) async {
      final payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.calendarModule,
            operation: BackendEndpoints.calendarFeed,
            payload: {
              if (placeTag.trim().isNotEmpty) 'placeTag': placeTag.trim(),
              'limit': 50,
            },
            retries: 2,
          );
      return (payload['events'] as List? ?? const [])
          .whereType<Map>()
          .map((row) => LocalEvent.fromJson(row.cast<String, Object?>()))
          .where((event) => event.id.isNotEmpty)
          .toList(growable: false);
    });

final agendaProvider = FutureProvider.autoDispose<List<LocalEvent>>((
  ref,
) async {
  final payload = await ref
      .read(engineProvider)
      .query(
        module: BackendEndpoints.calendarModule,
        operation: BackendEndpoints.calendarAgenda,
        payload: const {'limit': 100},
        retries: 2,
      );
  return (payload['events'] as List? ?? const [])
      .whereType<Map>()
      .map((row) => LocalEvent.fromJson(row.cast<String, Object?>()))
      .where((event) => event.id.isNotEmpty)
      .toList(growable: false);
});

final eventDetailsProvider = FutureProvider.autoDispose
    .family<LocalEvent, String>((ref, eventId) async {
      final payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.calendarModule,
            operation: BackendEndpoints.calendarGet,
            payload: eventId.startsWith('31923:')
                ? {'coordinate': eventId}
                : {'eventId': eventId},
          );
      return LocalEvent.fromJson(
        (payload['event'] as Map).cast<String, Object?>(),
      );
    });

class EventService {
  static Future<LocalEvent> create(
    HyfaeEngine engine, {
    String? d,
    required String title,
    required String description,
    required String location,
    String? geohash,
    required String placeTag,
    required List<String> tags,
    required int start,
    int? end,
  }) async {
    final payload = await engine.query(
      module: BackendEndpoints.calendarModule,
      operation: BackendEndpoints.calendarCreate,
      payload: {
        if (d != null && d.isNotEmpty) 'd': d,
        'title': title.trim(),
        'description': description.trim(),
        if (location.trim().isNotEmpty) 'location': location.trim(),
        if (geohash != null && geohash.isNotEmpty) 'g': geohash,
        'placeTag': placeTag.trim(),
        if (tags.isNotEmpty) 'tags': tags,
        'start': start,
        if (end != null) 'end': end,
      },
    );
    return LocalEvent.fromJson(
      (payload['event'] as Map).cast<String, Object?>(),
    );
  }

  static Future<LocalEvent> rsvp(
    HyfaeEngine engine, {
    required String eventId,
    required String status,
  }) async {
    final payload = await engine.query(
      module: BackendEndpoints.calendarModule,
      operation: BackendEndpoints.calendarRsvp,
      payload: {'eventId': eventId, 'status': status},
    );
    return LocalEvent.fromJson(
      (payload['event'] as Map).cast<String, Object?>(),
    );
  }
}
