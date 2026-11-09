import 'package:flutter/foundation.dart';

/// A backend measurement. A missing byte count is not zero: browser and other
/// unsupported repositories deliberately return no number at all.
@immutable
class ByteMeasurement {
  const ByteMeasurement({
    required this.state,
    this.bytes,
    this.missing = 0,
    this.reason = '',
  });

  final String state;
  final int? bytes;
  final int missing;
  final String reason;

  bool get available => bytes != null;
  bool get partial => state == 'partial';

  factory ByteMeasurement.fromJson(Map<String, Object?>? json) {
    return ByteMeasurement(
      state: json?['state']?.toString() ?? 'unavailable',
      bytes: (json?['bytes'] as num?)?.toInt(),
      missing: (json?['missing'] as num?)?.toInt() ?? 0,
      reason: json?['reason']?.toString() ?? '',
    );
  }
}

@immutable
class IntMeasurement {
  const IntMeasurement({required this.state, this.value, this.reason = ''});
  final String state;
  final int? value;
  final String reason;
  factory IntMeasurement.fromJson(Map<String, Object?>? json) => IntMeasurement(
    state: json?['state']?.toString() ?? 'unavailable',
    value: (json?['value'] as num?)?.toInt(),
    reason: json?['reason']?.toString() ?? '',
  );
}

@immutable
class DatabasePhysicalUsage {
  const DatabasePhysicalUsage({
    required this.fileBytes,
    required this.walBytes,
    required this.shmBytes,
    required this.tempBytes,
    required this.pageSize,
    required this.pageCount,
    required this.indexPages,
    required this.freelistPages,
    required this.freelistBytes,
  });

  final ByteMeasurement fileBytes;
  final ByteMeasurement walBytes;
  final ByteMeasurement shmBytes;
  final ByteMeasurement tempBytes;
  final IntMeasurement pageSize;
  final IntMeasurement pageCount;
  final IntMeasurement indexPages;
  final IntMeasurement freelistPages;
  final ByteMeasurement freelistBytes;

  factory DatabasePhysicalUsage.fromJson(Map<String, Object?>? json) =>
      DatabasePhysicalUsage(
        fileBytes: ByteMeasurement.fromJson(_map(json?['fileBytes'])),
        walBytes: ByteMeasurement.fromJson(_map(json?['walBytes'])),
        shmBytes: ByteMeasurement.fromJson(_map(json?['shmBytes'])),
        tempBytes: ByteMeasurement.fromJson(_map(json?['tempBytes'])),
        pageSize: IntMeasurement.fromJson(_map(json?['pageSize'])),
        pageCount: IntMeasurement.fromJson(_map(json?['pageCount'])),
        indexPages: IntMeasurement.fromJson(_map(json?['indexPages'])),
        freelistPages: IntMeasurement.fromJson(_map(json?['freelistPages'])),
        freelistBytes: ByteMeasurement.fromJson(_map(json?['freelistBytes'])),
      );
}

@immutable
class MediaPhysicalUsage {
  const MediaPhysicalUsage({
    required this.payloadBytes,
    required this.pinnedPayloadBytes,
    required this.unpinnedPayloadBytes,
    required this.unsharedChunkBytes,
    required this.sharedChunkBytes,
    required this.manifestBytes,
  });

  final ByteMeasurement payloadBytes;
  final ByteMeasurement pinnedPayloadBytes;
  final ByteMeasurement unpinnedPayloadBytes;
  final ByteMeasurement unsharedChunkBytes;
  final ByteMeasurement sharedChunkBytes;
  final ByteMeasurement manifestBytes;

