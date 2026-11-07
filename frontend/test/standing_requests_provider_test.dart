import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/settings/standing_requests_screen.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/providers/standing_requests_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';

/// relays-as-trackers ticket 14: [standingRequestsProvider] is the first
/// frontend consumer of `net.state`'s full `pending` object — every prior
/// reader (the diagnostics screen) parsed only the three aggregate counts
/// and silently discarded onDemandIds/onDemandProfiles/onDemandReplies and
/// (ticket 14's own backend addition) wantedIdList/closedDiscoveryWants.
/// Pinned without a widget tree, same posture as feed_profile_backfill_test:
/// the whole observable contract is the provider's parsed state.
void main() {
  test(
    'user-created and automatic rows parse into their own, sorted lists',
    () async {
      final engine = _NetStateEngine(<String, Object?>{
        'reading': <String, Object?>{
          'pending': <String, Object?>{
            'onDemandIds': <Object?>[
              {'id': 'post-1', 'requestedAt': '2026-11-05T10:00:00.000Z'},
            ],
            'onDemandProfiles': <Object?>[
              {'id': 'alice-pubkey', 'requestedAt': '2026-11-05T09:00:00.000Z'},
            ],
            'onDemandReplies': <Object?>[
              {'id': 'thread-1', 'requestedAt': '2026-11-05T11:00:00.000Z'},
            ],
            'wantedIdList': <Object?>[
              {'id': 'missing-1', 'requestedAt': '2026-11-05T08:00:00.000Z'},
            ],
            'closedDiscoveryWants': <Object?>[
              {'id': 'article-1', 'requestedAt': '2026-11-05T07:00:00.000Z'},
            ],
          },
        },
      });
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final snapshot = await container.read(standingRequestsProvider.future);

      expect(snapshot.isEmpty, isFalse);
      expect(snapshot.userCreated, hasLength(3));
      expect(snapshot.automatic, hasLength(2));

      // Oldest first within each list — the on-demand profile (09:00) sorts
      // before the post (10:00) and the thread (11:00).
      expect(snapshot.userCreated.map((e) => e.id), [
        'alice-pubkey',
        'post-1',
        'thread-1',
      ]);
      expect(snapshot.userCreated.map((e) => e.kind), [
        StandingRequestKind.profile,
        StandingRequestKind.id,
        StandingRequestKind.replies,
      ]);
      expect(snapshot.automatic.map((e) => e.id), ['article-1', 'missing-1']);

      // On-demand kinds are cancelable with a wire kind; automatic kinds
      // are not — the UI's whole "read-only vs. stop waiting" distinction
      // rests on this.
      for (final entry in snapshot.userCreated) {
        expect(entry.cancelable, isTrue);
        expect(entry.cancelWireKind, isNotNull);
      }
      for (final entry in snapshot.automatic) {
        expect(entry.cancelable, isFalse);
        expect(entry.cancelWireKind, isNull);
      }
    },
  );

  test(
    'an empty pending object parses to an empty, non-crashing snapshot',
    () async {
      final engine = _NetStateEngine(<String, Object?>{
        'reading': <String, Object?>{'pending': <String, Object?>{}},
      });
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final snapshot = await container.read(standingRequestsProvider.future);
      expect(snapshot.isEmpty, isTrue);
    },
  );

  test(
    'completed history parses both timestamps and preserves its category',
    () async {
      final engine = _NetStateEngine(<String, Object?>{
        'reading': <String, Object?>{
          'pending': <String, Object?>{
            'history': <Object?>[
              <String, Object?>{
                'id': 'article-1',
                'kind': 'savedArticle',
                'requestedAt': '2026-11-05T08:00:00.000Z',
                'satisfiedAt': '2026-11-05T09:00:00.000Z',
              },
              <String, Object?>{
                'id': 'post-1',
                'kind': 'id',
                'requestedAt': '2026-11-05T10:00:00.000Z',
                'satisfiedAt': '2026-11-05T11:00:00.000Z',
              },
              // Unknown kinds and invented/missing timestamps must not become
              // plausible-looking completed work.
              <String, Object?>{'id': 'unknown', 'kind': 'other'},
            ],
          },
        },
      });
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final snapshot = await container.read(standingRequestsProvider.future);
      expect(
        snapshot.isEmpty,
        isTrue,
        reason: 'history does not change live state',
      );
      expect(snapshot.history, hasLength(2));
      expect(snapshot.history.map((entry) => entry.id), [
        'post-1',
        'article-1',
      ]);
      expect(snapshot.history[0].userCreated, isTrue);
      expect(snapshot.history[1].userCreated, isFalse);
      expect(
        snapshot.history[0].requestedAt,
        DateTime.parse('2026-11-05T10:00:00.000Z'),
      );
      expect(
        snapshot.history[0].satisfiedAt,
        DateTime.parse('2026-11-05T11:00:00.000Z'),
      );
      expect(snapshot.history[1].kind, StandingRequestKind.savedArticle);
    },
  );

  test('cancelStandingRequest sends the matching kind/id and is a no-op for '
      'an automatic entry', () async {
    final engine = _NetStateEngine(<String, Object?>{
      'reading': <String, Object?>{'pending': <String, Object?>{}},
    });
    var cancelledCount = 0;

    final cancelable = StandingRequestEntry(
      id: 'thread-1',
      requestedAt: DateTime(2026, 11, 5),
      kind: StandingRequestKind.replies,
    );
    await cancelStandingRequest(
      engine: engine,
      entry: cancelable,
      onCancelled: () => cancelledCount++,
    );
    expect(engine.cancelCalls, [
      {'kind': 'replies', 'id': 'thread-1'},
    ]);
    expect(cancelledCount, 1);

    final automatic = StandingRequestEntry(
      id: 'missing-1',
      requestedAt: DateTime(2026, 11, 5),
      kind: StandingRequestKind.wantedId,
    );
    await cancelStandingRequest(
      engine: engine,
      entry: automatic,
      onCancelled: () => cancelledCount++,
    );
    expect(
      engine.cancelCalls,
      hasLength(1),
      reason: 'no wire call for an automatic entry',
    );
    expect(
      cancelledCount,
      1,
      reason: 'onCancelled must not fire for a no-op cancel',
    );
  });

  testWidgets('History renders both timestamps without changing the live tab', (
    tester,
  ) async {
    final previousRefresh = standingRequestsRefresh;
    standingRequestsRefresh = const Duration(days: 1);
    addTearDown(() => standingRequestsRefresh = previousRefresh);
    final engine = _NetStateEngine(<String, Object?>{
      'reading': <String, Object?>{
        'pending': <String, Object?>{
          'onDemandIds': <Object?>[
            {'id': 'live-post', 'requestedAt': '2026-11-05T10:00:00.000Z'},
          ],
          'history': <Object?>[
            <String, Object?>{
              'id': 'done-post',
              'kind': 'id',
              'requestedAt': '2026-11-05T08:00:00.000Z',
              'satisfiedAt': '2026-11-05T09:00:00.000Z',
            },
          ],
        },
      },
    });

    await tester.pumpWidget(
      ProviderScope(
        overrides: [engineProvider.overrideWithValue(engine)],
        child: const MaterialApp(
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          home: StandingRequestsScreen(),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('Post: live-post'), findsOneWidget);
    expect(find.text('Stop waiting'), findsOneWidget);
    expect(find.text('Post: done-post'), findsNothing);

    await tester.tap(find.text('History'));
    await tester.pumpAndSettle();

    expect(find.text('Post: done-post'), findsOneWidget);
    expect(find.text('Requested'), findsOneWidget);
    expect(find.text('Satisfied'), findsOneWidget);
    expect(find.text('Stop waiting'), findsNothing);

    await tester.tap(find.text('Outstanding'));
    await tester.pumpAndSettle();
    expect(find.text('Post: live-post'), findsOneWidget);
    expect(find.text('Stop waiting'), findsOneWidget);
  });
}

/// Answers `net.state` with a fixed payload and records every
/// `net.cancelRequest` call's `{kind, id}` pair.
class _NetStateEngine implements HyfaeEngine {
  _NetStateEngine(this._statePayload);

  final Map<String, Object?> _statePayload;
  final cancelCalls = <Map<String, Object?>>[];
  final _controller = StreamController<EngineEvent>.broadcast();

  @override
  Stream<EngineEvent> get events => _controller.stream;

  @override
  Future<void> initialize() async {}

  @override
  Future<int> send(EngineRequest request) async {
    EngineEvent? event;
    switch (request.operation) {
      case 'state':
        event = EngineEvent(
          type: 'result',
          module: request.module,
          operation: request.operation,
          requestId: request.requestId,
          payload: _statePayload,
        );
      case 'cancelRequest':
        cancelCalls.add(Map<String, Object?>.from(request.payload));
        event = EngineEvent(
          type: 'ack',
          module: request.module,
          operation: request.operation,
          requestId: request.requestId,
          payload: const {},
        );
    }
    final EngineEvent? e = event;
    if (e != null) {
      scheduleMicrotask(() => _controller.add(e));
    }
    return 0;
  }

  @override
  Future<void> shutdown() => _controller.close();
}
