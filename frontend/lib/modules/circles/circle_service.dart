import 'dart:convert' show base64Encode;
import 'dart:typed_data' show Uint8List;

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../shared/engine/engine_helper.dart';
import '../../src/core/ffi/hyfae_engine.dart' show HyfaeEngine;
import 'circle_models.dart';

/// The circle and sync module ops, typed. Every call site below goes
/// through [engineProvider]; the service holds no state, so tests script
/// the engine's answers directly.
///
/// Streams and record payloads live here too: the `local-groups` stream
/// name and its {name, members} payload are this module's contract with
/// the sync plane, and a literal in one place is the only spelling the
/// conformance can see.

/// The sync stream device-local groups ride. Record payload is
/// {name, members:[pubkey]}; deletion is a tombstone record.
const String localGroupsStream = 'local-groups';

/// The circleId prefix the backend routes local-post media lookups by.
/// A local group's media reads as `local:<groupId>` with the same media
/// op a shared circle uses.
String localMediaCircleId(String groupId) => 'local:$groupId';

class CircleService {
  const CircleService(this.ref);

  final Ref ref;

  HyfaeEngine get _engine => ref.read(engineProvider);

  // ── shared circles ──────────────────────────────────────────────────

  Future<CircleInfo> create({
    required String name,
    required List<String> members,
    required bool publicMailbox,
  }) async {
    final payload = await _engine.query(
      module: BackendEndpoints.circleModule,
      operation: BackendEndpoints.circleCreate,
      payload: <String, Object?>{
        'name': name,
        'members': members,
        'publicMailbox': publicMailbox,
      },
      // A create signs a whole roster history; no premature timeout.
      timeout: const Duration(seconds: 30),
    );
    return CircleInfo.fromJson(
      ((payload['circle'] as Map?) ?? const {}).cast<String, Object?>(),
    );
  }

  Future<List<CircleInfo>> list() async {
    final payload = await _engine.query(
      module: BackendEndpoints.circleModule,
      operation: BackendEndpoints.circleList,
      payload: const <String, Object?>{},
      // OPFS congestion family: an idempotent read, retried.
      retries: 2,
    );
    return (payload['circles'] as List? ?? const [])
        .whereType<Map>()
        .map((row) => CircleInfo.fromJson(row.cast<String, Object?>()))
        .toList(growable: false);
  }

  Future<CircleInfo> addMember({
    required String circleId,
    required String pubkey,
  }) => _mutate(BackendEndpoints.circleAddMember, circleId, pubkey);

  Future<CircleInfo> removeMember({
    required String circleId,
    required String pubkey,
  }) => _mutate(BackendEndpoints.circleRemoveMember, circleId, pubkey);

  Future<CircleInfo> _mutate(
    String operation,
    String circleId,
    String pubkey,
  ) async {
    final payload = await _engine.query(
      module: BackendEndpoints.circleModule,
      operation: operation,
      payload: <String, Object?>{'circleId': circleId, 'pubkey': pubkey},
      timeout: const Duration(seconds: 30),
    );
    return CircleInfo.fromJson(
      ((payload['circle'] as Map?) ?? const {}).cast<String, Object?>(),
    );
  }

  Future<CirclePost> post({
    required String circleId,
    required String content,
    List<String> tags = const [],
    List<CircleMediaDescriptor> media = const [],
    String lang = '',
    List<CircleTranslation> translations = const [],
    List<String> mentionPubkeys = const [],
    String geohash = '',
    String eventCoordinate = '',
    String quoteId = '',
    String repostOf = '',
    String parentId = '',
  }) async {
    final payload = await _engine.query(
      module: BackendEndpoints.circleModule,
      operation: BackendEndpoints.circlePost,
      payload: <String, Object?>{
        'circleId': circleId,
        'content': content,
        if (tags.isNotEmpty) 'tags': tags,
        if (media.isNotEmpty)
          'media': [for (final descriptor in media) descriptor.toJson()],
        if (lang.isNotEmpty) 'lang': lang,
        if (translations.isNotEmpty)
          'translations': [for (final row in translations) row.toJson()],
        if (mentionPubkeys.isNotEmpty) 'mentionPubkeys': mentionPubkeys,
        if (geohash.isNotEmpty) 'geohash': geohash,
        if (eventCoordinate.isNotEmpty) 'eventCoordinate': eventCoordinate,
        if (quoteId.isNotEmpty) 'quoteId': quoteId,
        if (repostOf.isNotEmpty) 'repostOf': repostOf,
        if (parentId.isNotEmpty) 'parentId': parentId,
      },
      timeout: const Duration(seconds: 30),
    );
    return CirclePost.fromJson(
      ((payload['post'] as Map?) ?? const {}).cast<String, Object?>(),
    );
  }

