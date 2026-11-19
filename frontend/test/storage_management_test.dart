import 'dart:async';
import 'dart:typed_data';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/settings/cached_media_screen.dart';
import 'package:frontend/modules/settings/storage_scope_screen.dart';
import 'package:frontend/modules/settings/storage_settings_screen.dart';
import 'package:frontend/modules/twitter/twitter_post_screen.dart';
import 'package:frontend/modules/twitter/widgets/twitter_post_card.dart';
import 'package:frontend/shared/l10n/locale_provider.dart';
import 'package:frontend/shared/models/storage_models.dart';
import 'package:frontend/shared/providers/media_provider.dart';
import 'package:frontend/shared/providers/storage_provider.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';
// ignore: depend_on_referenced_packages
import 'package:riverpod/misc.dart' show Override;

import 'localized_app_harness.dart';
import 'storage_test_fixtures.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  test('storage service uses exact public ops and scopes', () async {
    final requests = <EngineRequest>[];
    final container = ProviderContainer(
      overrides: <Override>[
        engineProvider.overrideWithValue(
          MockHyfaeEngine(
            responses: <String, Map<String, Object?>>{
              ...storageResponses(),
              'storage.purgePreview': purgePreviewJson(),
              'storage.purgeExecute': purgeResultJson(),
              'storage.compact': compactResultJson(),
            },
            onSend: requests.add,
          ),
        ),
      ],
    );
    addTearDown(container.dispose);
    final service = container.read(storageServiceProvider);
    await service.summary();
    await service.people();
    await service.tags();
    await service.categories();
    await service.media();
    await service.protectedInventory();
    await service.mediaStats();
    const request = PurgeRequest(
      scope: 'exact-tag',
      tag: 'music',
      part: 'media',
    );
    await service.previewPurge(request);
    await service.executePurge(request);
    await service.compact();

    expect(requests.map((r) => '${r.module}.${r.operation}').toList(), <String>[
      'storage.summary',
      'storage.people',
      'storage.tags',
      'storage.categories',
      'storage.media',
      'storage.protected',
      'media.stats',
      'storage.purgePreview',
      'storage.purgeExecute',
      'storage.compact',
    ]);
    expect(requests[7].payload, <String, Object?>{
      'scope': 'exact-tag',
      'tag': 'music',
      'part': 'media',
    });
    expect(requests[8].payload['part'], 'media');
    expect(
      requests.every(
        (r) =>
            !r.payload.containsKey('account') && !r.payload.containsKey('path'),
      ),
      isTrue,
    );
  });

  testWidgets(
    'overview renders real usage and direct person/tag/category navigation',
    (tester) async {
      final responses = <String, Map<String, Object?>>{
        ...storageResponses(),
        'retention.get': retentionGetJson(),
      };
      await pumpLocalizedApp(
        tester,
        const StorageSettingsScreen(),
        responses: responses,
        appTheme: true,
      );
      await tester.pumpAndSettle();
      expect(find.text('4 KiB'), findsOneWidget);
      expect(find.text('8 · 8 KiB'), findsWidgets);
      const nonAdditive =
          'Rows overlap and are non-additive. Never sum people, tag, or category rows into physical usage.';
      for (final heading in <String>['People', 'Exact tags', 'Categories']) {
        await tester.ensureVisible(find.text(heading, skipOffstage: false));
        await tester.pump();
        expect(find.text(nonAdditive), findsWidgets);
      }

      await tester.scrollUntilVisible(
        find.text('#music'),
        -250,
        scrollable: find.byType(Scrollable).last,
        maxScrolls: 100,
      );
      await tester.tap(find.text('#music'));
      await tester.pumpAndSettle();
      expect(find.byType(StorageScopeScreen), findsOneWidget);
      expect(find.text('Storage for #music'), findsOneWidget);
      await tester.pageBack();
      await tester.pumpAndSettle();

      await tester.ensureVisible(find.text('timeline'));
      await tester.tap(find.text('timeline'));
      await tester.pumpAndSettle();
      expect(find.text('Storage: timeline'), findsOneWidget);
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets(
    'purge preview cancel does not execute; confirmation preserves partial outcome',
    (tester) async {
      final requests = <EngineRequest>[];
      await pumpLocalizedApp(
        tester,
        StorageScopeScreen.tag('music'),
        responses: <String, Map<String, Object?>>{
          ...storageResponses(),
          'retention.get': retentionGetJson(),
          'storage.purgePreview': purgePreviewJson(),
          'storage.purgeExecute': purgeResultJson(
            partial: true,
            physical: null,
          ),
        },
        appTheme: true,
        onSend: requests.add,
      );
      await tester.pumpAndSettle();
      final ScrollableState purgeScroller = tester.state<ScrollableState>(
        find.descendant(
          of: find.byType(ListView),
          matching: find.byType(Scrollable),
        ),
      );
      expect(purgeScroller.position.maxScrollExtent, greaterThan(0));
      purgeScroller.position.jumpTo(purgeScroller.position.maxScrollExtent);
      await tester.pump();
      await tester.tap(find.text('Clean up database and media'));
      await tester.pumpAndSettle();
      expect(find.textContaining('multiple tags'), findsOneWidget);
      expect(find.textContaining('shared media item'), findsOneWidget);
      expect(find.textContaining('active interests'), findsOneWidget);
      expect(find.textContaining('self-authored-record'), findsOneWidget);
      await tester.tap(find.text('Cancel'));
      await tester.pumpAndSettle();
      expect(
        requests.where(
          (r) => r.operation == BackendEndpoints.storagePurgeExecute,
        ),
        isEmpty,
      );

      final ScrollableState mediaScroller = tester.state<ScrollableState>(
        find.descendant(
          of: find.byType(ListView),
          matching: find.byType(Scrollable),
        ),
      );
      expect(mediaScroller.position.maxScrollExtent, greaterThan(0));
      mediaScroller.position.jumpTo(mediaScroller.position.maxScrollExtent);
      await tester.pump();
      await tester.tap(find.text('Clean up media'));
      await tester.pumpAndSettle();
      final preview = requests.lastWhere(
        (r) => r.operation == BackendEndpoints.storagePurgePreview,
      );
      expect(preview.payload['part'], 'media');
      expect(preview.payload['tag'], 'music');
      await tester.tap(find.text('Remove local cache'));
      await tester.pumpAndSettle();
      final execute = requests.lastWhere(
        (r) => r.operation == BackendEndpoints.storagePurgeExecute,
      );
      expect(execute.payload['part'], 'media');
      await tester.scrollUntilVisible(
        find.text('Completed with partial failures'),
        200,
        scrollable: find.byType(Scrollable).first,
        maxScrolls: 100,
      );
      expect(find.text('Completed with partial failures'), findsOneWidget);
      expect(
        find.textContaining('Measured total disk reduction: Not measured'),
        findsOneWidget,
      );
      expect(find.textContaining('permission-denied'), findsOneWidget);
    },
  );

  testWidgets(
    'retention preview cancel writes nothing and no-cleanup changes also wait',
    (tester) async {
      final requests = <EngineRequest>[];
      await pumpLocalizedApp(
        tester,
        StorageScopeScreen.tag('music'),
        responses: <String, Map<String, Object?>>{
          ...storageResponses(),
          'retention.get': retentionGetJson(),
          'retention.preview': retentionPlanJson(requiresConfirmation: false),
        },
        appTheme: true,
        onSend: requests.add,
      );
      await tester.pumpAndSettle();
      await tester.tap(find.text('Edit limits'));
      await tester.pumpAndSettle();
      await tester.enterText(
        find.widgetWithText(TextField, 'Maximum unique objects'),
        '2',
      );
      await tester.tap(find.text('Review changes'));
      await tester.pumpAndSettle();
      expect(find.textContaining('Current:'), findsOneWidget);
      expect(
        find.textContaining('Controlling scope: exact-tag:music'),
        findsOneWidget,
      );
      expect(find.textContaining('linked to active interests'), findsOneWidget);
      await tester.tap(find.text('Cancel'));
      await tester.pumpAndSettle();
      expect(
        requests.where((r) => r.operation == BackendEndpoints.retentionSet),
        isEmpty,
      );
      expect(
        requests.where((r) => r.operation == BackendEndpoints.retentionApply),
        isEmpty,
      );
    },
  );

  testWidgets(
    'retention confirm applies and renders partial execution honestly',
    (tester) async {
      final requests = <EngineRequest>[];
      final responses = <String, Map<String, Object?>>{
        ...storageResponses(),
        'retention.get': retentionGetJson(),
        'retention.preview': retentionPlanJson(),
        'retention.set': <String, Object?>{
          'status': 'pending-confirmation',
          ...retentionGetJson(),
          'plan': retentionPlanJson(),
        },
        'retention.apply': retentionPlanJson(status: 'partial', partial: true),
      };
      await pumpLocalizedApp(
        tester,
        StorageScopeScreen.tag('music'),
        responses: responses,
        appTheme: true,
        onSend: requests.add,
      );
      await tester.pumpAndSettle();
      await tester.tap(find.text('Edit limits'));
      await tester.pumpAndSettle();
      await tester.enterText(
        find.widgetWithText(TextField, 'Maximum unique objects'),
        '2',
      );
      await tester.tap(find.text('Review changes'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Apply limits and clean up'));
      await tester.pumpAndSettle();
      expect(
        requests
            .singleWhere((r) => r.operation == BackendEndpoints.retentionSet)
            .payload['scope'],
        'exact-tag:music',
      );
      expect(
        requests
            .singleWhere((r) => r.operation == BackendEndpoints.retentionApply)
            .payload,
        <String, Object?>{'planId': 'plan-1', 'confirm': true},
      );
      expect(find.text('Completed with partial failures'), findsOneWidget);
      expect(find.text('media permission denied'), findsOneWidget);
      expect(
        find.textContaining('do not claim measured physical disk savings'),
        findsOneWidget,
      );
    },
  );

  testWidgets(
    'cached media reports pin provenance, real stats, access and targeted deletion',
    (tester) async {
      final requests = <EngineRequest>[];
      await pumpLocalizedApp(
        tester,
        const CachedMediaScreen(),
        responses: <String, Map<String, Object?>>{
          ...storageResponses(),
          'retention.get': retentionGetJson(),
          'storage.purgePreview': purgePreviewJson(),
          'storage.purgeExecute': purgeResultJson(),
        },
        appTheme: true,
        onSend: requests.add,
      );
      await tester.pumpAndSettle();
      expect(
        find.text('Pinned: protected from automatic eviction'),
        findsOneWidget,
      );
      expect(
        find.textContaining('A pin is a retention flag, not proof'),
        findsOneWidget,
      );
      expect(find.textContaining('own uploads'), findsNothing);
      expect(find.textContaining('Last media access'), findsWidgets);
      expect(find.textContaining('music'), findsOneWidget);
      await tester.tap(find.byType(PopupMenuButton<String>));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Delete this media item'));
      await tester.pumpAndSettle();
      expect(find.text('Include shared media'), findsOneWidget);
      expect(find.text('Delete selected pinned media'), findsOneWidget);
      final preview = requests.lastWhere(
        (r) => r.operation == BackendEndpoints.storagePurgePreview,
      );
      expect(preview.payload['scope'], 'media-item');
      expect(preview.payload['cid'], 'bafy-test');
    },
  );

  testWidgets(
    'compaction shows real stages, unsupported measurement and no fake cancel',
    (tester) async {
      await pumpLocalizedApp(
        tester,
        const StorageSettingsScreen(),
        responses: <String, Map<String, Object?>>{
          ...storageResponses(),
          'retention.get': retentionGetJson(),
          'storage.compact': compactResultJson(state: 'unsupported'),
        },
        appTheme: true,
      );
      await tester.pumpAndSettle();
      final ScrollableState compactScroller = tester.state<ScrollableState>(
        find.descendant(
          of: find.byType(ListView),
          matching: find.byType(Scrollable),
        ),
      );
      expect(compactScroller.position.maxScrollExtent, greaterThan(0));
      late Rect compactTarget;
      for (int attempt = 0; attempt < 25; attempt++) {
        compactScroller.position.jumpTo(
          compactScroller.position.maxScrollExtent,
        );
        await tester.pump();
        compactTarget = tester.getRect(
          find.text('Compact database separately'),
        );
        if (compactTarget.center.dy >= 0 && compactTarget.center.dy <= 600) {
          break;
        }
      }
      expect(compactTarget.center.dy, inInclusiveRange(0, 600));
      await tester.tap(find.text('Compact database separately'));
      await tester.pumpAndSettle();
      expect(find.textContaining('additional free space'), findsOneWidget);
      await tester.tap(find.text('Start compaction'));
      await tester.pumpAndSettle();
      expect(find.text('Compaction state: unsupported'), findsOneWidget);
      expect(find.text('checkpoint-wal: unsupported'), findsOneWidget);
      expect(
        find.textContaining('Measured total disk reduction: Not measured'),
        findsOneWidget,
      );
      expect(
        find.textContaining('Logical bytes, reusable pages'),
        findsOneWidget,
      );
      expect(find.text('Cancel'), findsNothing);
    },
  );

  testWidgets('storage and cached-media layouts fit narrow short viewports', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(280, 420));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    await pumpLocalizedApp(
      tester,
      const StorageSettingsScreen(),
      responses: <String, Map<String, Object?>>{
        ...storageResponses(),
        'retention.get': retentionGetJson(),
      },
      appTheme: true,
    );
    await tester.pumpAndSettle();
    await tester.fling(
      find.byType(ListView).first,
      const Offset(0, -500),
      1000,
    );
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
    expect(
      tester.getSize(find.byType(StorageSettingsScreen)),
      const Size(280, 420),
    );

    await tester.pumpWidget(const SizedBox.shrink());
    await pumpLocalizedApp(
      tester,
      const CachedMediaScreen(),
      responses: <String, Map<String, Object?>>{
        ...storageResponses(),
        'retention.get': retentionGetJson(),
      },
      appTheme: true,
    );
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
  });

  testWidgets(
    'explicit transient post stays visible and does not refetch on redraw',
    (tester) async {
      final requests = <EngineRequest>[];
      // The thread screen is scrollable; give the test enough height that the
      // fetch affordance and fetched post are both visible without scrolling.
      tester.view.physicalSize = const Size(800, 1600);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      await pumpLocalizedApp(
        tester,
        const TwitterPostScreen(postId: 'transient-post'),
        responses: <String, Map<String, Object?>>{
          'comment.list': <String, Object?>{'comments': <Object>[]},
          'rating.disputesFor': <String, Object?>{'disputes': <Object>[]},
          'post.tombstone': <String, Object?>{
            'found': true,
            'stillBlocked': true,
            'tag': 'spam',
          },
          'post.tagCounts': <String, Object?>{
            'tags': <Object>[],
            'blocked': <Object>['spam'],
          },
          'post.fetchById': <String, Object?>{
            'found': true,
            'kept': false,
            'transient': true,
            'notKeptReason': 'authored-age-or-unique-count',
            'note': <String, Object?>{
              'ID': 'transient-post',
              'Content': 'Readable explicitly without durable retention',
              'Timestamp': '2026-01-01T00:00:00Z',
              'Author': <String, Object?>{
                'Node': <String, Object?>{'Pubkey': alice},
              },
              'Tags': <Object>['spam'],
            },
          },
        },
        failures: <String, Map<String, Object?>>{
          'post.get': <String, Object?>{'message': 'not found'},
        },
        onSend: requests.add,
        appTheme: true,
      );
      for (var i = 0; i < 12; i++) {
        await tester.pump(const Duration(milliseconds: 100));
      }
      await tester.tap(find.text('Fetch it anyway'));
      for (var i = 0; i < 12; i++) {
        await tester.pump(const Duration(milliseconds: 100));
      }
      expect(
        find.text('Readable explicitly without durable retention'),
        findsOneWidget,
      );
      expect(
        find.textContaining('Shown temporarily, not kept'),
        findsOneWidget,
      );
      final anchor = tester.getRect(find.byType(TwitterPostCard).first);
      await tester.pump(const Duration(seconds: 1));
      expect(tester.getRect(find.byType(TwitterPostCard).first), anchor);
      expect(
        find.text('Readable explicitly without durable retention'),
        findsOneWidget,
      );
      expect(
        requests.where((r) => r.operation == BackendEndpoints.postFetchById),
        hasLength(1),
      );
      expect(
        requests.where(
          (r) =>
              r.module == BackendEndpoints.postModule &&
              r.operation == BackendEndpoints.twitterPostGet,
        ),
        hasLength(1),
      );
    },
  );

  test('media transient result is memoized without refetch loops', () async {
    final requests = <EngineRequest>[];
    final engine = MockHyfaeEngine(
      responses: <String, Map<String, Object?>>{
        'media.get': <String, Object?>{
          'source': 'transient',
          'path': '/tmp/transient-media',
          'found': true,
          'kept': false,
          'transient': true,
          'notKeptReason': 'evictable-media-byte-cap',
        },
      },
      onSend: requests.add,
    );
    final originalRead = MediaPlane.readMedia;
    MediaPlane.readMedia = (_) async => Uint8List.fromList(<int>[]);
    addTearDown(() {
      MediaPlane.readMedia = originalRead;
      unawaited(engine.shutdown());
    });
    final plane = MediaPlane(engine);
    const attachment = MediaAttachment(cid: 'bafy-transient');
    final first = await plane.resolveRenderable(attachment);
    final second = await plane.resolveRenderable(attachment);
    expect(first?.transient, isTrue);
    expect(first?.notKeptReason, 'evictable-media-byte-cap');
    expect(identical(first, second), isTrue);
    expect(
      requests.where((r) => r.operation == BackendEndpoints.mediaGet),
      hasLength(1),
    );
  });

  testWidgets('English and Czech copy include complete plural branches', (
    tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const StorageSettingsScreen(),
      responses: <String, Map<String, Object?>>{
        ...storageResponses(),
        'retention.get': retentionGetJson(),
      },
      appTheme: true,
    );
    await tester.pumpAndSettle();
    final en = AppLocalizations.of(
      tester.element(find.byType(StorageSettingsScreen)),
    );
    expect(en.storageObjectsCount(2), '2 unique objects');
    await tester.pumpWidget(const SizedBox.shrink());
    await pumpLocalizedApp(
      tester,
      const StorageSettingsScreen(),
      responses: <String, Map<String, Object?>>{
        ...storageResponses(),
        'retention.get': retentionGetJson(),
      },
      overrides: <Override>[
        effectiveLocaleProvider.overrideWithValue(const Locale('cs')),
      ],
      appTheme: true,
    );
    await tester.pumpAndSettle();
    final cs = AppLocalizations.of(
      tester.element(find.byType(StorageSettingsScreen)),
    );
    expect(cs.storageObjectsCount(2), '2 jedinečné objekty');
    expect(cs.storageObjectsCount(5), '5 jedinečných objektů');
    expect(cs.storageMediaCount(1), '1 mediální položka');
  });
}
