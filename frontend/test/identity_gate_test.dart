// The identity gate (identity-presentation tickets 01+02, tightened):
// a name is the entry ticket to a feed slot. While profile reads are in
// flight the page shows the loading state (never an npub wall); when
// they settle, named rows show and nameless ones defer. A name that
// rides the wire author block warms the cache without a fetch round
// trip; a name that arrives later (profile.updated) patches the row in
// place — no reopen.
import 'dart:ui' show Size;

import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/modules/twitter/twitter_feed_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

import 'localized_app_harness.dart';

const String _namedAuthor =
    'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d4e6f708';
const String _namelessAuthor =
    'cc5531d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d4e6f7';

Map<String, Object?> _post(
  String id,
  String author,
  String content, {
  String? authorName,
}) => <String, Object?>{
  'note': <String, Object?>{
    'ID': id,
    'Content': content,
    'Timestamp': '2026-01-02T00:00:00Z',
    'Author': <String, Object?>{
      'Node': <String, Object?>{
        'Pubkey': author,
        if (authorName != null) 'Name': authorName,
      },
    },
    'Tags': <String>['golang'],
  },
  'numRaters': 0,
};

Future<MockHyfaeEngine> pumpTagFeed(
  WidgetTester tester,
  Map<String, Map<String, Object?>> responses,
) async {
  SharedPreferences.setMockInitialValues(<String, Object>{
    'app_locale_preference': 'en',
  });
  await tester.binding.setSurfaceSize(const Size(390, 844));
  return pumpLocalizedApp(
    tester,
    const TwitterFeedScreen(initialTag: 'golang'),
    responses: responses,
  ).then((MockHyfaeEngine engine) async {
    await tester.pumpAndSettle();
    return engine;
  });
}

void main() {
  testWidgets('the gate defers nameless rows once a named author resolves', (
    WidgetTester tester,
  ) async {
    await pumpTagFeed(tester, <String, Map<String, Object?>>{
      'identity.whoami': <String, Object?>{
        'pubkey': 'localkey',
        'npub': 'npub1local',
      },
      'follow.list': <String, Object?>{'pubkeys': <String>[]},
      'post.feed': <String, Object?>{
        'posts': <Object>[
          _post(
            'p-named',
            _namedAuthor,
            'named author post',
            authorName: 'Named Person',
          ),
          _post('p-nameless', _namelessAuthor, 'nameless author post'),
        ],
      },
    });

    expect(find.text('named author post'), findsOneWidget);
    expect(find.text('nameless author post'), findsNothing);
  });

  testWidgets(
    'nothing resolves to a name: no npub wall, the page stays empty',
    (WidgetTester tester) async {
      await pumpTagFeed(tester, <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'pubkey': 'localkey',
          'npub': 'npub1local',
        },
        'follow.list': <String, Object?>{'pubkeys': <String>[]},
        'post.feed': <String, Object?>{
          'posts': <Object>[
            _post('p-1', _namelessAuthor, 'first unnamed post'),
          ],
        },
        // No profile.get/fetch response registered: the read settles
        // without a name, and the row defers instead of rendering an npub.
      });

      expect(find.text('first unnamed post'), findsNothing);
    },
  );

  testWidgets('a profile event patches the row in place (no reopen)', (
    WidgetTester tester,
  ) async {
    final engine = await pumpTagFeed(tester, <String, Map<String, Object?>>{
      'identity.whoami': <String, Object?>{
        'pubkey': 'localkey',
        'npub': 'npub1local',
      },
      'follow.list': <String, Object?>{'pubkeys': <String>[]},
      'post.feed': <String, Object?>{
        'posts': <Object>[_post('p-named', _namedAuthor, 'named author post')],
      },
      // The author starts nameless; the kind-0 lands as an engine
      // notification after the page rendered.
    });
    expect(find.text('Named Person'), findsNothing);

    engine.emit(
      const EngineEvent(
        type: 'notification',
        module: 'profile',
        operation: 'updated',
        payload: <String, Object?>{
          'type': 'profile.updated',
          'payload': <String, Object?>{
            'pubkey': _namedAuthor,
            'name': 'Named Person',
            'avatarUrl': '',
          },
        },
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('Named Person'), findsOneWidget);
    expect(find.text('named author post'), findsOneWidget);
  });
}