  Future<CirclePost> comment({
    required String circleId,
    required String parentId,
    required String content,
    List<String> tags = const [],
    List<CircleMediaDescriptor> media = const [],
    String lang = '',
    List<CircleTranslation> translations = const [],
    List<String> mentionPubkeys = const [],
    String geohash = '',
    String eventCoordinate = '',
  }) async {
    final payload = await _engine.query(
      module: BackendEndpoints.circleModule,
      operation: BackendEndpoints.circleComment,
      payload: <String, Object?>{
        'circleId': circleId,
        'parentId': parentId,
        'content': content,
        if (tags.isNotEmpty) 'tags': tags,
        if (media.isNotEmpty)
          'media': [for (final descriptor in media) descriptor.toJson()],
        if (lang.isNotEmpty) 'lang': lang,
        if (translations.isNotEmpty)
          'translations': [for (final row in translations) row.toJson()],
        if (mentionPubkeys.isNotEmpty) 'mentionPubkeys': mentionPubkeys,
        if (geohash.isNotEmpty) 'geohash': geohash,
        if (eventCoordinate.isNotEmpty) 'eventCoordinate': eventCoordinate,
      },
      timeout: const Duration(seconds: 30),
    );
    return CirclePost.fromJson(
      ((payload['post'] as Map?) ?? const {}).cast<String, Object?>(),
    );
  }

  Future<CirclePost> boost({
    required String circleId,
    required String postId,
    String content = '',
    List<String> tags = const [],
    List<CircleMediaDescriptor> media = const [],
    String lang = '',
    List<CircleTranslation> translations = const [],
    List<String> mentionPubkeys = const [],
    String geohash = '',
    String eventCoordinate = '',
  }) async {
    final payload = await _engine.query(
      module: BackendEndpoints.circleModule,
      operation: BackendEndpoints.circleBoost,
      payload: <String, Object?>{
        'circleId': circleId,
        'postId': postId,
        'content': content,
        if (tags.isNotEmpty) 'tags': tags,
        if (media.isNotEmpty)
          'media': [for (final descriptor in media) descriptor.toJson()],
        if (lang.isNotEmpty) 'lang': lang,
        if (translations.isNotEmpty)
          'translations': [for (final row in translations) row.toJson()],
        if (mentionPubkeys.isNotEmpty) 'mentionPubkeys': mentionPubkeys,
        if (geohash.isNotEmpty) 'geohash': geohash,
        if (eventCoordinate.isNotEmpty) 'eventCoordinate': eventCoordinate,
      },
      timeout: const Duration(seconds: 30),
    );
    return CirclePost.fromJson(
      ((payload['post'] as Map?) ?? const {}).cast<String, Object?>(),
    );
  }

  Future<CircleRatingSummary> rate({
    required String circleId,
    required String postId,
    required double agreement,
    required double quality,
  }) async {
    final payload = await _engine.query(
      module: BackendEndpoints.circleModule,
      operation: BackendEndpoints.circleRate,
      payload: <String, Object?>{
        'circleId': circleId,
        'postId': postId,
        'agreement': agreement,
        'quality': quality,
      },
      timeout: const Duration(seconds: 30),
    );
    return CircleRatingSummary.fromJson(payload);
  }

