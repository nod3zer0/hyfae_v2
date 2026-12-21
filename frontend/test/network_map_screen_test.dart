// network-map-v2 ticket 02: the network map screen — the restore of
// the profile-screen graph over the real rendezvous.graph read. The
// provider parses the op's payload into the model, the screen renders
// self + people + relay nodes from it, tap-through opens the profile,
// and the own-profile tile opens the map (absent on other profiles).
import 'dart:async';
import 'dart:ui' show PointerDeviceKind;

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/l10n/generated/app_localizations_en.dart';
import 'package:frontend/modules/network/relay_detail_screen.dart';
import 'package:frontend/modules/profile/network_graph_provider.dart';
import 'package:frontend/modules/profile/network_map_screen.dart';
import 'package:frontend/modules/profile/profile_screen.dart';
import 'package:graphview/GraphView.dart';

import 'localized_app_harness.dart';

const String _selfPubkey =
    'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';

Map<String, Object?> _graphResponse({
  List<Map<String, Object?>> people = const <Map<String, Object?>>[],
  List<Map<String, Object?>> follows = const <Map<String, Object?>>[],
  List<Map<String, Object?>> relays = const <Map<String, Object?>>[],
  List<Map<String, Object?>> selfRelays = const <Map<String, Object?>>[],
}) {
  return <String, Object?>{
    'self': _selfPubkey,
    'people': people,
    'follows': follows,
    'relays': relays,
    'selfRelays': selfRelays,
  };
}

const Map<String, Map<String, Object?>> _baseResponses =
    <String, Map<String, Object?>>{
      'identity.whoami': <String, Object?>{
        'success': true,
        'pubkey': _selfPubkey,
        'npub': 'npub1aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
      },
      'follow.list': <String, Object?>{
        'success': true,
        'pubkeys': <String>['person-alice-pubkey-0000000000000000000000000'],
      },
      'profile.get': <String, Object?>{
        'success': true,
        'name': '',
        'avatarUrl': '',
      },
    };

