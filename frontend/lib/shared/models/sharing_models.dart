import 'package:flutter/foundation.dart';

Map<String, Object?> _map(Object? value) => value is Map
    ? value.map((key, value) => MapEntry(key.toString(), value))
    : const <String, Object?>{};

List<Map<String, Object?>> _maps(Object? value) => value is List
    ? value.whereType<Map>().map(_map).toList(growable: false)
    : const <Map<String, Object?>>[];

List<String> _strings(Object? value) => value is List
    ? value.map((item) => item.toString()).toList(growable: false)
    : const <String>[];

int _int(Object? value, [int fallback = 0]) =>
    value is num ? value.toInt() : fallback;

int _timestamp(Object? value) {
  if (value is num) return value.toInt();
  if (value is String) {
    return (DateTime.tryParse(value)?.millisecondsSinceEpoch ?? 0) ~/ 1000;
  }
  return 0;
}

@immutable
class ResourceSelector {
  const ResourceSelector({
    required this.scope,
    this.value = '',
    this.plane = '',
    this.maxAgeSeconds = 0,
    this.maxObjectBytes = 0,
  });

  final String scope;
  final String value;
  final String plane;
  final int maxAgeSeconds;
  final int maxObjectBytes;

  factory ResourceSelector.fromJson(Map<String, Object?> json) =>
      ResourceSelector(
        scope: json['scope']?.toString() ?? 'all',
        value: json['value']?.toString() ?? '',
        plane: json['plane']?.toString() ?? '',
        maxAgeSeconds: _int(json['maxAgeSeconds']),
        maxObjectBytes: _int(json['maxObjectBytes']),
      );

  Map<String, Object?> toJson() => <String, Object?>{
    'scope': scope,
    if (value.isNotEmpty) 'value': value,
    if (plane.isNotEmpty) 'plane': plane,
    if (maxAgeSeconds > 0) 'maxAgeSeconds': maxAgeSeconds,
    if (maxObjectBytes > 0) 'maxObjectBytes': maxObjectBytes,
  };
}

@immutable
class AudienceSelector {
  const AudienceSelector({
    required this.kind,
    this.value = '',
    this.people = const <String>[],
    this.tags = const <String>[],
    this.minimumTrust = 0,
  });

  final String kind;
  final String value;
  final List<String> people;
  final List<String> tags;
  final double minimumTrust;

  factory AudienceSelector.fromJson(Map<String, Object?> json) =>
      AudienceSelector(
        kind: json['kind']?.toString() ?? 'everyone',
        value: json['value']?.toString() ?? '',
        people: _strings(json['people']),
        tags: _strings(json['tags']),
        minimumTrust: (json['minimumTrust'] as num?)?.toDouble() ?? 0,
      );

  Map<String, Object?> toJson() => <String, Object?>{
    'kind': kind,
    if (value.isNotEmpty) 'value': value,
    if (people.isNotEmpty) 'people': people,
    if (tags.isNotEmpty) 'tags': tags,
    if (minimumTrust > 0) 'minimumTrust': minimumTrust,
  };
}

@immutable
class RuleLimit {
  const RuleLimit({
    this.items = 0,
    this.bytes = 0,
    this.windowSeconds = 0,
    this.perRequester = false,
    this.poolItems = 0,
    this.poolBytes = 0,
    this.poolWindowSeconds = 0,
  });

  final int items;
  final int bytes;
  final int windowSeconds;
  final bool perRequester;
  final int poolItems;
  final int poolBytes;
  final int poolWindowSeconds;

  bool get capped => items > 0 && bytes > 0 && windowSeconds > 0;

  factory RuleLimit.fromJson(Map<String, Object?> json) => RuleLimit(
    items: _int(json['items']),
    bytes: _int(json['bytes']),
    windowSeconds: _int(json['windowSeconds']),
    perRequester: json['perRequester'] == true,
    poolItems: _int(json['poolItems']),
    poolBytes: _int(json['poolBytes']),
    poolWindowSeconds: _int(json['poolWindowSeconds']),
  );

  Map<String, Object?> toJson() => <String, Object?>{
    if (items > 0) 'items': items,
    if (bytes > 0) 'bytes': bytes,
    if (windowSeconds > 0) 'windowSeconds': windowSeconds,
    if (perRequester) 'perRequester': true,
    if (poolItems > 0) 'poolItems': poolItems,
    if (poolBytes > 0) 'poolBytes': poolBytes,
    if (poolWindowSeconds > 0) 'poolWindowSeconds': poolWindowSeconds,
  };
}

