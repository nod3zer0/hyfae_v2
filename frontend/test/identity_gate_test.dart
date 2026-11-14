// The identity gate (identity-presentation tickets 01+02): a name is
// the entry ticket to a feed slot. While profile fetches are in flight
// the page shows the loading state (never an npub wall); when they
// settle, named rows show and nameless ones defer; when nothing
// resolves to a name, the whole page renders (content beats
// emptiness). And once a profile lands, the row updates in place —
// no reopen.
import 'dart:ui' show Size;

import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/modules/twitter/twitter_feed_screen.dart';

import 'localized_app_harness.dart';

const String _namedAuthor =
    'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d4e6f708';
const String _otherNamed =
    'bb31......................a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e';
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

void main() {
  testWidgets('the gate defers nameless rows once any named author resolves', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'en',
    });
    await tester.binding.setSurfaceSize(const Size(390, 844));
    await pumpLocalizedApp(
      tester,
      const TwitterFeedScreen(initialTag: 'golang'),
      responses: <String, Map<String, Object?>>{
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
        // No profile.fetch registered: the nameless author's fetch
        // fails (the mock's ack-error path) — its row defers.
      },
    );
    await tester.pumpAndSettle();

    // The named author's post shows; the nameless row deferred.
    expect(find.text('named author post'), findsOneWidget);
    expect(find.text('nameless author post'), findsNothing);
  });

  testWidgets(
    'nothing resolves to a name: the full page renders (content beats emptiness)',
    (WidgetTester tester) async {
      SharedPreferences.setMockInitialValues(<String, Object>{
        'app_locale_preference': 'en',
      });
      await tester.binding.setSurfaceSize(const Size(390, 844));
      await pumpLocalizedApp(
        tester,
        const TwitterFeedScreen(initialTag: 'golang'),
        responses: <String, Map<String, Object?>>{
          'identity.whoami': <String, Object?>{
            'pubkey': 'localkey',
            'npub': 'npub1local',
          },
          'follow.list': <String, Object?>{'pubkeys': <String>[]},
          'post.feed': <String, Object?>{
            'posts': <Object>[
              _post('p-1', _namelessAuthor, 'first unnamed post'),
              _post('p-2', _otherNamed, 'second unnamed post'),
            ],
          },
          // No profile.fetch response registered: every fetch fails.
        },
      );
      await tester.pumpAndSettle();

      // The rare fallthrough: no name landed, so everything renders —
      // a working feed beats a polished empty state.
      expect(find.text('first unnamed post'), findsOneWidget);
      expect(find.text('second unnamed post'), findsOneWidget);
    },
  );

  testWidgets('a profile landing patches the row in place (no reopen)', (
    WidgetTester tester,
  ) async {
    final Map<String, Map<String, Object?>> responses =
        <String, Map<String, Object?>>{
          'identity.whoami': <String, Object?>{
            'pubkey': 'localkey',
            'npub': 'npub1local',
          },
          'follow.list': <String, Object?>{'pubkeys': <String>[]},
          'post.feed': <String, Object?>{
            'posts': <Object>[
              _post('p-named', _namedAuthor, 'named author post'),
            ],
          },
          // The fetch resolves after the page rendered (the gate kicked
          // it on first build): the row patches in place, no reopen.
          'profile.fetch': <String, Object?>{
            'name': 'Named Person',
            'avatarUrl': '',
          },
        };
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'en',
    });
    await tester.binding.setSurfaceSize(const Size(390, 844));
    await pumpLocalizedApp(
      tester,
      const TwitterFeedScreen(initialTag: 'golang'),
      responses: responses,
    );
    await tester.pumpAndSettle();

    // The profile event lands after the page rendered — the cache
    // patches, the row's name updates in place.
    expect(find.text('Named Person'), findsOneWidget);
  });
}