  Future<List<CirclePost>> feed({
    required String circleId,
    int limit = 50,
  }) async {
    final payload = await _engine.query(
      module: BackendEndpoints.circleModule,
      operation: BackendEndpoints.circleFeed,
      payload: <String, Object?>{'circleId': circleId, 'limit': limit},
      retries: 2,
    );
    return (payload['posts'] as List? ?? const [])
        .whereType<Map>()
        .map((row) => CirclePost.fromJson(row.cast<String, Object?>()))
        .toList(growable: false);
  }

  /// Encrypts and stores one media blob for a shared circle. Takes raw
  /// bytes (the only shape a composer has) and lets the backend stage
  /// them; plaintext never rides a public op.
  Future<CircleMediaDescriptor> putMedia({
    required String circleId,
    required Uint8ListBytes bytes,
    required String mimeType,
    required String name,
    int width = 0,
    int height = 0,
  }) async {
    final payload = await _engine.query(
      module: BackendEndpoints.circleModule,
      operation: BackendEndpoints.circlePutMedia,
      payload: <String, Object?>{
        'circleId': circleId,
        'dataBase64': bytes.base64,
        'mimeType': mimeType,
        'name': name,
        if (width > 0) 'width': width,
        if (height > 0) 'height': height,
      },
      timeout: const Duration(seconds: 60),
    );
    return CircleMediaDescriptor.fromJson(
      ((payload['descriptor'] as Map?) ?? const {}).cast<String, Object?>(),
    );
  }

  /// Decrypts one media blob for an authorized member. Address by cid
  /// when the descriptor carries one, ciphertext sha256 otherwise.
  Future<Map<String, Object?>> media({
    required String circleId,
    required CircleMediaDescriptor descriptor,
  }) {
    return _engine.query(
      module: BackendEndpoints.circleModule,
      operation: BackendEndpoints.circleMedia,
      payload: descriptor.addressFor(circleId),
      timeout: const Duration(seconds: 30),
      retries: 2,
    );
  }

  // ── local posts ─────────────────────────────────────────────────────

  /// Publishes to a local group's recipients. [media] entries are raw
  /// bytes only: the backend encrypts each attachment under its own
  /// per-media key before anything is stored, and the key travels
  /// inside the encrypted post payload — never a public media.put.
  Future<CirclePost> publishLocal({
    required String groupId,
    required String groupName,
    required List<String> recipients,
    required String content,
    List<String> tags = const [],
    List<LocalMediaInput> media = const [],
    String lang = '',
    List<CircleTranslation> translations = const [],
    List<String> mentionPubkeys = const [],
    String geohash = '',
    String eventCoordinate = '',
    String quoteId = '',
    String repostOf = '',
  }) async {
    final payload = await _engine.query(
      module: BackendEndpoints.circleModule,
      operation: BackendEndpoints.circlePublishLocal,
      payload: <String, Object?>{
        'groupId': groupId,
        'groupName': groupName,
        'recipients': recipients,
        'content': content,
        if (tags.isNotEmpty) 'tags': tags,
        if (lang.isNotEmpty) 'lang': lang,
        if (translations.isNotEmpty)
          'translations': [for (final row in translations) row.toJson()],
        if (mentionPubkeys.isNotEmpty) 'mentionPubkeys': mentionPubkeys,
        if (geohash.isNotEmpty) 'geohash': geohash,
        if (eventCoordinate.isNotEmpty) 'eventCoordinate': eventCoordinate,
        if (quoteId.isNotEmpty) 'quoteId': quoteId,
        if (repostOf.isNotEmpty) 'repostOf': repostOf,
        if (media.isNotEmpty)
          'media': [
            for (final input in media)
              <String, Object?>{
                'dataBase64': input.base64,
                'name': input.name,
                if (input.mimeType.isNotEmpty) 'mimeType': input.mimeType,
                if (input.width > 0) 'width': input.width,
                if (input.height > 0) 'height': input.height,
              },
          ],
      },
      timeout: const Duration(seconds: 60),
    );
    return CirclePost.fromJson(
      ((payload['post'] as Map?) ?? const {}).cast<String, Object?>(),
    );
  }

