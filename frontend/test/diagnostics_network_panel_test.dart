// relays-as-trackers ticket 08's Network section on Settings → Diagnostics:
// the third copy button and the panels (reading / participation / serving /
// index) as the one net.state snapshot reports them — plus the participation
// readout's own wire contract, parsed from `rendezvous.participation`. The
// pins are the section's honesty rules, tested, not argued: a populated
// snapshot reads as the numbers the wire carried, the empty reading is a
// true statement rather than a complaint, a load failure keeps its words on
// the text tier with a way back - and the copy button pastes the wire
// truth, disabled until a snapshot exists to copy.
import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/settings/diagnostics_screen.dart';
import 'package:frontend/shared/diagnostics/diagnostics_store.dart';
import 'package:frontend/shared/l10n/locale_provider.dart';
import 'package:frontend/shared/telemetry/telemetry_service.dart';
import 'package:frontend/shared/utils/npub.dart' as npub;
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'localized_app_harness.dart';

const String _stranger =
    'cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc';

/// One populated coordination snapshot, shaped exactly as netstate.go's
/// JSON tags spell it (reading.pending.*, providing.*, indexing.ownList.*).
/// Every featured field the section draws is non-zero, so a panel that lost
/// a row is a red test rather than a quiet fixture.
Map<String, Object?> _populatedState() {
  return <String, Object?>{
    'reading': <String, Object?>{
      'relays': <Object?>[
        <String, Object?>{
          'relay': 'wss://rendezvous.hub',
          'connected': true,
          'alive': true,
          'pinned': true,
          'userDisabled': false,
          'subscriptions': 3,
          'latencyMs': 41,
          'congested': false,
          'wipedForMe': false,
          'usefulness': 2.5,
        },
        <String, Object?>{
          'relay': 'wss://quiet.hub',
          'connected': false,
          'alive': false,
          'pinned': false,
          'userDisabled': true,
          'subscriptions': 0,
          'latencyMs': 0,
          'congested': false,
          'wipedForMe': true,
          'wipedAt': '2026-10-31T09:00:00Z',
          'lastError': 'dial timeout',
          'usefulness': 0,
        },
      ],
      'pending': <String, Object?>{
        'wantedIds': 2,
        'inFlightFetches': 1,
        'onDemandIds': 0,
        'onDemandProfiles': 0,
      },
    },
    'providing': <String, Object?>{
      'wantsReceived': <String, Object?>{'30': 5, '31337': 2},
      'answered': <String, Object?>{'30': 4},
      'declined': <String, Object?>{'answer budget exhausted': 3},
      'servedItems': 9,
      'servedPeers': 1,
      'servedTo': 2,
      'welcome': <Object?>[
        <String, Object?>{
          'pubkey': _stranger,
          'itemsUsed': 2,
          'bytesUsed': 1024,
          'windowOpens': 1,
          'windowEndsAt': '2026-11-01T15:04:05Z',
        },
      ],
      'nameSearches': 3,
      'nameSearchHits': 2,
      'dtagSearches': 4,
      'dtagSearchHits': 1,
    },
    'indexing': <String, Object?>{
      'nodeRelayRows': 6,
      'nodeRelayHolders': 2,
      'newestListAgeSeconds': 30,
      'ownList': <String, Object?>{
        'published': true,
        'relays': <Object?>['wss://rendezvous.hub'],
        'publishedAt': '2026-11-01T14:00:00Z',
      },
      'heldAuthors': 1,
    },
    'counters': <String, Object?>{'emitted': 0, 'dropped': 0, 'truncated': 0},
  };
}

/// The whole populated section sits below the fold of the 800x600 test
/// surface, and the ListView builds lazily - every assertion scrolls its
/// text into existence first, the way the deck's own tests do.
Future<void> _scrollTo(WidgetTester tester, String needle) async {
  await tester.dragUntilVisible(
    find.textContaining(needle),
    find.byType(ListView).first,
    const Offset(0, -250),
  );
  await tester.pump();
}