  factory MediaPhysicalUsage.fromJson(Map<String, Object?>? json) =>
      MediaPhysicalUsage(
        payloadBytes: ByteMeasurement.fromJson(_map(json?['payloadBytes'])),
        pinnedPayloadBytes: ByteMeasurement.fromJson(
          _map(json?['pinnedPayloadBytes']),
        ),
        unpinnedPayloadBytes: ByteMeasurement.fromJson(
          _map(json?['unpinnedPayloadBytes']),
        ),
        unsharedChunkBytes: ByteMeasurement.fromJson(
          _map(json?['unsharedChunkBytes']),
        ),
        sharedChunkBytes: ByteMeasurement.fromJson(
          _map(json?['sharedChunkBytes']),
        ),
        manifestBytes: ByteMeasurement.fromJson(_map(json?['manifestBytes'])),
      );
}

@immutable
class PhysicalStorageUsage {
  const PhysicalStorageUsage({
    required this.database,
    required this.media,
    required this.protectedFilesBytes,
    required this.totalBytes,
    this.definition = '',
  });

  final DatabasePhysicalUsage database;
  final MediaPhysicalUsage media;
  final ByteMeasurement protectedFilesBytes;
  final ByteMeasurement totalBytes;
  final String definition;

  factory PhysicalStorageUsage.fromJson(Map<String, Object?>? json) =>
      PhysicalStorageUsage(
        database: DatabasePhysicalUsage.fromJson(_map(json?['database'])),
        media: MediaPhysicalUsage.fromJson(_map(json?['media'])),
        protectedFilesBytes: ByteMeasurement.fromJson(
          _map(json?['protectedFilesBytes']),
        ),
        totalBytes: ByteMeasurement.fromJson(_map(json?['totalBytes'])),
        definition: json?['definition']?.toString() ?? '',
      );
}

@immutable
class LogicalStorageSummary {
  const LogicalStorageSummary({
    required this.uniqueObjectCount,
    required this.uniqueContentBytes,
    required this.protectedObjectCount,
    required this.protectedContentBytes,
    required this.refetchableObjectCount,
    required this.refetchableContentBytes,
    required this.uniqueMediaCount,
    required this.mediaLogicalBytes,
    required this.pinnedMediaCount,
  });

  final int uniqueObjectCount;
  final int uniqueContentBytes;
  final int protectedObjectCount;
  final int protectedContentBytes;
  final int refetchableObjectCount;
  final int refetchableContentBytes;
  final int uniqueMediaCount;
  final int mediaLogicalBytes;
  final int pinnedMediaCount;

  factory LogicalStorageSummary.fromJson(Map<String, Object?>? json) =>
      LogicalStorageSummary(
        uniqueObjectCount: _int(json?['uniqueObjectCount']),
        uniqueContentBytes: _int(json?['uniqueContentBytes']),
        protectedObjectCount: _int(json?['protectedObjectCount']),
        protectedContentBytes: _int(json?['protectedContentBytes']),
        refetchableObjectCount: _int(json?['refetchableObjectCount']),
        refetchableContentBytes: _int(json?['refetchableContentBytes']),
        uniqueMediaCount: _int(json?['uniqueMediaCount']),
        mediaLogicalBytes: _int(json?['mediaLogicalBytes']),
        pinnedMediaCount: _int(json?['pinnedMediaCount']),
      );
}

@immutable
class StorageSummary {
  const StorageSummary({
    required this.logical,
    required this.physical,
    this.includes = '',
  });
  final LogicalStorageSummary logical;
  final PhysicalStorageUsage physical;
  final String includes;
  factory StorageSummary.fromJson(Map<String, Object?> json) => StorageSummary(
    logical: LogicalStorageSummary.fromJson(_map(json['logical'])),
    physical: PhysicalStorageUsage.fromJson(_map(json['physical'])),
    includes: json['includes']?.toString() ?? '',
  );
}

@immutable
class StorageUsage {
  const StorageUsage({
    required this.uniqueObjectCount,
    required this.logicalContentBytes,
    required this.protectedObjectCount,
    required this.uniqueMediaCount,
    required this.mediaLogicalBytes,
    required this.mediaPhysicalBytes,
  });

