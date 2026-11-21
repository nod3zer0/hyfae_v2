import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:riverpod/misc.dart' show Override;
import 'package:frontend/shared/providers/group_storage_provider.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';
import 'package:frontend/modules/settings/storage_scope_screen.dart';
import 'package:frontend/shared/l10n/locale_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
// ignore: depend_on_referenced_packages

import 'localized_app_harness.dart';
import 'storage_test_fixtures.dart';

const groupKey = '["music","tunes"]';

Map<String, Object?> groupUsage({
  String groupKind = 'accepted-group',
  String key = groupKey,
}) => <String, Object?>{
  ...usageJson(objects: 3),
  'groupId': key,
  'groupKind': groupKind,
  'exactTags': groupKind == 'accepted-group'
      ? <String>['music', 'tunes']
      : <String>['music'],
};

Map<String, Object?> groupPolicy({bool conflict = false}) => <String, Object?>{
  'groupKey': groupKey,
  'members': <String>['music', 'tunes'],
  'scope': 'group:$groupKey',
  'current': true,
  'explicit': !conflict,
  'inherited': false,
  'effectiveLimits': <String, Object?>{
    'maxUniqueItems': 30,
    'maxEvictableMediaBytes': 1024,
  },
  'memberScopes': <Object>[
    <String, Object?>{
      'tag': 'music',
      'scope': 'exact-tag:music',
      'configured': true,
      'limits': <String, Object?>{'maxUniqueItems': 10},
    },
    <String, Object?>{
      'tag': 'tunes',
      'scope': 'exact-tag:tunes',
      'configured': false,
      'limits': <String, Object?>{},
    },
  ],
  if (conflict) ...<String, Object?>{
    'conflictingScopes': <String>['group:["a","b"]', 'group:["c","d"]'],
    'reason': 'predecessor settings conflict',
    'sourcePolicies': <Object>[
      <String, Object?>{
        'scope': 'group:["a","b"]',
        'limits': <String, Object?>{'maxUniqueItems': 10},
      },
      <String, Object?>{
        'scope': 'group:["c","d"]',
        'limits': <String, Object?>{'maxUniqueItems': 20},
      },
    ],
  },
};

Map<String, Map<String, Object?>> groupResponses({bool conflict = false}) =>
    <String, Map<String, Object?>>{
      ...storageResponses(),
      'retention.get': retentionGetJson(),
      'retention.groupPolicies': <String, Object?>{
        'policies': <Object>[groupPolicy(conflict: conflict)],
      },
      'storage.tags': <String, Object?>{
        'nonAdditive': true,
        'tags': <Object>[groupUsage()],
      },
      'storage.purgePreview': purgePreviewJson(),
      'storage.purgeExecute': purgeResultJson(),
    };

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  test(
    'group policy provider parses merged conflicts and member scopes',
    () async {
      final engine = MockHyfaeEngine(responses: groupResponses(conflict: true));
      await engine.initialize();
      addTearDown(engine.shutdown);
      final container = ProviderContainer(
        overrides: <Override>[engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);
      final policy = await container.read(
        acceptedGroupPolicyProvider(groupKey).future,
      );
      expect(
        policy,
        isNotNull,
        reason:
            'retention.groupPolicies payload did not resolve to this canonical membership',
      );
      expect(policy!.hasConflict, isTrue);
      expect(policy.memberScopes, hasLength(2));
      expect(policy.sourcePolicies, hasLength(2));
    },
  );

  testWidgets('narrow accepted group and exact member controls render', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(280, 640));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    await pumpLocalizedApp(
      tester,
      const StorageScopeScreen.group(groupKey, <String>[
        'music',
        'tunes',
      ], displayTag: 'music'),
      responses: groupResponses(conflict: true),
      appTheme: true,
    );
    await tester.pumpAndSettle();
    expect(find.textContaining('music storage'), findsOneWidget);
    expect(find.text('Exact members and their own settings'), findsOneWidget);
    expect(find.text('#music'), findsOneWidget);
    await tester.scrollUntilVisible(
      find.textContaining('conflicting limits'),
      200,
      scrollable: find.byType(Scrollable),
      maxScrolls: 100,
    );
    await tester.pumpAndSettle();
    expect(find.textContaining('conflicting limits'), findsOneWidget);
    for (final scope in <String>['group:["a","b"]', 'group:["c","d"]']) {
      await tester.scrollUntilVisible(
        find.textContaining(scope),
        200,
        scrollable: find.byType(Scrollable),
        maxScrolls: 100,
      );
      await tester.pump();
      expect(find.textContaining(scope), findsOneWidget);
    }
    await tester.scrollUntilVisible(
      find.text('#tunes'),
      -200,
      scrollable: find.byType(Scrollable),
      maxScrolls: 100,
    );
    await tester.tap(find.text('#tunes'));
    await tester.pumpAndSettle();
    expect(find.textContaining('Storage for #tunes'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('Czech group preview preserves canonical group identity', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(280, 640));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const StorageScopeScreen.group(groupKey, <String>[
        'music',
        'tunes',
      ], displayTag: 'melodie'),
      responses: groupResponses(),
      overrides: <Override>[
        effectiveLocaleProvider.overrideWithValue(const Locale('cs')),
      ],
      onSend: requests.add,
      appTheme: true,
    );
    await tester.pumpAndSettle();
    expect(
      find.text('Přesní členové a jejich vlastní nastavení'),
      findsOneWidget,
    );
    await tester.scrollUntilVisible(
      find.text('Vyčistit obsah databáze'),
      200,
      scrollable: find.byType(Scrollable),
      maxScrolls: 100,
    );
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(ListTile, 'Vyčistit obsah databáze'));
    await tester.pumpAndSettle();
    expect(find.textContaining('Přijatá skupina: melodie'), findsOneWidget);
    final preview = requests.lastWhere(
      (request) => request.operation == 'purgePreview',
    );
    expect(preview.payload['scope'], 'accepted-group');
    expect(preview.payload['groupKey'], groupKey);
    expect(preview.payload['tag'], 'music');
    expect(preview.payload['part'], 'database');
    expect(preview.payload['displayTag'], 'melodie');
    expect(tester.takeException(), isNull);
  });

  testWidgets('group accounting failure and fallback do not imply a group', (
    tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const StorageScopeScreen.group(groupKey, <String>['music', 'tunes']),
      responses: groupResponses(),
      failures: <String, Map<String, Object?>>{
        'storage.tags': <String, Object?>{
          'message': 'group inventory unavailable',
        },
      },
    );
    await tester.pumpAndSettle();
    expect(find.textContaining('group inventory unavailable'), findsOneWidget);
    expect(find.text('Retry'), findsOneWidget);
  });
}
