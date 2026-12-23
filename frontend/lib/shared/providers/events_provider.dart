import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/ffi/hyfae_engine.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import '../models/local_event.dart';
import '../models/post.dart';
import 'session_data_cache.dart';
import '../services/sync_service.dart';

class EventFeedQuery {
  const EventFeedQuery({
    this.placeTag = '',
    this.nearGeohash = '',
    this.radiusMeters = 25000,
  });

  final String placeTag;
  final String nearGeohash;
  final int radiusMeters;

  @override
  bool operator ==(Object other) =>
      other is EventFeedQuery &&
      other.placeTag == placeTag &&
      other.nearGeohash == nearGeohash &&
      other.radiusMeters == radiusMeters;

  @override
  int get hashCode => Object.hash(placeTag, nearGeohash, radiusMeters);
}

void _refreshOnCalendarIngest(
  Ref ref,
  Future<void> Function() refresh, [
  String? target,
]) {
  final sub = ref.read(engineProvider).events.listen((event) {
    if (event.type != 'notification' ||
        event.module != BackendEndpoints.calendarModule ||
        event.operation != 'event.ingested') {
      return;
    }
    if (target != null) {
      final raw = event.payload;
      final inner = raw['payload'] is Map ? raw['payload'] as Map : raw;
      if (inner['eventId'] != target && inner['coordinate'] != target) return;
    }
    unawaited(refresh());
  });
  ref.onDispose(sub.cancel);
}

final eventsProvider = NotifierProvider.autoDispose
    .family<EventsController, AsyncValue<List<LocalEvent>>, EventFeedQuery>(
      EventsController.new,
    );

class EventsController extends SessionQueryController<List<LocalEvent>> {
  EventsController(this.query);

  final EventFeedQuery query;

  @override
  Object get cacheKey => ('calendar-feed', query);

  @override
  void onBuild() => _refreshOnCalendarIngest(ref, refresh);

  @override
  Future<List<LocalEvent>> fetch() async {
    final payload = await ref
        .read(engineProvider)
        .query(
          module: BackendEndpoints.calendarModule,
          operation: BackendEndpoints.calendarFeed,
          payload: {
            'askNetwork': true,
            if (query.placeTag.trim().isNotEmpty)
              'placeTag': query.placeTag.trim(),
            if (query.nearGeohash.isNotEmpty) 'nearGeohash': query.nearGeohash,
            if (query.nearGeohash.isNotEmpty)
              'radiusMeters': query.radiusMeters,
            'limit': 50,
          },
          retries: 2,
        );
    return (payload['events'] as List? ?? const [])
        .whereType<Map>()
        .map((row) => LocalEvent.fromJson(row.cast<String, Object?>()))
        .where((event) => event.id.isNotEmpty)
        .toList(growable: false);
  }
}

final agendaProvider =
    NotifierProvider.autoDispose<
      AgendaController,
      AsyncValue<List<LocalEvent>>
    >(AgendaController.new);

class AgendaController extends SessionQueryController<List<LocalEvent>> {
  @override
  Object get cacheKey => 'calendar-agenda';

  @override
  void onBuild() => _refreshOnCalendarIngest(ref, refresh);

  @override
  Future<List<LocalEvent>> fetch() async {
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
  }
}

final eventDetailsProvider = NotifierProvider.autoDispose
    .family<EventDetailsController, AsyncValue<LocalEvent>, String>(
      EventDetailsController.new,
    );

class EventDetailsController extends SessionQueryController<LocalEvent> {
  EventDetailsController(this.eventId);

  final String eventId;

  @override
  Object get cacheKey => ('calendar-event', eventId);

  @override
  LocalEvent? seedFromCache(SessionDataCache cache) {
    final LocalEvent? direct = super.seedFromCache(cache);
    if (direct != null) return direct;
    for (final MapEntry<Object, Object> entry in cache.entries) {
      final Object value = entry.value;
      if (value is! List<LocalEvent>) continue;
      for (final LocalEvent event in value) {
        if (event.id == eventId || event.coordinate == eventId) return event;
      }
    }
    return null;
  }

  @override
  void onBuild() => _refreshOnCalendarIngest(ref, refresh, eventId);

  @override
  Future<LocalEvent> fetch() async {
    final payload = await ref
        .read(engineProvider)
        .query(
          module: BackendEndpoints.calendarModule,
          operation: BackendEndpoints.calendarGet,
          payload: eventId.startsWith('31923:')
              ? {'coordinate': eventId, 'askNetwork': true}
              : {'eventId': eventId},
        );
    return LocalEvent.fromJson(
      (payload['event'] as Map).cast<String, Object?>(),
    );
  }
}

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

class ProximityAlert {
  const ProximityAlert({
    required this.id,
    required this.name,
    required this.geohash,
    required this.radiusMeters,
    required this.createdAt,
  });

  factory ProximityAlert.fromJson(Map<String, Object?> json) => ProximityAlert(
    id: json['id']?.toString() ?? '',
    name: json['name']?.toString() ?? '',
    geohash: json['geohash']?.toString() ?? '',
    radiusMeters: (json['radiusMeters'] as num?)?.toInt() ?? 0,
    createdAt: (json['createdAt'] as num?)?.toInt() ?? 0,
  );

  final String id;
  final String name;
  final String geohash;
  final int radiusMeters;
  final int createdAt;
}

final proximityAlertsProvider =
    FutureProvider.autoDispose<List<ProximityAlert>>((ref) async {
      final payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.calendarModule,
            operation: BackendEndpoints.calendarProximityAlerts,
            payload: const {},
            retries: 2,
          );
      return (payload['alerts'] as List? ?? const [])
          .whereType<Map>()
          .map((row) => ProximityAlert.fromJson(row.cast<String, Object?>()))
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

  static Future<ProximityAlert> setProximityAlert(
    HyfaeEngine engine, {
    String id = '',
    String name = '',
    required String geohash,
    required int radiusMeters,
  }) async {
    final payload = await engine.query(
      module: BackendEndpoints.calendarModule,
      operation: BackendEndpoints.calendarSetProximityAlert,
      payload: {
        if (id.isNotEmpty) 'id': id,
        if (name.trim().isNotEmpty) 'name': name.trim(),
        'geohash': geohash,
        'radiusMeters': radiusMeters,
      },
    );
    return ProximityAlert.fromJson(
      (payload['alert'] as Map).cast<String, Object?>(),
    );
  }

  static Future<void> deleteProximityAlert(
    HyfaeEngine engine,
    String id,
  ) async {
    await engine.command(
      module: BackendEndpoints.calendarModule,
      operation: BackendEndpoints.calendarDeleteProximityAlert,
      payload: {'id': id},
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
    final event = LocalEvent.fromJson(
      (payload['event'] as Map).cast<String, Object?>(),
    );
    await _syncOutbox(engine, event.id);
    return event;
  }
}