@immutable
class SharingRule {
  const SharingRule({
    required this.id,
    required this.enabled,
    required this.resource,
    required this.audience,
    required this.discover,
    required this.serve,
    this.mirror = false,
    this.limit = const RuleLimit(),
  });

  final String id;
  final bool enabled;
  final ResourceSelector resource;
  final AudienceSelector audience;
  final bool discover;
  final bool serve;
  final bool mirror;
  final RuleLimit limit;

  SharingRule copyWith({
    String? id,
    bool? enabled,
    ResourceSelector? resource,
    AudienceSelector? audience,
    bool? discover,
    bool? serve,
    bool? mirror,
    RuleLimit? limit,
  }) => SharingRule(
    id: id ?? this.id,
    enabled: enabled ?? this.enabled,
    resource: resource ?? this.resource,
    audience: audience ?? this.audience,
    discover: discover ?? this.discover,
    serve: serve ?? this.serve,
    mirror: mirror ?? this.mirror,
    limit: limit ?? this.limit,
  );

  factory SharingRule.fromJson(Map<String, Object?> json) => SharingRule(
    id: json['id']?.toString() ?? '',
    enabled: json['enabled'] == true,
    resource: ResourceSelector.fromJson(_map(json['resource'])),
    audience: AudienceSelector.fromJson(_map(json['audience'])),
    discover: json['discover'] == true,
    serve: json['serve'] == true,
    mirror: json['mirror'] == true,
    limit: RuleLimit.fromJson(_map(json['limit'])),
  );

  Map<String, Object?> toJson() => <String, Object?>{
    'id': id,
    'enabled': enabled,
    'resource': resource.toJson(),
    'audience': audience.toJson(),
    'discover': discover,
    'serve': serve,
    if (mirror) 'mirror': true,
    'limit': limit.toJson(),
  };
}

@immutable
class SharingPolicy {
  const SharingPolicy({
    required this.revision,
    required this.enabled,
    required this.maxConcurrent,
    required this.perRequesterConcurrent,
    required this.uploadBytesPerSecond,
    required this.rules,
  });

  final int revision;
  final bool enabled;
  final int maxConcurrent;
  final int perRequesterConcurrent;
  final int uploadBytesPerSecond;
  final List<SharingRule> rules;

  SharingPolicy copyWith({
    int? revision,
    bool? enabled,
    int? maxConcurrent,
    int? perRequesterConcurrent,
    int? uploadBytesPerSecond,
    List<SharingRule>? rules,
  }) => SharingPolicy(
    revision: revision ?? this.revision,
    enabled: enabled ?? this.enabled,
    maxConcurrent: maxConcurrent ?? this.maxConcurrent,
    perRequesterConcurrent:
        perRequesterConcurrent ?? this.perRequesterConcurrent,
    uploadBytesPerSecond: uploadBytesPerSecond ?? this.uploadBytesPerSecond,
    rules: rules ?? this.rules,
  );

  factory SharingPolicy.fromJson(Map<String, Object?> json) => SharingPolicy(
    revision: _int(json['revision']),
    enabled: json['enabled'] == true,
    maxConcurrent: _int(json['maxConcurrent']),
    perRequesterConcurrent: _int(json['perRequesterConcurrent']),
    uploadBytesPerSecond: _int(json['uploadBytesPerSecond']),
    rules: _maps(
      json['rules'],
    ).map(SharingRule.fromJson).toList(growable: true),
  );

  Map<String, Object?> toJson() => <String, Object?>{
    'revision': revision,
    'enabled': enabled,
    'maxConcurrent': maxConcurrent,
    'perRequesterConcurrent': perRequesterConcurrent,
    if (uploadBytesPerSecond > 0) 'uploadBytesPerSecond': uploadBytesPerSecond,
    'rules': rules.map((rule) => rule.toJson()).toList(growable: false),
  };
}

@immutable
class ServeResource {
  const ServeResource({
    this.eventId = '',
    this.mediaSha256 = '',
    this.mediaCid = '',
    this.threadId = '',
    this.author = '',
    this.kind = 0,
    this.tags = const <String>[],
    this.bytes = 0,
    this.authoredAt = 0,
    this.protected = false,
  });

