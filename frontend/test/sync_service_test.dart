import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/compose_screen.dart';
import 'package:frontend/shared/services/sync_service.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

import 'localized_app_harness.dart';

void main() {
  test(
    'outbox forwards exact signed JSON rather than base64 ABI bytes',
    () async {
      final sent = <EngineRequest>[];
      final engine = MockHyfaeEngine(onSend: sent.add);
      const raw = '{"id":"event-1","pubkey":"abc","kind":1,"content":"signed"}';
      await SyncService.outbox(engine, {
        'ID': 'event-1',
        'Raw': base64Encode(utf8.encode(raw)),
      });
      final upsert = sent.singleWhere(
        (request) => request.module == 'sync' && request.operation == 'upsert',
      );
      expect(upsert.payload['stream'], 'outbox');
      expect(upsert.payload['recordId'], 'event-1');
      expect(upsert.payload['rawEvent'], raw);
      expect(upsert.payload['payload'], isEmpty);
    },
  );

  testWidgets(
    'fresh compose restores and then saves a synchronized text draft',
    (tester) async {
      final sent = <EngineRequest>[];
      await pumpLocalizedApp(
        tester,
        const ComposeScreen(),
        responses: {
          'sync.list': {
            'records': [
              {
                'stream': 'drafts',
                'recordId': 'draft-remote',
                'deviceId': 'other-device',
                'revision': 2,
                'deleted': false,
                'payload': {
                  'tabs': [
                    {'content': 'unfinished thought', 'lang': 'cs'},
                  ],
                  'tags': ['friends'],
                },
                'createdAt': 1,
              },
            ],
            'conflicts': <Object>[],
          },
          'sync.upsert': {'merged': true},
        },
        onSend: sent.add,
      );
      await tester.pumpAndSettle();
      expect(find.text('unfinished thought'), findsOneWidget);
      expect(find.text('#friends'), findsOneWidget);

      await tester.enterText(
        find.byType(TextField).first,
        'edited on this device',
      );
      await tester.pump(const Duration(milliseconds: 800));
      final drafts = sent.where(
        (request) =>
            request.module == 'sync' &&
            request.operation == 'upsert' &&
            request.payload['stream'] == 'drafts',
      );
      expect(drafts, isNotEmpty);
      expect(drafts.last.payload['recordId'], 'draft-remote');
      final payload = drafts.last.payload['payload'] as Map;
      expect(
        (payload['tabs'] as List).first['content'],
        'edited on this device',
      );
    },
  );
}
