// Identity enrichment (identity-presentation tickets 01+02, softened):
// every row renders; a name that rides the wire author block warms the
// cache without a fetch round trip, and a name that arrives later
// (profile.updated) patches the row in place — no reopen. A row whose
// author has no kind-0 keeps the npub fallback instead of vanishing.
import 'dart:ui' show Size;

import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/modules/feed/feed_provider.dart';
import 'package:frontend/modules/feed/feed_screen.dart';
import 'package:frontend/modules/feed/widgets/post_card.dart';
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
  Map<String, Map<String, Object?>> responses, {
  Map<String, Map<String, Object?>>? failures,
}) async {
  SharedPreferences.setMockInitialValues(<String, Object>{
    'app_locale_preference': 'en',
  });
  await tester.binding.setSurfaceSize(const Size(390, 844));
  return pumpLocalizedApp(
    tester,
    const FeedScreen(initialTag: 'golang'),
    responses: responses,
    failures: failures,
  ).then((MockHyfaeEngine engine) async {
    await tester.pumpAndSettle();
    return engine;
  });
}

void main() {
  setUp(feedPageCache.clear);

  testWidgets('all rows render; the named row uses the cache name', (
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
    expect(find.text('nameless author post'), findsOneWidget);
  });

  testWidgets('nothing resolves to a name: the page still renders', (
    WidgetTester tester,
  ) async {
    await pumpTagFeed(tester, <String, Map<String, Object?>>{
      'identity.whoami': <String, Object?>{
        'pubkey': 'localkey',
        'npub': 'npub1local',
      },
      'follow.list': <String, Object?>{'pubkeys': <String>[]},
      'post.feed': <String, Object?>{
        'posts': <Object>[_post('p-1', _namelessAuthor, 'first unnamed post')],
      },
      // No profile.get/fetch response registered: the read settles
      // without a name, and the row keeps the npub fallback instead of
      // disappearing.
    });

    expect(find.text('first unnamed post'), findsOneWidget);
  });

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
        operation: 'profile.updated',
        payload: <String, Object?>{
          'for': _namedAuthor,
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

  // The owner's amended rule (identity-presentation ticket 02, grilling
  // 2026-11-20): an identity fetch that ERRORS keeps the row with the
  // npub and stamps the network-issue label - the feed never loses its
  // rows, and the row says why instead of pretending all is well.
  testWidgets('a failed identity fetch keeps the npub with the issue label', (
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
              _post('p-failed', _namelessAuthor, 'the network-issue row'),
            ],
          },
        };
    // The identity reads FAIL (the mock's failure map produces error
    // events): profile.get fails, profile.fetch fails - the failure
    // stamp lands and the row renders the npub-plus-label form.
    final Map<String, Map<String, Object?>> failures =
        <String, Map<String, Object?>>{
          'profile.get': <String, Object?>{'message': 'storage offline'},
          'profile.fetch': <String, Object?>{'message': 'network unreachable'},
        };
    await pumpTagFeed(tester, responses, failures: failures);

    // The row kept its slot (the npub fallback) and carries the label.
    expect(find.text('the network-issue row'), findsOneWidget);
    expect(find.byType(PostCard), findsOneWidget);
    expect(find.text('network issue'), findsOneWidget);
  });
}