  Future<List<LocalPost>> localFeed({
    String groupId = '',
    int limit = 50,
  }) async {
    final payload = await _engine.query(
      module: BackendEndpoints.circleModule,
      operation: BackendEndpoints.circleLocalFeed,
      payload: <String, Object?>{
        if (groupId.isNotEmpty) 'groupId': groupId,
        'limit': limit,
      },
      retries: 2,
    );
    return (payload['posts'] as List? ?? const [])
        .whereType<Map>()
        .map((row) => LocalPost.fromJson(row.cast<String, Object?>()))
        .toList(growable: false);
  }

  // ── device-local groups (the shared sync plane) ─────────────────────

  Future<List<LocalGroup>> localGroups() async {
    final records = await _localRecords(conflicts: false);
    return [for (final record in records) LocalGroup.fromRecord(record)]
        .where((group) => !group.deleted && group.recordId.isNotEmpty)
        .toList(growable: false);
  }

  Future<List<LocalGroupConflict>> localGroupConflicts() async {
    final records = await _localRecords(conflicts: true);
    return [for (final record in records) LocalGroupConflict.fromJson(record)];
  }

  Future<List<Map<String, Object?>>> _localRecords({
    required bool conflicts,
  }) async {
    final payload = await _engine.query(
      module: BackendEndpoints.syncModule,
      operation: BackendEndpoints.syncList,
      payload: <String, Object?>{'stream': localGroupsStream},
      retries: 2,
    );
    return (payload[conflicts ? 'conflicts' : 'records'] as List? ?? const [])
        .whereType<Map>()
        .map((row) => row.cast<String, Object?>())
        .toList(growable: false);
  }

  /// Creates or updates one local group. The engine assigns the
  /// revision when none is carried, so an edit never has to read first.
  Future<LocalGroup> upsertLocalGroup({
    required String recordId,
    required String name,
    required List<String> members,
    String trustTag = '',
    double minimumTrust = 0.5,
    int? revision,
  }) async {
    final payload = await _engine.query(
      module: BackendEndpoints.syncModule,
      operation: BackendEndpoints.syncUpsert,
      payload: <String, Object?>{
        'stream': localGroupsStream,
        'recordId': recordId,
        'payload': <String, Object?>{
          'name': name,
          'members': members,
          if (trustTag.isNotEmpty) 'trustTag': trustTag,
          if (trustTag.isNotEmpty) 'minimumTrust': minimumTrust,
        },
        if (revision != null && revision > 0) 'revision': revision,
      },
      timeout: const Duration(seconds: 30),
    );
    return LocalGroup.fromRecord(
      ((payload['record'] as Map?) ?? const {}).cast<String, Object?>(),
    );
  }

  /// Deletes one local group: a tombstone record on the same stream, so
  /// every device of this social key stops listing it.
  Future<void> deleteLocalGroup({required String recordId}) async {
    await _engine.command(
      module: BackendEndpoints.syncModule,
      operation: BackendEndpoints.syncUpsert,
      payload: <String, Object?>{
        'stream': localGroupsStream,
        'recordId': recordId,
        'deleted': true,
        'payload': <String, Object?>{},
      },
      timeout: const Duration(seconds: 30),
    );
  }
}

/// The byte container the composers hand in: bytes plus the base64 the
/// wire takes. A tiny value type keeps `dart:convert` out of the
/// screens that only pick files.
class Uint8ListBytes {
  const Uint8ListBytes(this.bytes);

  final Uint8List bytes;

  String get base64 => base64Encode(bytes);
}

/// One raw local-media input: bytes, name and presentation hints. Raw
/// only — the backend encrypts before storing.
class LocalMediaInput {
  const LocalMediaInput({
    required this.bytes,
    required this.name,
    this.mimeType = '',
    this.width = 0,
    this.height = 0,
  });

  final List<int> bytes;
  final String name;
  final String mimeType;
  final int width;
  final int height;

  String get base64 => base64Encode(bytes);
}