  final String eventId;
  final String mediaSha256;
  final String mediaCid;
  final String threadId;
  final String author;
  final int kind;
  final List<String> tags;
  final int bytes;
  final int authoredAt;
  final bool protected;

  String get id => mediaSha256.isNotEmpty ? mediaSha256 : eventId;

  factory ServeResource.fromJson(Map<String, Object?> json) => ServeResource(
    eventId: json['eventId']?.toString() ?? '',
    mediaSha256: json['mediaSha256']?.toString() ?? '',
    mediaCid: json['mediaCid']?.toString() ?? '',
    threadId: json['threadId']?.toString() ?? '',
    author: json['author']?.toString() ?? '',
    kind: _int(json['kind']),
    tags: _strings(json['tags']),
    bytes: _int(json['bytes']),
    authoredAt: _int(json['authoredAt']),
    protected: json['protected'] == true,
  );

  Map<String, Object?> toJson() => <String, Object?>{
    if (eventId.isNotEmpty) 'eventId': eventId,
    if (mediaSha256.isNotEmpty) 'mediaSha256': mediaSha256,
    if (mediaCid.isNotEmpty) 'mediaCid': mediaCid,
    if (threadId.isNotEmpty) 'threadId': threadId,
    if (author.isNotEmpty) 'author': author,
    if (kind != 0) 'kind': kind,
    if (tags.isNotEmpty) 'tags': tags,
    if (bytes > 0) 'bytes': bytes,
    if (authoredAt != 0) 'authoredAt': authoredAt,
    if (protected) 'protected': true,
  };
}

@immutable
class ServeRequest {
  const ServeRequest({
    required this.requester,
    required this.requestClass,
    required this.resource,
    this.requestedBytes = 0,
  });

  final String requester;
  final int requestClass;
  final ServeResource resource;
  final int requestedBytes;

  Map<String, Object?> toJson() => <String, Object?>{
    'requester': requester,
    'class': requestClass,
    'resource': resource.toJson(),
    if (requestedBytes > 0) 'requestedBytes': requestedBytes,
  };
}

@immutable
class Allowance {
  const Allowance({required this.items, required this.bytes});
  final int items;
  final int bytes;

  bool get uncapped => items < 0 || bytes < 0;
  bool get zero => !uncapped && (items <= 0 || bytes <= 0);

  factory Allowance.fromJson(Map<String, Object?> json) =>
      Allowance(items: _int(json['items']), bytes: _int(json['bytes']));
}

@immutable
class PolicyDecision {
  const PolicyDecision({
    required this.verdict,
    required this.reason,
    required this.ruleId,
    required this.explanation,
    required this.content,
    required this.locations,
  });

  final int verdict;
  final String reason;
  final String ruleId;
  final String explanation;
  final Allowance content;
  final bool locations;

  factory PolicyDecision.fromJson(Map<String, Object?> json) => PolicyDecision(
    verdict: _int(json['verdict']),
    reason: json['reason']?.toString() ?? '',
    ruleId: json['ruleId']?.toString() ?? '',
    explanation: json['explanation']?.toString() ?? '',
    content: Allowance.fromJson(_map(json['content'])),
    locations: json['locations'] == true,
  );
}

@immutable
class SimulationResult {
  const SimulationResult({required this.decision, this.rule});
  final PolicyDecision decision;
  final SharingRule? rule;

  factory SimulationResult.fromJson(Map<String, Object?> json) =>
      SimulationResult(
        decision: PolicyDecision.fromJson(_map(json['decision'])),
        rule: json['rule'] is Map
            ? SharingRule.fromJson(_map(json['rule']))
            : null,
      );
}

@immutable
class PlaneStatus {
  const PlaneStatus({
    required this.plane,
    required this.state,
    required this.reason,
    required this.active,
    required this.lastSuccessAt,
  });

  final String plane;
  final String state;
  final String reason;
  final int active;
  final int lastSuccessAt;

  factory PlaneStatus.fromJson(Map<String, Object?> json) => PlaneStatus(
    plane: json['plane']?.toString() ?? '',
    state: json['state']?.toString() ?? 'unknown',
    reason: json['reason']?.toString() ?? '',
    active: _int(json['active']),
    lastSuccessAt: _int(json['lastSuccessAt']),
  );
}

