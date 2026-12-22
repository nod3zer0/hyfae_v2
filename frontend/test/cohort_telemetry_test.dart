import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/telemetry/cohort_telemetry.dart';
import 'package:frontend/shared/telemetry/telemetry_service.dart';

void main() {
  test(
    'identifiable cohort preserves names, follows, posts, and provenance',
    () {
      const alice =
          'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
      const bob =
          'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';
      const postID =
          'cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc';
      final snapshot = CohortSnapshot.fromJson(<String, Object?>{
        'self': <String, Object?>{'pubkey': alice, 'name': 'Alice Test'},
        'follows': <Object?>[
          <String, Object?>{'from': alice, 'to': bob},
        ],
        'relays': <Object?>[
          <String, Object?>{
            'url': 'wss://relay.example',
            'kind': 'both',
            'users': <Object?>[alice],
          },
        ],
        'ownRelays': <Object?>[
          <String, Object?>{
            'url': 'wss://own.example',
            'kind': 'outbox',
            'disabled': false,
          },
        ],
        'postCounts': <String, Object?>{'1': 1},
        'posts': <Object?>[
          <String, Object?>{
            'id': postID,
            'author': alice,
            'kind': 1,
            'tags': <Object?>['hyfae', 'garden'],
            'text': 'Hello named cohort',
            'createdAt': 1700000001,
            'seenOn': <Object?>['wss://relay.example'],
          },
        ],
      });
      final event = TelemetryEvent.cohort(snapshot);
      final json = event.toJson(installId: 'test-install', build: 'test-build');
      final cohort = json['cohort']! as Map<String, Object?>;
      expect((cohort['self']! as Map<String, Object?>)['name'], 'Alice Test');
      expect((cohort['self']! as Map<String, Object?>)['pubkey'], alice);
      expect(cohort['follows'], <Object?>[
        <String, Object?>{'from': alice, 'to': bob},
      ]);
      expect(cohort['posts'], <Object?>[
        <String, Object?>{
          'id': postID,
          'author': alice,
          'kind': 1,
          'tags': <String>['hyfae', 'garden'],
          'text': 'Hello named cohort',
          'createdAt': 1700000001,
          'seenOn': <String>['wss://relay.example'],
        },
      ]);
      expect((cohort['relays']! as List<Object?>).length, 2);
      expect(
        ((cohort['relays']! as List<Object?>)[1]!
            as Map<String, Object?>)['own'],
        isTrue,
      );
    },
  );

  test('calendar and repost details survive cohort encoding', () {
    const alice =
        'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
    const bob =
        'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';
    const eventID =
        'cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc';
    const repostID =
        'dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd';
    final snapshot = CohortSnapshot.fromJson(<String, Object?>{
      'self': <String, Object?>{'pubkey': alice, 'name': 'Alice Test'},
      'posts': <Object?>[
        <String, Object?>{
          'id': eventID,
          'author': alice,
          'kind': 31923,
          'title': 'Relay meetup',
          'location': 'Prague',
          'start': 1800000100,
          'end': 1800003700,
          'text': 'Bring a relay',
          'tags': <Object?>['hyfae-study'],
        },
        <String, Object?>{
          'id': repostID,
          'author': alice,
          'kind': 16,
          'targetId': eventID,
          'targetKind': 31923,
          'targetAuthor': bob,
          'title': 'Relay meetup',
          'text': 'Bring a relay',
        },
      ],
    });
    final encoded = snapshot.toJson();
    final posts = encoded['posts']! as List<Object?>;
    expect(posts[0], <String, Object?>{
      'id': eventID,
      'author': alice,
      'kind': 31923,
      'tags': <String>['hyfae-study'],
      'text': 'Bring a relay',
      'createdAt': 0,
      'seenOn': <String>[],
      'title': 'Relay meetup',
      'location': 'Prague',
      'start': 1800000100,
      'end': 1800003700,
    });
    expect(posts[1], <String, Object?>{
      'id': repostID,
      'author': alice,
      'kind': 16,
      'tags': <String>[],
      'text': 'Bring a relay',
      'createdAt': 0,
      'seenOn': <String>[],
      'title': 'Relay meetup',
      'targetId': eventID,
      'targetKind': 31923,
      'targetAuthor': bob,
    });
  });
}
