// network-map-v2 ticket 03: the map's filters — each axis slices the
// model correctly, relays drop out when their users empty, the sheet
// round-trips through the provider, and the count/empty copy stays
// honest.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:frontend/modules/profile/network_graph_provider.dart';
import 'package:frontend/modules/profile/network_map_filter.dart';
import 'package:frontend/modules/profile/network_map_filter_sheet.dart';
import 'package:frontend/modules/profile/network_map_screen.dart';

import 'localized_app_harness.dart';

const String _selfPubkey =
    'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
const String _alicePubkey = 'person-alice-pubkey-0000000000000000000000000';
const String _bobPubkey = 'person-bob-pubkey-00000000000000000000000000';
const String _carolPubkey = 'person-carol-pubkey-00000000000000000000000';

NetworkGraphPerson _person(
  String pubkey,
  String name, {
  bool followed = false,
  bool follower = false,
  double trust = 0,
  bool trustFound = false,
  Map<String, double> trustTags = const <String, double>{},
  double agreement = 0,
  bool agreementFound = false,
}) {
  return NetworkGraphPerson(
    pubkey: pubkey,
    name: name,
    followed: followed,
    follower: follower,
    trust: trust,
    trustFound: trustFound,
    trustTags: trustTags,
    agreement: agreement,
    agreementFound: agreementFound,
  );
}

NetworkGraph _graph(
  List<NetworkGraphPerson> people, {
  List<NetworkGraphRelay> relays = const <NetworkGraphRelay>[],
  List<NetworkGraphSelfRelay> selfRelays = const <NetworkGraphSelfRelay>[],
}) {
  return NetworkGraph(
    self: _selfPubkey,
    people: people,
    follows: const <NetworkGraphFollow>[],
    relays: relays,
    selfRelays: selfRelays,
  );
}