void main() {
  final String? Function() realPlatformLanguageCode = platformLanguageCode;

  setUp(() async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    platformLanguageCode = () => 'en';
    DiagnosticsStore.instance.reset();
    await TelemetryService.instance.reset();
  });

  tearDown(() => platformLanguageCode = realPlatformLanguageCode);

  testWidgets('the populated snapshot reads as the numbers the wire carried', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const DiagnosticsScreen(),
      responses: <String, Map<String, Object?>>{'net.state': _populatedState()},
    );
    await tester.pump();
    await tester.pump();

    await _scrollTo(tester, 'Searches answered:');

    expect(find.text('Network'), findsOneWidget);
    expect(find.text('Reading'), findsOneWidget);
    expect(find.text('Serving'), findsOneWidget);
    expect(find.text('Index'), findsOneWidget);

    // Relay rows: identity line first, then the state words - the disabled
    // relay names who switched it off and what it last complained about.
    expect(find.text('wss://rendezvous.hub'), findsOneWidget);
    expect(
      find.textContaining('connected · 3 subscriptions'),
      findsOneWidget,
      reason: 'status words, not a health grade, and the sub count earned',
    );
    expect(find.textContaining('usefulness 2.5'), findsOneWidget);
    expect(find.textContaining('41 ms'), findsOneWidget);
    expect(find.text('wss://quiet.hub'), findsOneWidget);
    expect(find.textContaining('disabled by you'), findsOneWidget);
    expect(find.textContaining('relay forgot you'), findsOneWidget);
    expect(find.textContaining('last error: dial timeout'), findsOneWidget);

    expect(
      find.text(
        'Pending: 2 wanted events, 1 fetch in flight.',
      ),
      findsOneWidget,
    );
    expect(
      find.text('7 wants received, 4 answered, 9 items served.'),
      findsOneWidget,
      reason:
          'totals across the per-kind tallies: 5+2 received, 4 answered - '
          'a sum that re-reads the keys instead of summing would go red',
    );
    expect(find.text('Declined:'), findsOneWidget);
    expect(find.text('answer budget exhausted: 3'), findsOneWidget);
    expect(
      find.textContaining('2 items to ${npub.shortPubkey(_stranger)}'),
      findsOneWidget,
    );
    expect(
      find.textContaining('Searches answered: 2 of 3 names, 1 of 4 tags.'),
      findsOneWidget,
    );
    expect(
      find.textContaining('6 relays in the directory from 2 lists.'),
      findsOneWidget,
    );
    expect(find.textContaining('Own list: 1 relay, published'), findsOneWidget);
    expect(find.textContaining('1 author held'), findsOneWidget);
  });

  testWidgets('the empty reading is a true statement, not a complaint', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const DiagnosticsScreen(),
      responses: <String, Map<String, Object?>>{
        'net.state': <String, Object?>{
          'reading': <String, Object?>{
            'relays': <Object?>[],
            'pending': <String, Object?>{},
          },
          'providing': <String, Object?>{},
          'indexing': <String, Object?>{},
        },
      },
    );
    await tester.pump();
    await tester.pump();

    await _scrollTo(tester, 'No relays known yet.');
    expect(find.text('No relays known yet.'), findsOneWidget);
    expect(
      find.text('No wants received, nothing answered, nothing served.'),
      findsOneWidget,
    );
    expect(find.text('Own list: not published yet.'), findsOneWidget);
    // Nothing was ever declined, so the declined block is absent, not an
    // empty list drawn for nobody to read.
    expect(find.text('Declined:'), findsNothing);
  });

  testWidgets('a failed snapshot keeps its words readable and offers a way '
      'back', (WidgetTester tester) async {
    final List<String> asks = <String>[];
    await pumpLocalizedApp(
      tester,
      const DiagnosticsScreen(),
      failures: <String, Map<String, Object?>>{
        'net.state': <String, Object?>{'message': 'no relay reachable'},
      },
      onSend: (EngineRequest request) {
        if (request.operation == 'state') asks.add(request.operation);
      },
    );
    await tester.pump();
    await tester.pump();

    await _scrollTo(tester, 'Network state unavailable');
    expect(
      find.textContaining('Network state unavailable'),
      findsOneWidget,
      reason: 'the failure is named on the content tier, never hidden',
    );
    expect(asks.length, 1);

    await tester.tap(find.text('Retry'));
    await tester.pump();
    await tester.pump();

    expect(
      asks.length,
      2,
      reason: 'retry re-asks the op - it does not replay a dead stream',
    );
    expect(find.textContaining('Network state unavailable'), findsOneWidget);
  });

  testWidgets('the copy button carries the wire truth, not a re-serialisation '
      'of the model', (WidgetTester tester) async {
    final List<MethodCall> platformCalls = <MethodCall>[];
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform,
      (MethodCall call) async {
        platformCalls.add(call);
        return null;
      },
    );

    await pumpLocalizedApp(
      tester,
      const DiagnosticsScreen(),
      responses: <String, Map<String, Object?>>{'net.state': _populatedState()},
    );
    await tester.pump();
    await tester.pump();

    final ButtonStyleButton button = tester.widget<ButtonStyleButton>(
      _copyButtonFinder(),
    );
    expect(button.onPressed, isNotNull);
    await tester.tap(find.text('Copy network state'));
    await tester.pump();
    await tester.pump();

    final String copied =
        (platformCalls
                    .firstWhere(
                      (MethodCall c) => c.method == 'Clipboard.setData',
                    )
                    .arguments
                as Map<Object?, Object?>)['text']!
            as String;
    // The paste is the payload as the op answered it (jsonEncode of the raw
    // response), so a wire field the screen does not draw - the counter
    // tallies, the window bytes - is still in the paste.
    final String expected = jsonEncode(_populatedState());
    expect(copied, expected);
    expect(find.text('Network state copied to the clipboard.'), findsOneWidget);
  });

  testWidgets('the copy button is disabled until a snapshot exists to copy', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const DiagnosticsScreen(),
      responses: <String, Map<String, Object?>>{'net.state': _populatedState()},
    );
    // No pump yet: the future has not resolved, the button must not invite a
    // copy of nothing.
    final ButtonStyleButton button = tester.widget<ButtonStyleButton>(
      _copyButtonFinder(),
    );
    expect(
      button.onPressed,
      isNull,
      reason:
          'non-negotiable 3: the paste pastes the wire truth, so there '
          'is no button to press before the truth arrived',
    );

    await tester.pump();
    await tester.pump();
    expect(
      tester.widget<ButtonStyleButton>(_copyButtonFinder()).onPressed,
      isNotNull,
    );
  });

  testWidgets('the participation readout renders honestly', (
    WidgetTester tester,
  ) async {
    // A populated ledger: the self line and the peer line read as the
    // backend's numbers, with the classifications beside them. The mock
    // answers `rendezvous.participation` — the fetch path's shape is the
    // backend contract the op's own response pins.
    await pumpLocalizedApp(
      tester,
      const DiagnosticsScreen(),
      responses: <String, Map<String, Object?>>{
        'net.state': _populatedState(),
        'rendezvous.participation': _populatedParticipation(),
      },
    );
    await tester.pump();
    await tester.pump();
    await tester.pump();
    await tester.pump();
    await _scrollTo(tester, 'Participation');
    await tester.pump();
    await tester.pump();

    expect(find.text('Participation'), findsOneWidget);
    // The line now carries the spec's byte volumes and the exchange
    // ratio (out/in, the number the seed/leech thresholds classify on),
    // not the served share.
    expect(
      find.textContaining('You: 40 served (0 B), 20 taken (0 B), ratio 200%'),
      findsOneWidget,
    );
    // The classification rides the line as " · seed" — its own
    // separator, so an empty verdict (the honest little-evidence
    // default) renders no punctuation instead of a dangling ", ".
    expect(find.textContaining('· seed'), findsOneWidget);
    expect(find.textContaining('· leech'), findsOneWidget);

    // A fresh ledger: the empty state is a true statement, not zeros
    // reading as activity.
    await pumpLocalizedApp(
      tester,
      const DiagnosticsScreen(),
      responses: <String, Map<String, Object?>>{
        'net.state': _populatedState(),
        'rendezvous.participation': _emptyParticipation(),
      },
    );
    await tester.pump();
    await tester.pump();
    await tester.pump();
    await tester.pump();
    await _scrollTo(tester, 'Participation');
    await tester.pump();
    await tester.pump();
    expect(find.text('No exchanges observed yet.'), findsOneWidget);
  });
}

