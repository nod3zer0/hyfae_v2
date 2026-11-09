library;

Map<String, Object?> measurement(
  int? bytes, {
  String? state,
  int missing = 0,
}) => <String, Object?>{
  'state': state ?? (bytes == null ? 'unavailable' : 'available'),
  if (bytes != null) 'bytes': bytes,
  'missing': missing,
  if (bytes == null) 'reason': 'platform measurement unsupported',
};

Map<String, Object?> physicalUsage({int? total = 4096}) => <String, Object?>{
  'database': <String, Object?>{
    'fileBytes': measurement(total),
    'walBytes': measurement(0),
    'shmBytes': measurement(0),
    'tempBytes': measurement(null),
    'pageSize': <String, Object?>{'state': 'available', 'value': 4096},
    'pageCount': <String, Object?>{'state': 'available', 'value': 4},
    'indexPages': <String, Object?>{'state': 'available', 'value': 1},
    'freelistPages': <String, Object?>{'state': 'available', 'value': 1},
    'freelistBytes': measurement(512),
  },
  'media': mediaPhysical(),
  'protectedFilesBytes': measurement(64),
  'totalBytes': measurement(total),
  'definition': 'unique active-account physical files only',
};

Map<String, Object?> mediaPhysical() => <String, Object?>{
  'payloadBytes': measurement(1024),
  'pinnedPayloadBytes': measurement(1024),
  'unpinnedPayloadBytes': measurement(0),
  'unsharedChunkBytes': measurement(256),
  'sharedChunkBytes': measurement(128),
  'manifestBytes': measurement(64),
};

Map<String, Object?> usageJson({int objects = 3, int media = 1}) =>
    <String, Object?>{
      'uniqueObjectCount': objects,
      'logicalContentBytes': 2048,
      'protectedObjectCount': 1,
      'uniqueMediaCount': media,
      'mediaLogicalBytes': 1024,
      'mediaPhysicalBytes': measurement(null),
    };

Map<String, Object?> storageSummaryJson() => <String, Object?>{
  'logical': <String, Object?>{
    'uniqueObjectCount': 8,
    'uniqueContentBytes': 8192,
    'protectedObjectCount': 2,
    'protectedContentBytes': 128,
    'refetchableObjectCount': 6,
    'refetchableContentBytes': 8064,
    'uniqueMediaCount': 1,
    'mediaLogicalBytes': 1024,
    'pinnedMediaCount': 1,
  },
  'physical': physicalUsage(),
  'includes': 'active account only',
};

const alice =
    'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';

Map<String, Map<String, Object?>> storageResponses() =>
    <String, Map<String, Object?>>{
      'storage.summary': storageSummaryJson(),
      'storage.people': <String, Object?>{
        'nonAdditive': true,
        'people': <Object>[
          <String, Object?>{'pubkey': alice, 'usage': usageJson()},
        ],
      },
      'storage.tags': <String, Object?>{
        'nonAdditive': true,
        'tags': <Object>[
          <String, Object?>{
            'groupId': 'exact:music',
            'groupKind': 'exact-tag',
            'exactTags': <Object>['music'],
            ...usageJson(),
          },
        ],
      },
      'storage.categories': <String, Object?>{
        'nonAdditive': true,
        'categories': <Object>[
          <String, Object?>{
            'category': 'timeline',
            'includes': 'posts and comments',
            ...usageJson(),
          },
          <String, Object?>{
            'category': 'wiki',
            'includes': 'wiki revisions',
            ...usageJson(objects: 1),
          },
          <String, Object?>{
            'category': 'foreign-social-evidence',
            'includes': 'foreign ratings',
            ...usageJson(objects: 1),
          },
        ],
      },
      'storage.media': <String, Object?>{
        'items': <Object>[storedMediaJson()],
        'totalCount': 1,
        'total': mediaPhysical(),
        'nonAdditiveAttribution': true,
      },
      'storage.protected': <String, Object?>{
        'rows': <Object>[
          <String, Object?>{
            'kind': 'self-authored',
            'objectCount': 2,
            'logicalBytes': 128,
            'physicalBytes': measurement(null),
            'includes': 'own records',
            'reason': 'protected',
          },
        ],
      },
      'media.stats': <String, Object?>{
        'totalBytes': 1024,
        'pinnedBytes': 1024,
        'pinnedCount': 1,
        'cacheCount': 0,
        'totalCount': 1,
        'latestLastAccessUnix': 1700000000,
        'physical': mediaPhysical(),
        'physicalSemantics': 'actual files',
        'authorshipSemantics': 'pin is not authorship',
      },
    };

Map<String, Object?> storedMediaJson() => <String, Object?>{
  'sha256': '0123456789abcdef0123456789abcdef',
  'cid': 'bafy-test',
  'logicalBytes': 1024,
  'actualBytes': measurement(1024),
  'pinned': true,
  'protection': 'explicitly-pinned',
  'retentionLabel': 'pinned',
  'authorshipLabel': 'see signed attribution',
  'lastAccessUnix': 1700000000,
  'attributions': <Object>[
    <String, Object?>{
      'referenceId': 'note-1',
      'author': alice,
      'exactTags': <Object>['music', 'festival'],
    },
  ],
};

Map<String, Object?> retentionGetJson() => <String, Object?>{
  'config': <String, Object?>{
    'perFriend': 100,
    'perTag': 200,
    'global': <String, Object?>{'maxEvictableMediaBytes': 2147483648},
    'personDefaults': <String, Object?>{'maxUniqueItems': 100},
    'tagDefaults': <String, Object?>{'maxUniqueItems': 200},
    'scopes': <String, Object?>{},
  },
  'storedPosts': 8,
  'activeInterests': <Object>[],
};