void main() {
  // The filter model, pinned axis by axis.
  group('NetworkMapFilter.apply', () {
    final NetworkGraphPerson alice = _person(
      _alicePubkey,
      'Alice',
      followed: true,
      trust: 0.8,
      trustFound: true,
      trustTags: <String, double>{'rust': 0.9},
      agreement: 0.5,
      agreementFound: true,
    );
    final NetworkGraphPerson bob = _person(
      _bobPubkey,
      'Bob',
      follower: true,
      trust: 0.2,
      trustFound: true,
      trustTags: <String, double>{'go': 0.5},
      agreement: -0.5,
      agreementFound: true,
    );
    final NetworkGraphPerson carol = _person(_carolPubkey, 'Carol');

    final NetworkGraph graph = _graph(
      <NetworkGraphPerson>[alice, bob, carol],
      relays: <NetworkGraphRelay>[
        NetworkGraphRelay(
          url: 'wss://relay.example',
          kind: 'inbox',
          users: <String>[_alicePubkey],
        ),
        NetworkGraphRelay(
          url: 'wss://other.example',
          kind: 'outbox',
          users: <String>[_bobPubkey],
        ),
      ],
      selfRelays: <NetworkGraphSelfRelay>[
        const NetworkGraphSelfRelay(
          url: 'wss://own.example',
          kind: 'inbox',
          disabled: false,
        ),
        const NetworkGraphSelfRelay(
          url: 'wss://own-out.example',
          kind: 'outbox',
          disabled: false,
        ),
      ],
    );

    test('the zero state passes everything through', () {
      final NetworkGraph out = const NetworkMapFilter().apply(graph);
      expect(out.people, hasLength(3));
      expect(out.relays, hasLength(2));
      expect(out.selfRelays, hasLength(2));
    });

    test('search matches names and public keys case-insensitively', () {
      expect(
        const NetworkMapFilter(
          query: '  ALI ',
        ).apply(graph).people.map((NetworkGraphPerson p) => p.name),
        <String>['Alice'],
      );
      expect(
        NetworkMapFilter(
          query: _bobPubkey.substring(0, 14).toUpperCase(),
        ).apply(graph).people.map((NetworkGraphPerson p) => p.name),
        <String>['Bob'],
      );
    });

    test('min trust filters by stated trust only', () {
      final NetworkGraph out = const NetworkMapFilter(
        minTrust: 0.5,
      ).apply(graph);
      // Alice (0.8) passes; bob (0.2) and carol (absent) drop.
      expect(out.people.map((NetworkGraphPerson p) => p.name), <String>[
        'Alice',
      ]);
    });

    test('the untrusted toggle admits absent trust, not low trust', () {
      final NetworkGraph out = const NetworkMapFilter(
        minTrust: 0.5,
        includeUntrusted: true,
      ).apply(graph);
      // Carol has NO trust stated — the toggle admits her. Bob's 0.2
      // is a stated low trust and stays out.
      expect(out.people.map((NetworkGraphPerson p) => p.name).toSet(), <String>{
        'Alice',
        'Carol',
      });
    });

    test('min agreement filters by rating, absent excluded by default', () {
      final NetworkGraph out = const NetworkMapFilter(
        minAgreement: 0,
      ).apply(graph);
      expect(out.people.map((NetworkGraphPerson p) => p.name), <String>[
        'Alice',
      ]);
    });

    test('the unrated toggle admits never-rated people', () {
      final NetworkGraph out = const NetworkMapFilter(
        minAgreement: 0,
        includeUnrated: true,
      ).apply(graph);
      expect(out.people.map((NetworkGraphPerson p) => p.name).toSet(), <String>{
        'Alice',
        'Carol',
      });
    });

    test('tags are any-of over the per-tag trust map', () {
      final NetworkGraph out = const NetworkMapFilter(
        tags: <String>{'go'},
      ).apply(graph);
      expect(out.people.map((NetworkGraphPerson p) => p.name), <String>['Bob']);
    });

    test('relationship switches', () {
      expect(
        const NetworkMapFilter(
          followedOnly: true,
        ).apply(graph).people.map((NetworkGraphPerson p) => p.name),
        <String>['Alice'],
      );
      expect(
        const NetworkMapFilter(
          followerOnly: true,
        ).apply(graph).people.map((NetworkGraphPerson p) => p.name),
        <String>['Bob'],
      );
    });

    test('a relay drops out when its users empty under the filter', () {
      // Everyone except alice hidden: her relay stays, bob's (with no
      // shown users) drops.
      final NetworkGraph out = const NetworkMapFilter(
        followedOnly: true,
      ).apply(graph);
      expect(out.relays.map((NetworkGraphRelay r) => r.url), <String>[
        'wss://relay.example',
      ]);
    });

    test('relay-kind switches cut peer and own relays alike', () {
      final NetworkGraph out = const NetworkMapFilter(
        showOutboxRelays: false,
      ).apply(graph);
      expect(out.relays.map((NetworkGraphRelay r) => r.url), <String>[
        'wss://relay.example',
      ]);
      expect(out.selfRelays.map((NetworkGraphSelfRelay r) => r.url), <String>[
        'wss://own.example',
      ]);
    });

    test('general self relays ignore the inbox/outbox switches', () {
      final NetworkGraph withGeneral = _graph(
        <NetworkGraphPerson>[alice],
        selfRelays: const <NetworkGraphSelfRelay>[
          NetworkGraphSelfRelay(
            url: 'wss://gen.example',
            kind: 'general',
            disabled: false,
          ),
        ],
      );
      final NetworkGraph out = const NetworkMapFilter(
        showInboxRelays: false,
        showOutboxRelays: false,
      ).apply(withGeneral);
      expect(out.selfRelays, hasLength(1));
    });
  });

  test('graphTagUnion collects the tags across people', () {
    final NetworkGraph graph = _graph(<NetworkGraphPerson>[
      _person(
        _alicePubkey,
        'Alice',
        trustFound: true,
        trustTags: <String, double>{'rust': 0.9, 'crypto': 0.5},
      ),
      _person(
        _bobPubkey,
        'Bob',
        trustFound: true,
        trustTags: <String, double>{'go': 0.5},
      ),
    ]);
    expect(graphTagUnion(graph), <String>{'rust', 'crypto', 'go'});
  });

  testWidgets('the sheet round-trips: open, filter by tag, the map updates', (
    WidgetTester tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(400, 2000));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    await pumpLocalizedApp(
      tester,
      const NetworkMapScreen(),
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'success': true,
          'pubkey': _selfPubkey,
          'npub': 'npub1aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
        },
        'follow.list': <String, Object?>{
          'success': true,
          'pubkeys': <String>[_alicePubkey, _bobPubkey],
        },
        'profile.get': <String, Object?>{
          'success': true,
          'name': '',
          'avatarUrl': '',
        },
        'rendezvous.graph': <String, Object?>{
          'self': _selfPubkey,
          'people': <Map<String, Object?>>[
            <String, Object?>{
              'pubkey': _alicePubkey,
              'name': 'Alice',
              'followed': true,
              'follower': false,
              'trust': 0.8,
              'trustFound': true,
              'trustTags': <String, double>{'rust': 0.9},
              'agreement': 0,
              'agreementFound': false,
            },
            <String, Object?>{
              'pubkey': _bobPubkey,
              'name': 'Bob',
              'followed': true,
              'follower': false,
              'trust': 0.5,
              'trustFound': true,
              'trustTags': <String, double>{'go': 0.5},
              'agreement': 0,
              'agreementFound': false,
            },
          ],
          'relays': <Map<String, Object?>>[],
          'selfRelays': <Map<String, Object?>>[],
        },
      },
    );
    await tester.pumpAndSettle(const Duration(seconds: 1));

    expect(find.text('Alice'), findsOneWidget);
    expect(find.text('Bob'), findsOneWidget);

    // Open the filter sheet, select the 'rust' tag chip.
    await tester.tap(find.byTooltip('Filter the map'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('rust'));
    await tester.pumpAndSettle();

    // The count line reads before closing.
    expect(find.textContaining('Showing one person'), findsOneWidget);
    await tester.tap(find.text('Done'));
    await tester.pumpAndSettle(const Duration(seconds: 1));

    // Alice stays, Bob is filtered out.
    expect(find.text('Alice'), findsOneWidget);
    expect(find.text('Bob'), findsNothing);

    // Reset clears the prior tag and the search controller, then a
    // case-insensitive name query selects Bob without another engine read.
    await tester.tap(find.byTooltip('Filter the map'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Reset'));
    await tester.pumpAndSettle();
    expect(find.textContaining('Showing 2 people'), findsOneWidget);
    await tester.enterText(find.byType(TextField), 'BOB');
    await tester.pumpAndSettle();
    expect(find.textContaining('Showing one person'), findsOneWidget);
    await tester.tap(find.text('Done'));
    await tester.pumpAndSettle(const Duration(seconds: 1));
    final ProviderContainer container = ProviderScope.containerOf(
      tester.element(find.byType(NetworkMapScreen)),
    );
    expect(container.read(networkMapFilterProvider).query, 'BOB');
    expect(
      container
          .read(filteredGraphProvider)
          .value
          ?.people
          .map((NetworkGraphPerson p) => p.name),
      <String>['Bob'],
    );
    expect(find.text('Alice'), findsNothing);
    expect(find.text('Bob'), findsOneWidget);
  });

  testWidgets(
    'a filter that hides everyone shows honest copy, not a blank map',
    (WidgetTester tester) async {
      await tester.binding.setSurfaceSize(const Size(400, 2000));
      addTearDown(() => tester.binding.setSurfaceSize(null));

      await pumpLocalizedApp(
        tester,
        const NetworkMapScreen(),
        responses: <String, Map<String, Object?>>{
          'identity.whoami': <String, Object?>{
            'success': true,
            'pubkey': _selfPubkey,
            'npub':
                'npub1aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
          },
          'follow.list': <String, Object?>{
            'success': true,
            'pubkeys': <String>[_alicePubkey],
          },
          'profile.get': <String, Object?>{
            'success': true,
            'name': '',
            'avatarUrl': '',
          },
          'rendezvous.graph': <String, Object?>{
            'self': _selfPubkey,
            'people': <Map<String, Object?>>[
              <String, Object?>{
                'pubkey': _alicePubkey,
                'name': 'Alice',
                'followed': false,
                'follower': false,
                'trust': 0.5,
                'trustFound': true,
                'trustTags': <String, double>{},
                'agreement': 0,
                'agreementFound': false,
              },
            ],
            'relays': <Map<String, Object?>>[],
            'selfRelays': <Map<String, Object?>>[],
          },
        },
      );
      await tester.pumpAndSettle(const Duration(seconds: 1));

      // Followed-only hides the sole, unfollowed person; the sheet drives
      // the provider, the map follows.
      await tester.tap(find.byTooltip('Filter the map'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Only people I follow'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Done'));
      await tester.pumpAndSettle(const Duration(seconds: 1));

      expect(find.textContaining('The filters hide everyone'), findsOneWidget);
      expect(find.text('Alice'), findsNothing);
    },
  );
}