/// One participation window's empty shape for the fresh-account fixture.
Map<String, Object?> _emptyWindow() => <String, Object?>{
        'out': <String, Object?>{
          'items': 0, 'bytes': 0, 'requests': 0, 'answered': 0, 'declined': 0,
        },
        'in': <String, Object?>{
          'items': 0, 'bytes': 0, 'requests': 0, 'answered': 0, 'declined': 0,
        },
        'servedRatio': -1.0,
        'exchangeRatio': 0.0,
      };

/// One participation response's empty shape: a fresh account observed no
/// exchange, which the backend answers as zeros and an empty peer list.
Map<String, Object?> _emptyParticipation() => <String, Object?>{
        'self': <String, Object?>{
          'pubkey': 'self',
          'day': _emptyWindow(),
          'week': _emptyWindow(),
          'month': _emptyWindow(),
          'classification': '',
        },
        'peers': <Object?>[],
      };

/// One populated participation response, shaped as the backend's
/// `rendezvous.participation` JSON spells it (self + peers, week window).
Map<String, Object?> _populatedParticipation() {
  Map<String, Object?> side(int items, {int bytes = 0}) => <String, Object?>{
        'items': items, 'bytes': bytes,
        'requests': 0, 'answered': 0, 'declined': 0,
      };
  Map<String, Object?> window(int out, int inb) => <String, Object?>{
        'out': side(out),
        'in': side(inb),
        'servedRatio': out + inb > 0 ? out / (out + inb) : -1.0,
        'exchangeRatio': inb > 0 ? out / inb : 0.0,
      };
  return <String, Object?>{
    'self': <String, Object?>{
      'pubkey': 'self',
      'day': window(2, 1),
      'week': window(40, 20),
      'month': window(90, 45),
      'classification': 'seed',
    },
    'peers': <Object?>[
      <String, Object?>{
        'pubkey': _stranger,
        'day': window(1, 3),
        'week': window(5, 30),
        'month': window(12, 80),
        'classification': 'leech',
      },
    ],
  };
}

/// TextButton.icon builds a private subclass, not a TextButton, so the find
/// has to go by the button base class - the failure mode of finding by the
/// named class is "No element" on a perfectly rendering button, which is
/// exactly the lie a widget tree can't tell the truth about.
Finder _copyButtonFinder() {
  return find.ancestor(
    of: find.text('Copy network state'),
    matching: find.byWidgetPredicate((Widget w) => w is ButtonStyleButton),
  );
}