@immutable
class Coverage {
  const Coverage({
    required this.familyId,
    required this.completeness,
    required this.discoveredEvents,
    required this.targetEvents,
    required this.heldEvents,
    required this.referencedMedia,
    required this.heldMedia,
    required this.mediaBytes,
    required this.pinnedMedia,
    required this.latestEventAt,
    required this.checkpointId,
  });

  final String familyId;
  final String completeness;
  final int discoveredEvents;
  final int targetEvents;
  final int heldEvents;
  final int referencedMedia;
  final int heldMedia;
  final int mediaBytes;
  final int pinnedMedia;
  final int latestEventAt;
  final String checkpointId;

  factory Coverage.fromJson(Map<String, Object?> json) => Coverage(
    familyId: json['familyId']?.toString() ?? '',
    completeness: json['completeness']?.toString() ?? 'discovered',
    discoveredEvents: _int(json['discoveredEvents']),
    targetEvents: _int(json['targetEvents'], -1),
    heldEvents: _int(json['heldEvents']),
    referencedMedia: _int(json['referencedMedia']),
    heldMedia: _int(json['heldMedia']),
    mediaBytes: _int(json['mediaBytes']),
    pinnedMedia: _int(json['pinnedMedia']),
    latestEventAt: _int(json['latestEventAt']),
    checkpointId: json['checkpointId']?.toString() ?? '',
  );
}

@immutable
class MirrorStatus {
  const MirrorStatus({
    required this.state,
    required this.pending,
    required this.uploaded,
    required this.failed,
    required this.canceled,
    required this.lastError,
  });

  final String state;
  final int pending;
  final int uploaded;
  final int failed;
  final int canceled;
  final String lastError;

  factory MirrorStatus.fromJson(Map<String, Object?> json) => MirrorStatus(
    state: json['state']?.toString() ?? 'off',
    pending: _int(json['pending']),
    uploaded: _int(json['uploaded']),
    failed: _int(json['failed']),
    canceled: _int(json['canceled']),
    lastError: json['lastError']?.toString() ?? '',
  );
}

@immutable
class DeviceStatus {
  const DeviceStatus({
    required this.pubkey,
    required this.deviceId,
    required this.revoked,
    required this.rosterVersion,
    required this.capabilities,
    required this.presenceAt,
    required this.lastSuccessAt,
  });

  final String pubkey;
  final String deviceId;
  final bool revoked;
  final int rosterVersion;
  final List<String> capabilities;
  final int presenceAt;
  final int lastSuccessAt;

  factory DeviceStatus.fromJson(Map<String, Object?> json) => DeviceStatus(
    pubkey: json['pubkey']?.toString() ?? '',
    deviceId: json['deviceId']?.toString() ?? '',
    revoked: json['revoked'] == true,
    rosterVersion: _int(json['rosterVersion']),
    capabilities: _strings(json['capabilities']),
    presenceAt: _int(json['presenceAt']),
    lastSuccessAt: _int(json['lastSuccessAt']),
  );
}

@immutable
class CreatorAvailability {
  const CreatorAvailability({
    required this.pubkey,
    required this.state,
    required this.presenceAt,
    required this.lastSuccessAt,
    required this.eventsSupported,
    required this.mediaSupported,
    required this.devices,
  });

  final String pubkey;
  final String state;
  final int presenceAt;
  final int lastSuccessAt;
  final bool eventsSupported;
  final bool mediaSupported;
  final List<DeviceStatus> devices;

  factory CreatorAvailability.fromJson(Map<String, Object?> json) =>
      CreatorAvailability(
        pubkey: json['pubkey']?.toString() ?? '',
        state: json['state']?.toString() ?? 'availability-unknown',
        presenceAt: _int(json['presenceAt']),
        lastSuccessAt: _int(json['lastSuccessAt']),
        eventsSupported: json['eventsSupported'] == true,
        mediaSupported: json['mediaSupported'] == true,
        devices: _maps(
          json['devices'],
        ).map(DeviceStatus.fromJson).toList(growable: false),
      );
}

@immutable
class AvailabilitySnapshot {
  const AvailabilitySnapshot({
    required this.observedAt,
    required this.selfPubkey,
    required this.familyId,
    required this.rosterVersion,
    required this.serving,
    required this.posture,
    required this.reason,
    required this.connectedRelays,
    required this.knownRelays,
    required this.usedBytes,
    required this.dailyCapBytes,
    required this.serveCapacity,
    required this.events,
    required this.media,
    required this.sync,
    required this.mirror,
    required this.coverage,
    required this.devices,
  });

