const String sharingPeer =
    'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';
const String sharingEventId =
    'b4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';
const String sharingMediaId =
    'c4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';
const String sharingDevicePubkey =
    'd4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';

Map<String, Object?> sharingPolicyJson() => <String, Object?>{
  'revision': 7,
  'enabled': true,
  'maxConcurrent': 64,
  'perRequesterConcurrent': 4,
  'rules': <Object?>[
    <String, Object?>{
      'id': 'default-distrusted',
      'enabled': true,
      'resource': <String, Object?>{'scope': 'all'},
      'audience': <String, Object?>{'kind': 'distrusted'},
      'discover': true,
      'serve': false,
    },
    <String, Object?>{
      'id': 'default-known',
      'enabled': true,
      'resource': <String, Object?>{'scope': 'all'},
      'audience': <String, Object?>{'kind': 'known'},
      'discover': true,
      'serve': true,
    },
    <String, Object?>{
      'id': 'default-welcome',
      'enabled': true,
      'resource': <String, Object?>{'scope': 'all'},
      'audience': <String, Object?>{'kind': 'unknown'},
      'discover': true,
      'serve': true,
      'mirror': true,
      'limit': <String, Object?>{
        'items': 32,
        'bytes': 4194304,
        'windowSeconds': 3600,
        'perRequester': true,
        'poolItems': 256,
        'poolBytes': 33554432,
        'poolWindowSeconds': 3600,
      },
    },
  ],
};

Map<String, Object?> sharingStatusJson() => <String, Object?>{
  'observedAt': 1766000000,
  'selfPubkey': sharingDevicePubkey,
  'familyId': sharingPeer,
  'rosterVersion': 3,
  'serving': true,
  'posture': 'full',
  'connectedRelays': 2,
  'knownRelays': 4,
  'usedBytes': 2048000,
  'dailyCapBytes': 20480000,
  'serveCapacity': 64,
  'events': <String, Object?>{
    'plane': 'events',
    'state': 'serving',
    'active': 2,
    'lastSuccessAt': 1765999900,
  },
  'media': <String, Object?>{
    'plane': 'media',
    'state': 'serving',
    'active': 1,
    'lastSuccessAt': 1765999800,
  },
  'sync': <String, Object?>{
    'plane': 'sync',
    'state': 'serving',
    'lastSuccessAt': 1765999700,
  },
  'mirror': <String, Object?>{
    'state': 'active',
    'pending': 1,
    'uploaded': 5,
    'failed': 0,
    'canceled': 0,
  },
  'coverage': <String, Object?>{
    'familyId': sharingPeer,
    'completeness': 'discovered',
    'discoveredEvents': 12,
    'targetEvents': -1,
    'heldEvents': 12,
    'referencedMedia': 7,
    'heldMedia': 5,
    'mediaBytes': 1500000,
    'pinnedMedia': 3,
    'latestEventAt': 1765999000,
  },
  'devices': <Object?>[
    <String, Object?>{
      'pubkey': sharingDevicePubkey,
      'deviceId': 'home-server',
      'revoked': false,
      'rosterVersion': 3,
      'capabilities': <String>['wantlist-v1', 'webrtc-media'],
      'presenceAt': 1765999800,
      'lastSuccessAt': 1765999900,
    },
  ],
};

Map<String, Object?> sharingContentJson() => <String, Object?>{
  'total': 2,
  'items': <Object?>[
    <String, Object?>{
      'resource': <String, Object?>{
        'eventId': sharingEventId,
        'author': sharingPeer,
        'kind': 1,
        'tags': <String>['mycology'],
        'bytes': 420,
        'authoredAt': 1765999000,
      },
      'plane': 'events',
      'retained': true,
      'shareable': true,
      'seeding': true,
      'activeSessions': 0,
      'lastServedAt': 1765999900,
      'bytesServed': 420,
    },
    <String, Object?>{
      'resource': <String, Object?>{
        'mediaSha256': sharingMediaId,
        'mediaCid': 'cid-one',
        'author': sharingPeer,
        'tags': <String>['mycology'],
        'bytes': 1500000,
        'authoredAt': 1765999000,
      },
      'plane': 'media',
      'retained': true,
      'pinned': true,
      'shareable': true,
      'seeding': true,
      'activeSessions': 1,
      'mirrorState': 'active',
      'lastServedAt': 1765999800,
      'bytesServed': 2048,
    },
  ],
};