  final int uniqueObjectCount;
  final int logicalContentBytes;
  final int protectedObjectCount;
  final int uniqueMediaCount;
  final int mediaLogicalBytes;
  final ByteMeasurement mediaPhysicalBytes;

  factory StorageUsage.fromJson(Map<String, Object?>? json) => StorageUsage(
    uniqueObjectCount: _int(json?['uniqueObjectCount']),
    logicalContentBytes: _int(json?['logicalContentBytes']),
    protectedObjectCount: _int(json?['protectedObjectCount']),
    uniqueMediaCount: _int(json?['uniqueMediaCount']),
    mediaLogicalBytes: _int(json?['mediaLogicalBytes']),
    mediaPhysicalBytes: ByteMeasurement.fromJson(
      _map(json?['mediaPhysicalBytes']),
    ),
  );
}

@immutable
class PersonUsage {
  const PersonUsage({required this.pubkey, required this.usage});
  final String pubkey;
  final StorageUsage usage;
  factory PersonUsage.fromJson(Map<String, Object?> json) => PersonUsage(
    pubkey: json['pubkey']?.toString() ?? '',
    usage: StorageUsage.fromJson(_map(json['usage'])),
  );
}

@immutable
class TagUsage {
  const TagUsage({
    required this.groupId,
    required this.groupKind,
    required this.exactTags,
    required this.usage,
    this.resolutionState = '',
  });
  final String groupId;
  final String groupKind;
  final List<String> exactTags;
  final StorageUsage usage;
  final String resolutionState;
  bool get isExactTag => groupKind == 'exact-tag' && exactTags.length == 1;
  bool get isAcceptedGroup =>
      groupKind == 'accepted-group' && exactTags.length > 1;
  bool get usedExactFallback =>
      resolutionState == 'alias-unavailable-exact-tag-fallback';
  factory TagUsage.fromJson(Map<String, Object?> json) => TagUsage(
    groupId: json['groupId']?.toString() ?? '',
    groupKind: json['groupKind']?.toString() ?? '',
    exactTags: _strings(json['exactTags']),
    usage: StorageUsage.fromJson(json),
    resolutionState: json['resolutionState']?.toString() ?? '',
  );
}

@immutable
class CategoryUsage {
  const CategoryUsage({
    required this.category,
    required this.includes,
    required this.usage,
  });
  final String category;
  final String includes;
  final StorageUsage usage;
  factory CategoryUsage.fromJson(Map<String, Object?> json) => CategoryUsage(
    category: json['category']?.toString() ?? '',
    includes: json['includes']?.toString() ?? '',
    usage: StorageUsage.fromJson(json),
  );
}

@immutable
class MediaAttribution {
  const MediaAttribution({
    required this.referenceId,
    required this.author,
    required this.exactTags,
  });
  final String referenceId;
  final String author;
  final List<String> exactTags;
  factory MediaAttribution.fromJson(Map<String, Object?> json) =>
      MediaAttribution(
        referenceId: json['referenceId']?.toString() ?? '',
        author: json['author']?.toString() ?? '',
        exactTags: _strings(json['exactTags']),
      );
}

@immutable
class StoredMediaItem {
  const StoredMediaItem({
    required this.sha256,
    required this.cid,
    required this.logicalBytes,
    required this.actualBytes,
    required this.pinned,
    required this.protection,
    required this.retentionLabel,
    required this.authorshipLabel,
    required this.lastAccessUnix,
    required this.attributions,
  });

  final String sha256;
  final String cid;
  final int logicalBytes;
  final ByteMeasurement actualBytes;
  final bool pinned;
  final String protection;
  final String retentionLabel;
  final String authorshipLabel;
  final int lastAccessUnix;
  final List<MediaAttribution> attributions;