  final int observedAt;
  final String selfPubkey;
  final String familyId;
  final int rosterVersion;
  final bool serving;
  final String posture;
  final String reason;
  final int connectedRelays;
  final int knownRelays;
  final int usedBytes;
  final int dailyCapBytes;
  final int serveCapacity;
  final PlaneStatus events;
  final PlaneStatus media;
  final PlaneStatus sync;
  final MirrorStatus mirror;
  final Coverage coverage;
  final List<DeviceStatus> devices;

  factory AvailabilitySnapshot.fromJson(Map<String, Object?> json) =>
      AvailabilitySnapshot(
        observedAt: _int(json['observedAt']),
        selfPubkey: json['selfPubkey']?.toString() ?? '',
        familyId: json['familyId']?.toString() ?? '',
        rosterVersion: _int(json['rosterVersion']),
        serving: json['serving'] == true,
        posture: json['posture']?.toString() ?? 'unknown',
        reason: json['reason']?.toString() ?? '',
        connectedRelays: _int(json['connectedRelays']),
        knownRelays: _int(json['knownRelays']),
        usedBytes: _int(json['usedBytes'], -1),
        dailyCapBytes: _int(json['dailyCapBytes'], -1),
        serveCapacity: _int(json['serveCapacity']),
        events: PlaneStatus.fromJson(_map(json['events'])),
        media: PlaneStatus.fromJson(_map(json['media'])),
        sync: PlaneStatus.fromJson(_map(json['sync'])),
        mirror: MirrorStatus.fromJson(_map(json['mirror'])),
        coverage: Coverage.fromJson(_map(json['coverage'])),
        devices: _maps(
          json['devices'],
        ).map(DeviceStatus.fromJson).toList(growable: false),
      );
}

@immutable
class ContentItem {
  const ContentItem({
    required this.resource,
    required this.plane,
    required this.retained,
    required this.pinned,
    required this.shareable,
    required this.seeding,
    required this.activeSessions,
    required this.mirrorState,
    required this.lastServedAt,
    required this.bytesServed,
  });

  final ServeResource resource;
  final String plane;
  final bool retained;
  final bool pinned;
  final bool shareable;
  final bool seeding;
  final int activeSessions;
  final String mirrorState;
  final int lastServedAt;
  final int bytesServed;

  factory ContentItem.fromJson(Map<String, Object?> json) => ContentItem(
    resource: ServeResource.fromJson(_map(json['resource'])),
    plane: json['plane']?.toString() ?? '',
    retained: json['retained'] == true,
    pinned: json['pinned'] == true,
    shareable: json['shareable'] == true,
    seeding: json['seeding'] == true,
    activeSessions: _int(json['activeSessions']),
    mirrorState: json['mirrorState']?.toString() ?? '',
    lastServedAt: _int(json['lastServedAt']),
    bytesServed: _int(json['bytesServed']),
  );
}

@immutable
class ServeObservation {
  const ServeObservation({
    required this.at,
    required this.requester,
    required this.resource,
    required this.requestClass,
    required this.direction,
    required this.items,
    required this.bytes,
    required this.ruleId,
    required this.reason,
  });

  final int at;
  final String requester;
  final ServeResource resource;
  final int requestClass;
  final String direction;
  final int items;
  final int bytes;
  final String ruleId;
  final String reason;

  factory ServeObservation.fromJson(Map<String, Object?> json) =>
      ServeObservation(
        at: _timestamp(json['at']),
        requester: json['requester']?.toString() ?? '',
        resource: ServeResource.fromJson(_map(json['resource'])),
        requestClass: _int(json['class']),
        direction: json['direction']?.toString() ?? '',
        items: _int(json['items']),
        bytes: _int(json['bytes'], -1),
        ruleId: json['ruleId']?.toString() ?? '',
        reason: json['reason']?.toString() ?? '',
      );
}

String formatSharingBytes(int bytes) {
  if (bytes < 0) return 'unknown';
  if (bytes < 1024) return '$bytes B';
  const units = <String>['KiB', 'MiB', 'GiB', 'TiB'];
  var value = bytes.toDouble();
  var unit = -1;
  do {
    value /= 1024;
    unit++;
  } while (value >= 1024 && unit < units.length - 1);
  return '${value.toStringAsFixed(value >= 100 ? 0 : 1)} ${units[unit]}';
}