Map<String, Object?> retentionPlanJson({
  String status = 'prepared-but-unapplied',
  bool partial = false,
  bool requiresConfirmation = true,
}) => <String, Object?>{
  'planId': 'plan-1',
  'status': partial ? 'partial' : status,
  'preparedAt': 1700000000,
  'proposedConfig': (retentionGetJson()['config']! as Map)
      .cast<String, Object?>(),
  'requiresConfirmation': requiresConfirmation,
  'selected': <Object>[
    <String, Object?>{
      'objectId': 'note-1',
      'kind': 'post',
      'status': 'selected',
      'controllingScopes': <Object>['exact-tag:music'],
      'likelyRefetch': true,
      'protected': false,
      'bytes': 128,
    },
    <String, Object?>{
      'objectId': 'own-1',
      'kind': 'post',
      'status': 'reported',
      'reason': 'protected-outside-cache-budget',
      'protected': true,
      'bytes': 64,
    },
  ],
  'removed': <Object>[],
  'retainSkips': <Object>[],
  'scopes': <Object>[
    <String, Object?>{
      'scope': 'exact-tag:music',
      'kind': 'exact-tag',
      'explicit': true,
      'uniqueItems': 8,
      'eligibleItems': 7,
      'limits': <String, Object?>{'maxUniqueItems': 2},
      'status': 'over-cap',
      'outOfCap': true,
    },
  ],
  'uniqueCandidateCount': 1,
  'excessUniqueItems': 1,
  'currentEvictableMediaBytes': 1024,
  'targetEvictableMediaBytes': 512,
  'excessEvictableMediaBytes': 512,
  'mediaSelected': <Object>[
    <String, Object?>{'cid': 'bafy-test', 'sha256': 'abc', 'bytes': 512},
  ],
  'mediaState': 'available',
  'execution': <String, Object?>{
    'logicalRemoved': partial ? 0 : 1,
    'orphansRemoved': 0,
    'rebuildableRemoved': 0,
    'skippedProtected': 1,
    'partialFailures': partial
        ? <Object>['media permission denied']
        : <Object>[],
  },
  'mediaRemovedBytes': partial ? 0 : 512,
};

Map<String, Object?> purgePreviewJson() => <String, Object?>{
  'scope': 'exact-tag',
  'part': 'both',
  'activeAccountRechecked': true,
  'objects': <Object>[],
  'media': <Object>[],
  'uniqueObjectCount': 3,
  'uniqueLogicalContentBytes': 2048,
  'uniqueMediaItemCount': 2,
  'uniqueMediaLogicalBytes': 3072,
  'multiTagObjectCount': 2,
  'sharedMediaItemCount': 1,
  'sharedMediaLogicalBytes': 1024,
  'protectedExclusions': <Object>[
    <String, Object?>{
      'kind': 'post',
      'reason': 'self-authored-record',
      'objectCount': 1,
      'mediaItemCount': 0,
      'logicalBytes': 128,
    },
  ],
  'likelyRefetchObjectCount': 2,
  'likelyRefetchMediaCount': 1,
  'rediscoveryGuaranteed': false,
  'rediscoverySemantics': 'possible, not guaranteed',
};

Map<String, Object?> purgeResultJson({
  bool partial = false,
  int? physical = 256,
}) => <String, Object?>{
  'activeAccountRechecked': true,
  'complete': !partial,
  'partial': partial,
  'uniqueObjectsRemoved': 3,
  'logicalContentBytesRemoved': 2048,
  'uniqueMediaItemsRemoved': 2,
  'mediaLogicalBytesRemoved': 3072,
  'databaseReusablePagesBefore': 1,
  'databaseReusablePagesAfter': 3,
  'databasePagesNewlyReusable': 2,
  'physicalBefore': physicalUsage(total: 4096),
  'physicalAfter': physicalUsage(
    total: physical == null ? null : 4096 - physical,
  ),
  'physicalBytesReclaimed': measurement(physical),
  'errors': partial
      ? <Object>[
          <String, Object?>{
            'scope': 'media',
            'code': 'permission-denied',
            'message': 'media could not be removed',
          },
        ]
      : <Object>[],
  'autoCompacted': false,
  'rediscoveryGuaranteed': false,
  'rediscoverySemantics': 'possible, not guaranteed',
};

Map<String, Object?> compactResultJson({
  String state = 'completed',
}) => <String, Object?>{
  'supported': state != 'unsupported',
  'state': state,
  'progress': <Object>[
    <String, Object?>{
      'stage': 'checkpoint-wal',
      'state': state == 'unsupported' ? 'unsupported' : 'completed',
    },
  ],
  'workingSpaceEstimate': measurement(state == 'unsupported' ? null : 4096),
  'workingSpaceSemantics': 'estimate only',
  'walCheckpointed': state == 'completed',
  'physicalBefore': physicalUsage(total: 4096),
  'physicalAfter': physicalUsage(total: 3072),
  'physicalBytesReclaimed': measurement(state == 'unsupported' ? null : 1024),
  'reducedPhysicalUsage': state == 'completed',
  'errors': state == 'unsupported'
      ? <Object>[
          <String, Object?>{
            'scope': 'compact',
            'code': 'unsupported-platform',
            'message': 'not supported',
          },
        ]
      : <Object>[],
  'automaticallyTriggered': false,
};
