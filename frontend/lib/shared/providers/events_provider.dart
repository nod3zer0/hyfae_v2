import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/ffi/hyfae_engine.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import '../models/local_event.dart';
import '../models/post.dart';
import '../services/sync_service.dart';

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

class EventAttendee {
  const EventAttendee({
    required this.pubkey,
    required this.status,
    required this.createdAt,
  });
  factory EventAttendee.fromJson(Map<String, Object?> json) => EventAttendee(
    pubkey: json['pubkey']?.toString() ?? '',
    status: json['status']?.toString() ?? '',
    createdAt: (json['createdAt'] as num?)?.toInt() ?? 0,
  );
  final String pubkey;
  final String status;
  final int createdAt;
}

final attendeesProvider = FutureProvider.autoDispose
    .family<List<EventAttendee>, String>((ref, eventId) async {
      final payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.calendarModule,
            operation: BackendEndpoints.calendarAttendees,
            payload: {'eventId': eventId},
          );
      return (payload['attendees'] as List? ?? const [])
          .whereType<Map>()
          .map((row) => EventAttendee.fromJson(row.cast<String, Object?>()))
          .where((attendee) => attendee.pubkey.isNotEmpty)
          .toList(growable: false);
    });

class EventService {
  static Future<LocalEvent> create(
    HyfaeEngine engine, {
    String? d,
    required String title,
    required String description,
    List<MediaAttachment> media = const [],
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
        if (media.isNotEmpty)
          'media': media.map((attachment) => attachment.toJson()).toList(),
        if (location.trim().isNotEmpty) 'location': location.trim(),
        if (geohash != null && geohash.isNotEmpty) 'g': geohash,
        'placeTag': placeTag.trim(),
        if (tags.isNotEmpty) 'tags': tags,
        'start': start,
        if (end != null) 'end': end,
      },
    );
    final event = LocalEvent.fromJson(
      (payload['event'] as Map).cast<String, Object?>(),
    );
    await _syncOutbox(engine, event.id);
    return event;
  }

  static Future<void> _syncOutbox(HyfaeEngine engine, String eventId) async {
    try {
      final response = await engine.request(
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postGet,
        type: EngineOperationType.query,
        payload: {'postId': eventId},
      );
      final post = response.payload['post'];
      if (post is Map && post['note'] is Map) {
        await SyncService.outbox(engine, post['note'] as Map);
      }
    } catch (error) {
      debugPrint('calendar outbox sync failed: $error');
    }
  }

  static Future<bool> delete(HyfaeEngine engine, String eventId) async {
    final payload = await engine.query(
      module: BackendEndpoints.calendarModule,
      operation: BackendEndpoints.calendarDelete,
      payload: {'eventId': eventId},
    );
    return payload['deleted'] == true;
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
    final event = LocalEvent.fromJson(
      (payload['event'] as Map).cast<String, Object?>(),
    );
    await _syncOutbox(engine, event.id);
    return event;
  }
}