Map<String, Object?> sharingActivityJson() => <String, Object?>{
  'observations': <Object?>[
    <String, Object?>{
      'at': '2026-12-20T12:00:00Z',
      'requester': sharingPeer,
      'resource': <String, Object?>{
        'mediaSha256': sharingMediaId,
        'mediaCid': 'cid-one',
        'author': sharingPeer,
        'bytes': 1500000,
      },
      'class': 2,
      'direction': 'out',
      'items': 1,
      'bytes': 2048,
      'ruleId': 'default-welcome',
      'reason': 'unknown',
    },
  ],
};

Map<String, Object?> sharingSimulationJson() => <String, Object?>{
  'decision': <String, Object?>{
    'verdict': 1,
    'reason': 'unknown',
    'ruleId': 'default-welcome',
    'explanation': 'resource event matched all; requester matched unknown',
    'content': <String, Object?>{'items': 32, 'bytes': 4194304},
    'locations': true,
  },
  'rule': <String, Object?>{
    'id': 'default-welcome',
    'enabled': true,
    'resource': <String, Object?>{'scope': 'all'},
    'audience': <String, Object?>{'kind': 'unknown'},
    'discover': true,
    'serve': true,
  },
};

Map<String, Object?> sharingDeviceProofJson() => <String, Object?>{
  'kind': 21011,
  'id': sharingEventId,
  'pubkey': sharingDevicePubkey,
  'created_at': 1766000000,
  'content':
      '{"v":1,"family":"$sharingPeer","device":"$sharingDevicePubkey","deviceId":"home-server","version":4}',
  'tags': <Object?>[
    <Object?>['family', sharingPeer],
    <Object?>['family-version', '4'],
  ],
  'sig': 'device-proof-signature',
};

Map<String, Object?> sharingRosterJson() => <String, Object?>{
  'kind': 11007,
  'id': sharingEventId,
  'pubkey': sharingPeer,
  'created_at': 1766000001,
  'content': '{"v":1,"family":"$sharingPeer","version":4,"devices":{}}',
  'tags': <Object?>[
    <Object?>['d', sharingPeer],
  ],
  'sig': 'social-roster-signature',
};

Map<String, Map<String, Object?>> sharingResponses() =>
    <String, Map<String, Object?>>{
      'sharing.status.get': sharingStatusJson(),
      'sharing.policy.get': <String, Object?>{'policy': sharingPolicyJson()},
      'sharing.policy.set': <String, Object?>{'policy': sharingPolicyJson()},
      'sharing.policy.reset': <String, Object?>{'policy': sharingPolicyJson()},
      'sharing.policy.simulate': sharingSimulationJson(),
      'retention.get': <String, Object?>{
        'perFriend': 100,
        'perTag': 200,
        'global': <String, Object?>{
          'maxEvictableMediaBytes': 536870912,
          'maxEvictableBytes': 805306368,
        },
        'personDefaults': <String, Object?>{
          'maxAuthoredAgeSeconds': 10368000,
          'maxUniqueItems': 100,
        },
        'tagDefaults': <String, Object?>{
          'maxAuthoredAgeSeconds': 5184000,
          'maxUniqueItems': 200,
        },
        'scopes': <String, Object?>{},
      },
      'retention.preview': <String, Object?>{
        'planId': 'plan-total-cache',
        'status': 'prepared-but-unapplied',
        'proposedConfig': <String, Object?>{
          'perFriend': 100,
          'perTag': 200,
          'global': <String, Object?>{'maxEvictableBytes': 1073741824},
        },
        'requiresConfirmation': false,
        'selected': <Object?>[],
        'removed': <Object?>[],
        'scopes': <Object?>[],
        'mediaSelected': <Object?>[],
        'mediaState': 'available',
        'execution': <String, Object?>{},
      },
      'net.dataSaver.get': <String, Object?>{
        'Policy': <String, Object?>{
          'MeteredPosture': 1,
          'UnmeteredPosture': 0,
          'BatteryPosture': 0,
          'BatteryThresholdPct': 0,
          'DailyCapBytes': 524288000,
          'ServeParticipation': true,
        },
        'Condition': <String, Object?>{
          'Metered': true,
          'Charging': false,
          'BatteryPct': 70,
        },
        'Posture': 1,
        'UsedBytes': 1048576,
        'DayStart': '2026-12-21T00:00:00Z',
      },
      'sharing.content.list': sharingContentJson(),
      'sharing.activity.list': sharingActivityJson(),
      'sharing.device.enroll': <String, Object?>{'roster': sharingRosterJson()},
      'sharing.device.revoke': <String, Object?>{'roster': sharingRosterJson()},
    };