  factory StoredMediaItem.fromJson(Map<String, Object?> json) =>
      StoredMediaItem(
        sha256: json['sha256']?.toString() ?? '',
        cid: json['cid']?.toString() ?? '',
        logicalBytes: _int(json['logicalBytes']),
        actualBytes: ByteMeasurement.fromJson(_map(json['actualBytes'])),
        pinned: json['pinned'] == true,
        protection: json['protection']?.toString() ?? '',
        retentionLabel: json['retentionLabel']?.toString() ?? '',
        authorshipLabel: json['authorshipLabel']?.toString() ?? '',
        lastAccessUnix: _int(json['lastAccessUnix']),
        attributions: _maps(
          json['attributions'],
        ).map(MediaAttribution.fromJson).toList(growable: false),
      );
}

@immutable
class StoredMediaPage {
  const StoredMediaPage({
    required this.items,
    required this.totalCount,
    required this.total,
  });
  final List<StoredMediaItem> items;
  final int totalCount;
  final MediaPhysicalUsage total;
  factory StoredMediaPage.fromJson(Map<String, Object?> json) =>
      StoredMediaPage(
        items: _maps(
          json['items'],
        ).map(StoredMediaItem.fromJson).toList(growable: false),
        totalCount: _int(json['totalCount']),
        total: MediaPhysicalUsage.fromJson(_map(json['total'])),
      );
}

@immutable
class MediaStats {
  const MediaStats({
    required this.totalBytes,
    required this.pinnedBytes,
    required this.pinnedCount,
    required this.cacheCount,
    required this.totalCount,
    required this.latestLastAccessUnix,
    required this.physical,
  });
  final int totalBytes;
  final int pinnedBytes;
  final int pinnedCount;
  final int cacheCount;
  final int totalCount;
  final int latestLastAccessUnix;
  final MediaPhysicalUsage physical;
  factory MediaStats.fromJson(Map<String, Object?> json) => MediaStats(
    totalBytes: _int(json['totalBytes']),
    pinnedBytes: _int(json['pinnedBytes']),
    pinnedCount: _int(json['pinnedCount']),
    cacheCount: _int(json['cacheCount']),
    totalCount: _int(json['totalCount']),
    latestLastAccessUnix: _int(json['latestLastAccessUnix']),
    physical: MediaPhysicalUsage.fromJson(_map(json['physical'])),
  );
}

@immutable
class ProtectedStorageRow {
  const ProtectedStorageRow({
    required this.kind,
    required this.objectCount,
    required this.logicalBytes,
    required this.physicalBytes,
    required this.includes,
    required this.reason,
  });
  final String kind;
  final int objectCount;
  final int logicalBytes;
  final ByteMeasurement physicalBytes;
  final String includes;
  final String reason;
  factory ProtectedStorageRow.fromJson(Map<String, Object?> json) =>
      ProtectedStorageRow(
        kind: json['kind']?.toString() ?? '',
        objectCount: _int(json['objectCount']),
        logicalBytes: _int(json['logicalBytes']),
        physicalBytes: ByteMeasurement.fromJson(_map(json['physicalBytes'])),
        includes: json['includes']?.toString() ?? '',
        reason: json['reason']?.toString() ?? '',
      );
}

enum PurgeKind { database, media, both }

@immutable
class PurgeRequest {
  const PurgeRequest({
    required this.scope,
    this.part,
    this.pubkey,
    this.tag,
    this.groupKey,
    this.displayTag,
    this.cid,
    this.sha256,
    this.includeSharedMedia = false,
    this.deletePinnedMedia = false,
  });

  final String scope;
  final String? part;
  final String? pubkey;
  final String? tag;
  final String? groupKey;
  final String? displayTag;
  final String? cid;
  final String? sha256;
  final bool includeSharedMedia;
  final bool deletePinnedMedia;