void main() {
  testWidgets(
    'the map renders self, people, and relay nodes from the graph read',
    (WidgetTester tester) async {
      await tester.binding.setSurfaceSize(const Size(800, 2000));

      await pumpLocalizedApp(
        tester,
        const NetworkMapScreen(),
        responses: <String, Map<String, Object?>>{
          ..._baseResponses,
          'rendezvous.graph': _graphResponse(
            people: <Map<String, Object?>>[
              <String, Object?>{
                'pubkey': 'person-alice-pubkey-0000000000000000000000000',
                'name': 'Alice',
                'followed': true,
                'follower': false,
                'friend': '',
                'trust': 0.7,
                'trustFound': true,
                'trustTags': <String, double>{'rust': 0.9},
                'agreement': 0.5,
                'agreementFound': true,
              },
              <String, Object?>{
                'pubkey': 'person-bob-pubkey-00000000000000000000000000',
                'name': '',
                'followed': false,
                'follower': true,
                'friend': 'accepted',
                'trust': 0,
                'trustFound': false,
                'trustTags': <String, double>{},
                'agreement': 0,
                'agreementFound': false,
              },
            ],
            relays: <Map<String, Object?>>[
              <String, Object?>{
                'url': 'wss://relay.example',
                'kind': 'outbox',
                'users': <String>[
                  'person-alice-pubkey-0000000000000000000000000',
                ],
              },
            ],
            selfRelays: <Map<String, Object?>>[
              <String, Object?>{
                'url': 'wss://own.relay.example',
                'kind': 'inbox',
                'disabled': false,
              },
            ],
          ),
        },
      );
      await tester.pumpAndSettle(const Duration(seconds: 1));

      // Relay chips stay glyph-only; semantics carry the host name.
      expect(find.text('You'), findsOneWidget);
      expect(find.text('Alice'), findsOneWidget);
      // Bob has no stored name: the short-key fallback, 8 hex chars of
      // his pubkey.
      expect(find.text('person-b'), findsOneWidget);
      expect(find.bySemanticsLabel('relay.example'), findsOneWidget);
      expect(find.bySemanticsLabel('own.relay.example'), findsOneWidget);

      final TestGesture hover = await tester.createGesture(
        kind: PointerDeviceKind.mouse,
      );
      await hover.addPointer(location: Offset.zero);
      addTearDown(hover.removePointer);
      await hover.moveTo(
        tester.getCenter(find.bySemanticsLabel('relay.example')),
      );
      await tester.pumpAndSettle(const Duration(seconds: 1));
      expect(tester.takeException(), isNull);
      expect(find.byType(GraphView), findsOneWidget);
      expect(find.text('Alice'), findsOneWidget);

      await tester.tap(find.bySemanticsLabel('relay.example'));
      await tester.pumpAndSettle(const Duration(seconds: 1));
      expect(find.byType(RelayDetailScreen), findsOneWidget);
    },
  );

  testWidgets(
    'people name direct follows and second hops keep their real parent',
    (WidgetTester tester) async {
      Map<String, Object?> person(String pubkey, String name, bool followed) =>
          <String, Object?>{
            'pubkey': pubkey,
            'name': name,
            'followed': followed,
            'follower': false,
            'trust': 0,
            'trustFound': false,
            'trustTags': <String, double>{},
            'agreement': 0,
            'agreementFound': false,
          };

      await tester.binding.setSurfaceSize(const Size(400, 2000));
      await pumpLocalizedApp(
        tester,
        const NetworkMapScreen(),
        responses: <String, Map<String, Object?>>{
          ..._baseResponses,
          'rendezvous.graph': _graphResponse(
            people: <Map<String, Object?>>[
              person('alice-pubkey', 'Alice', true),
              person('bob-pubkey', 'Bob', false),
              person('carol-pubkey', 'Carol', false),
            ],
            follows: <Map<String, Object?>>[
              <String, Object?>{'from': _selfPubkey, 'to': 'alice-pubkey'},
              <String, Object?>{'from': 'alice-pubkey', 'to': 'bob-pubkey'},
            ],
          ),
        },
      );
      await tester.pumpAndSettle(const Duration(seconds: 1));

      expect(find.text('Following'), findsOneWidget);
      expect(find.text('Via Alice'), findsOneWidget);
      expect(find.text('Not followed'), findsOneWidget);

      final GraphView graphView = tester.widget<GraphView>(
        find.byType(GraphView),
      );
      final Set<String> visibleFollowEdges = graphView.graph.edges
          .where((Edge edge) => edge.paint?.strokeWidth != 0)
          .where((Edge edge) {
            final String source = edge.source.key!.value.toString();
            return source == 'self' || source.startsWith('person:');
          })
          .where(
            (Edge edge) =>
                edge.destination.key!.value.toString().startsWith('person:'),
          )
          .map(
            (Edge edge) =>
                '${edge.source.key!.value}:${edge.destination.key!.value}',
          )
          .toSet();
      expect(visibleFollowEdges, <String>{
        'self:person:alice-pubkey',
        'person:alice-pubkey:person:bob-pubkey',
      });
    },
  );

  testWidgets('tapping a person node opens their profile', (
    WidgetTester tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(400, 2000));

    await pumpLocalizedApp(
      tester,
      const NetworkMapScreen(),
      responses: <String, Map<String, Object?>>{
        ..._baseResponses,
        'rendezvous.graph': _graphResponse(
          people: <Map<String, Object?>>[
            <String, Object?>{
              'pubkey': 'person-alice-pubkey-0000000000000000000000000',
              'name': 'Alice',
              'followed': true,
              'follower': false,
              'friend': '',
              'trust': 0.7,
              'trustFound': true,
              'trustTags': <String, double>{},
              'agreement': 0,
              'agreementFound': false,
            },
          ],
        ),
      },
    );
    await tester.pumpAndSettle(const Duration(seconds: 1));

    await tester.tap(find.text('Alice'));
    await tester.pumpAndSettle(const Duration(seconds: 1));

    expect(find.byType(ProfileScreen), findsOneWidget);
  });

  testWidgets('the map opens centered on self with the people ring in view', (
    WidgetTester tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(400, 600));

    await pumpLocalizedApp(
      tester,
      const NetworkMapScreen(),
      responses: <String, Map<String, Object?>>{
        ..._baseResponses,
        'rendezvous.graph': _graphResponse(
          people: <Map<String, Object?>>[
            <String, Object?>{
              'pubkey': 'person-alice-pubkey-0000000000000000000000000',
              'name': 'Alice',
              'followed': true,
              'follower': false,
              'friend': '',
              'trust': 0.7,
              'trustFound': true,
              'trustTags': <String, double>{},
              'agreement': 0,
              'agreementFound': false,
            },
          ],
        ),
      },
    );
    await tester.pumpAndSettle(const Duration(seconds: 1));

    final Rect viewport = tester.getRect(find.byType(InteractiveViewer));
    final Offset you = tester.getCenter(find.text('You'));
    expect(
      you.dx,
      closeTo(viewport.center.dx, 1),
      reason: 'self must open at the viewport\'s horizontal center',
    );
    expect(
      you.dy,
      closeTo(viewport.center.dy, 1),
      reason: 'self must open at the viewport\'s vertical center',
    );

    // The people ring scales into view, including the whole chip rather
    // than merely its center or an offstage widget entry.
    final Rect alice = tester.getRect(find.text('Alice'));
    expect(
      viewport.contains(alice.topLeft) && viewport.contains(alice.bottomRight),
      isTrue,
      reason: 'the people ring must open fully inside the viewport',
    );
  });

  testWidgets('dragging the canvas pans the map', (WidgetTester tester) async {
    await tester.binding.setSurfaceSize(const Size(400, 600));

    await pumpLocalizedApp(
      tester,
      const NetworkMapScreen(),
      responses: <String, Map<String, Object?>>{
        ..._baseResponses,
        'rendezvous.graph': _graphResponse(
          people: <Map<String, Object?>>[
            <String, Object?>{
              'pubkey': 'person-alice-pubkey-0000000000000000000000000',
              'name': 'Alice',
              'followed': true,
              'follower': false,
              'friend': '',
              'trust': 0.7,
              'trustFound': true,
              'trustTags': <String, double>{},
              'agreement': 0,
              'agreementFound': false,
            },
          ],
          relays: <Map<String, Object?>>[
            <String, Object?>{
              'url': 'wss://relay.example',
              'kind': 'outbox',
              'users': <String>[
                'person-alice-pubkey-0000000000000000000000000',
              ],
            },
          ],
        ),
      },
    );
    await tester.pumpAndSettle(const Duration(seconds: 1));

    // Pan is a zoomed-in interaction: the open scale fits the people
    // ring into the viewport with its margin, which leaves the viewer
    // ~no pan runway — a drag there clamps to nothing (this test's own
    // failure proved it). Zoom the controller first, then drag.
    final InteractiveViewer viewer = tester.widget<InteractiveViewer>(
      find.byType(InteractiveViewer),
    );
    final TransformationController controller =
        viewer.transformationController!;
    final Matrix4 zoomed = controller.value.clone();
    zoomed.setEntry(0, 0, zoomed.entry(0, 0) * 2);
    zoomed.setEntry(1, 1, zoomed.entry(1, 1) * 2);
    controller.value = zoomed;
    await tester.pumpAndSettle(const Duration(seconds: 1));

    final Rect before = tester.getRect(find.text('You'));

    // A drag on the canvas must pan the map: the self node's screen
    // position moves with the drag, not stuck at the origin.
    await tester.drag(find.byType(InteractiveViewer), const Offset(-120, -80));
    await tester.pumpAndSettle(const Duration(seconds: 1));

    final Rect after = tester.getRect(find.text('You'));
    expect(after.center, isNot(before.center));
    // The drag direction: dragging left moves the node left. The
    // vertical axis can clamp (a wide, short graph already fits the
    // viewport height), so only the x axis is asserted.
    expect(after.center.dx, lessThan(before.center.dx));
  });

  testWidgets('the empty state renders honest copy, no fabricated nodes', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const NetworkMapScreen(),
      responses: <String, Map<String, Object?>>{
        ..._baseResponses,
        'rendezvous.graph': _graphResponse(),
      },
    );
    await tester.pumpAndSettle(const Duration(seconds: 1));

    expect(find.byType(GraphView), findsNothing);
    expect(find.byKey(const ValueKey<String>('networkMapEmpty')), findsNothing);
    // The honest empty copy's first line.
    expect(find.textContaining('Nobody you know yet'), findsOneWidget);
  });

  testWidgets(
    'the own-profile tile opens the map; other profiles have no tile',
    (WidgetTester tester) async {
      await tester.binding.setSurfaceSize(const Size(400, 2000));

      // Own profile: the tile is present and opens the map.
      await pumpLocalizedApp(
        tester,
        const ProfileScreen(),
        responses: <String, Map<String, Object?>>{..._baseResponses},
      );
      await tester.pumpAndSettle(const Duration(seconds: 1));
      expect(find.text('Network map'), findsOneWidget);
      await tester.tap(find.text('Network map'));
      await tester.pumpAndSettle(const Duration(seconds: 1));
      expect(find.byType(NetworkMapScreen), findsOneWidget);
    },
  );

  testWidgets('another user profile shows no network-map tile', (
    WidgetTester tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(400, 2000));

    await pumpLocalizedApp(
      tester,
      const ProfileScreen(
        authorPubkey: 'person-alice-pubkey-0000000000000000000000000',
      ),
      responses: <String, Map<String, Object?>>{
        ..._baseResponses,
        'rendezvous.participation': <String, Object?>{'peers': <Object?>[]},
      },
    );
    await tester.pumpAndSettle(const Duration(seconds: 1));

    expect(tester.takeException(), isNull);
    // The graph read is self-perspective only — no entry on someone
    // else's profile (and no rendezvous.graph call either).
    expect(find.text('Network map'), findsNothing);
  });

  testWidgets('a dense people set opens with people in view, pan keeps them', (
    WidgetTester tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(1478, 784));
    await pumpLocalizedApp(
      tester,
      const NetworkMapScreen(),
      responses: <String, Map<String, Object?>>{
        ..._baseResponses,
        'rendezvous.graph': _graphResponse(
          people: <Map<String, Object?>>[
            for (int i = 0; i < 120; i++)
              <String, Object?>{
                'pubkey': 'person-$i-pubkey-00000000000000000000000000',
                'name': 'peer-$i',
                'followed': i < 30,
                'follower': false,
                'trust': 0.5,
                'trustFound': true,
                'trustTags': <String, dynamic>{},
                'agreement': 0,
                'agreementFound': false,
              },
          ],
        ),
      },
    );
    await tester.pumpAndSettle(const Duration(seconds: 3));
    // The FIRST version of the thinning put people on rings out to
    // radius 1870 while the opening scale fit the 220 constant: the
    // map OPENED with zero person chips in the viewport (only relay
    // glyphs — the owner's "shows this until I move it, then it's
    // totally empty", measured people-on-screen = 0). The fix grows
    // the ONE ring's radius with the count and scales the opening
    // viewport to the used radius, so people are in view at open and
    // stay in view through a pan.
    int onScreen() {
      int n = 0;
      for (int i = 0; i < 120; i++) {
        final hits = find.text('peer-$i').evaluate();
        final visible = hits.any((element) {
          final ro = element.renderObject;
          if (ro is! RenderBox || !ro.hasSize) return false;
          final pos = ro.localToGlobal(Offset.zero);
          return pos.dx < 1478 &&
              pos.dy < 784 &&
              pos.dx + ro.size.width > 0 &&
              pos.dy + ro.size.height > 0;
        });
        if (visible) n++;
      }
      return n;
    }

    expect(
      onScreen(),
      greaterThan(10),
      reason: 'the people ring must open in view (the glyphs-only bug)',
    );
    await tester.drag(find.byType(InteractiveViewer), const Offset(-300, -200));
    await tester.pumpAndSettle(const Duration(seconds: 1));
    expect(onScreen(), greaterThan(0), reason: 'pan must not empty the canvas');
    expect(tester.takeException(), isNull);
  });

  testWidgets('a dense relay set spreads over rings without overflow', (
    WidgetTester tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(400, 2000));
    await pumpLocalizedApp(
      tester,
      const NetworkMapScreen(),
      responses: <String, Map<String, Object?>>{
        ..._baseResponses,
        'rendezvous.graph': _graphResponse(
          relays: <Map<String, Object?>>[
            for (int i = 0; i < 90; i++)
              <String, Object?>{
                'url': 'wss://relay-$i.example',
                'kind': i.isEven ? 'inbox' : 'outbox',
                'users': <String>[],
              },
          ],
        ),
      },
    );
    await tester.pumpAndSettle(const Duration(seconds: 1));
    // Every relay is represented; the ring layout does not overflow the
    // render tree even when one ring cannot hold them all. The relay
    // name rides the tooltip now (glyph-only chips), so the reachability
    // probe finds the outermost relay by ITS tooltip.
    // The map pans: outer-ring relays are reachable, not silently dropped.
    for (
      int i = 0;
      i < 6 && find.bySemanticsLabel('relay-89.example').evaluate().isEmpty;
      i++
    ) {
      await tester.drag(
        find.byType(InteractiveViewer),
        const Offset(-400, -400),
      );
      await tester.pumpAndSettle(const Duration(milliseconds: 200));
    }
    expect(find.bySemanticsLabel('relay-89.example'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  test('the provider parses the op payload into the model', () {
    final Map<String, dynamic> payload = <String, dynamic>{
      'self': _selfPubkey,
      'people': <dynamic>[
        <String, dynamic>{
          'pubkey': 'person-alice-pubkey-0000000000000000000000000',
          'name': 'Alice',
          'followed': true,
          'follower': false,
          'friend': 'accepted',
          'trust': 0.7,
          'trustFound': true,
          'trustTags': <String, dynamic>{'rust': 0.9},
          'agreement': -0.25,
          'agreementFound': true,
        },
      ],
      'relays': <dynamic>[
        <String, dynamic>{
          'url': 'wss://relay.example',
          'kind': 'both',
          'users': <dynamic>['person-alice-pubkey-0000000000000000000000000'],
        },
      ],
      'selfRelays': <dynamic>[
        <String, dynamic>{
          'url': 'wss://own.relay.example',
          'kind': 'inbox',
          'disabled': true,
        },
      ],
    };

    // _parse is static; exercise it through the controller's contract
    // by building the model through the provider's parse path.
    final NetworkGraph graph = NetworkGraphController.parseForTest(payload);

    expect(graph.self, _selfPubkey);
    expect(graph.people, hasLength(1));
    final NetworkGraphPerson alice = graph.people.single;
    expect(alice.name, 'Alice');
    expect(alice.followed, isTrue);
    expect(alice.trustFound, isTrue);
    expect(alice.trust, 0.7);
    expect(alice.trustTags['rust'], 0.9);
    expect(alice.agreement, -0.25);
    expect(alice.agreementFound, isTrue);
    expect(alice.label, 'Alice');

    expect(graph.relays, hasLength(1));
    expect(graph.relays.single.host, 'relay.example');
    expect(graph.relays.single.kind, 'both');

    expect(graph.selfRelays, hasLength(1));
    expect(graph.selfRelays.single.disabled, isTrue);
    expect(graph.selfRelays.single.host, 'own.relay.example');
  });

  // live-app-fixes ticket 04: the observed wall of text was a raw
  // TimeoutException ("Future not complete"). A timeout is a handled
  // state with its own sentence; everything else keeps its detail for
  // bug reports.
  test('error copy: timeouts speak a sentence, other errors keep detail', () {
    final AppLocalizations l10n = AppLocalizationsEn();

    expect(
      networkMapErrorCopy(l10n, TimeoutException('Future not completed')),
      l10n.networkMapLoadTimedOut,
    );
    expect(
      networkMapErrorCopy(l10n, Exception('unknown module')),
      contains('unknown module'),
    );
  });
}