  Map<String, Object?> toJson() => <String, Object?>{
    'scope': scope,
    if (part != null) 'part': part,
    if (pubkey != null) 'pubkey': pubkey,
    if (tag != null) 'tag': tag,
    if (groupKey != null) 'groupKey': groupKey,
    if (displayTag != null) 'displayTag': displayTag,
    if (cid != null && cid!.isNotEmpty) 'cid': cid,
    if (sha256 != null && sha256!.isNotEmpty) 'sha256': sha256,
    if (includeSharedMedia) 'includeSharedMedia': true,
    if (deletePinnedMedia) 'deletePinnedMedia': true,
  };
}

@immutable
class PurgeExclusion {
  const PurgeExclusion({
    required this.kind,
    required this.reason,
    required this.objectCount,
    required this.mediaItemCount,
    required this.logicalBytes,
  });
  final String kind;
  final String reason;
  final int objectCount;
  final int mediaItemCount;
  final int logicalBytes;
  factory PurgeExclusion.fromJson(Map<String, Object?> json) => PurgeExclusion(
    kind: json['kind']?.toString() ?? '',
    reason: json['reason']?.toString() ?? '',
    objectCount: _int(json['objectCount']),
    mediaItemCount: _int(json['mediaItemCount']),
    logicalBytes: _int(json['logicalBytes']),
  );
}

@immutable
class PurgePreview {
  const PurgePreview({
    required this.scope,
    this.part = 'both',
    required this.uniqueObjectCount,
    required this.uniqueLogicalContentBytes,
    required this.uniqueMediaItemCount,
    required this.uniqueMediaLogicalBytes,
    required this.multiTagObjectCount,
    required this.sharedMediaItemCount,
    required this.sharedMediaLogicalBytes,
    required this.protectedExclusions,
    required this.likelyRefetchObjectCount,
    required this.likelyRefetchMediaCount,
  });
  final String scope;
  final String part;
  final int uniqueObjectCount;
  final int uniqueLogicalContentBytes;
  final int uniqueMediaItemCount;
  final int uniqueMediaLogicalBytes;
  final int multiTagObjectCount;
  final int sharedMediaItemCount;
  final int sharedMediaLogicalBytes;
  final List<PurgeExclusion> protectedExclusions;
  final int likelyRefetchObjectCount;
  final int likelyRefetchMediaCount;
  bool get hasSelection => uniqueObjectCount > 0 || uniqueMediaItemCount > 0;
  factory PurgePreview.fromJson(Map<String, Object?> json) => PurgePreview(
    scope: json['scope']?.toString() ?? '',
    part: json['part']?.toString() ?? 'both',
    uniqueObjectCount: _int(json['uniqueObjectCount']),
    uniqueLogicalContentBytes: _int(json['uniqueLogicalContentBytes']),
    uniqueMediaItemCount: _int(json['uniqueMediaItemCount']),
    uniqueMediaLogicalBytes: _int(json['uniqueMediaLogicalBytes']),
    multiTagObjectCount: _int(json['multiTagObjectCount']),
    sharedMediaItemCount: _int(json['sharedMediaItemCount']),
    sharedMediaLogicalBytes: _int(json['sharedMediaLogicalBytes']),
    protectedExclusions: _maps(
      json['protectedExclusions'],
    ).map(PurgeExclusion.fromJson).toList(growable: false),
    likelyRefetchObjectCount: _int(json['likelyRefetchObjectCount']),
    likelyRefetchMediaCount: _int(json['likelyRefetchMediaCount']),
  );
}

@immutable
class StorageOperationError {
  const StorageOperationError({
    required this.scope,
    required this.code,
    required this.message,
  });
  final String scope;
  final String code;
  final String message;
  factory StorageOperationError.fromJson(Map<String, Object?> json) =>
      StorageOperationError(
        scope: json['scope']?.toString() ?? '',
        code: json['code']?.toString() ?? '',
        message: json['message']?.toString() ?? '',
      );
}

@immutable
class PurgeResult {
  const PurgeResult({
    required this.complete,
    required this.partial,
    required this.uniqueObjectsRemoved,
    required this.logicalContentBytesRemoved,
    required this.uniqueMediaItemsRemoved,
    required this.mediaLogicalBytesRemoved,
    required this.databasePagesNewlyReusable,
    required this.physicalBytesReclaimed,
    required this.errors,
    required this.autoCompacted,
  });
  final bool complete;
  final bool partial;
  final int uniqueObjectsRemoved;
  final int logicalContentBytesRemoved;
  final int uniqueMediaItemsRemoved;
  final int mediaLogicalBytesRemoved;
  final int databasePagesNewlyReusable;
  final ByteMeasurement physicalBytesReclaimed;
  final List<StorageOperationError> errors;
  final bool autoCompacted;
  factory PurgeResult.fromJson(Map<String, Object?> json) => PurgeResult(
    complete: json['complete'] == true,
    partial: json['partial'] == true,
    uniqueObjectsRemoved: _int(json['uniqueObjectsRemoved']),
    logicalContentBytesRemoved: _int(json['logicalContentBytesRemoved']),
    uniqueMediaItemsRemoved: _int(json['uniqueMediaItemsRemoved']),
    mediaLogicalBytesRemoved: _int(json['mediaLogicalBytesRemoved']),
    databasePagesNewlyReusable: _int(json['databasePagesNewlyReusable']),
    physicalBytesReclaimed: ByteMeasurement.fromJson(
      _map(json['physicalBytesReclaimed']),
    ),
    errors: _maps(
      json['errors'],
    ).map(StorageOperationError.fromJson).toList(growable: false),
    autoCompacted: json['autoCompacted'] == true,
  );
}

@immutable
class CompactProgress {
  const CompactProgress({required this.stage, required this.state});
  final String stage;
  final String state;
  factory CompactProgress.fromJson(Map<String, Object?> json) =>
      CompactProgress(
        stage: json['stage']?.toString() ?? '',
        state: json['state']?.toString() ?? '',
      );
}

@immutable
class CompactResult {
  const CompactResult({
    required this.supported,
    required this.state,
    required this.progress,
    required this.workingSpaceEstimate,
    required this.walCheckpointed,
    required this.physicalBytesReclaimed,
    required this.reducedPhysicalUsage,
    required this.errors,
  });
  final bool supported;
  final String state;
  final List<CompactProgress> progress;
  final ByteMeasurement workingSpaceEstimate;
  final bool walCheckpointed;
  final ByteMeasurement physicalBytesReclaimed;
  final bool reducedPhysicalUsage;
  final List<StorageOperationError> errors;
  factory CompactResult.fromJson(Map<String, Object?> json) => CompactResult(
    supported: json['supported'] == true,
    state: json['state']?.toString() ?? 'failed',
    progress: _maps(
      json['progress'],
    ).map(CompactProgress.fromJson).toList(growable: false),
    workingSpaceEstimate: ByteMeasurement.fromJson(
      _map(json['workingSpaceEstimate']),
    ),
    walCheckpointed: json['walCheckpointed'] == true,
    physicalBytesReclaimed: ByteMeasurement.fromJson(
      _map(json['physicalBytesReclaimed']),
    ),
    reducedPhysicalUsage: json['reducedPhysicalUsage'] == true,
    errors: _maps(
      json['errors'],
    ).map(StorageOperationError.fromJson).toList(growable: false),
  );
}

Map<String, Object?>? _nullableMap(Object? value) => value is Map
    ? value.map((Object? key, Object? value) => MapEntry(key.toString(), value))
    : null;

Map<String, Object?> _map(Object? value) =>
    _nullableMap(value) ?? const <String, Object?>{};

List<Map<String, Object?>> _maps(Object? value) => value is List
    ? value.whereType<Map>().map((Map row) => _map(row)).toList(growable: false)
    : const <Map<String, Object?>>[];

List<String> _strings(Object? value) => value is List
    ? value.map((Object? item) => item.toString()).toList(growable: false)
    : const <String>[];

int _int(Object? value) => (value as num?)?.toInt() ?? 0;
