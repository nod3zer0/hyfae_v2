import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/shared/providers/person_flag_inbox_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

void main() {
  testWidgets(
    'person flag inbox votes by original event and reconciles state',
    (WidgetTester tester) async {
      final requests = <EngineRequest>[];
      final responses = <String, Map<String, Object?>>{
        'moderation.mutes': <String, Object?>{'pubkeys': <String>[]},
        'moderation.personFlagInbox': <String, Object?>{
          'items': <Object>[
            <String, Object?>{
              'label': <String, Object?>{
                'subjectPubkey': 'c',
                'labelerPubkey': 'b',
                'namespace': 'ugc',
                'value': 'harassment',
                'reason': 'behavior',
                'createdAt': 100,
                'eventId': 'label-event-1',
              },
              'flaggerTrust': 0.8,
              'blocked': false,
            },
          ],
        },
        'moderation.votePerson': <String, Object?>{
          'published': true,
          'flaggerTrust': 0.8,
        },
      };
      await pumpLocalizedApp(
        tester,
        Consumer(
          builder: (context, ref, _) {
            final state = ref.watch(personFlagInboxProvider);
            if (state.items.isEmpty) {
              return const Text('empty inbox');
            }
            final item = state.items.first;
            return Column(
              children: <Widget>[
                Text('${item.eventId}:${item.viewerVote ?? 'none'}'),
                FilledButton(
                  onPressed: () => ref
                      .read(personFlagInboxProvider.notifier)
                      .vote(item, true),
                  child: const Text('agree'),
                ),
              ],
            );
          },
        ),
        responses: responses,
        onSend: (request) {
          requests.add(request);
          if (request.operation == 'votePerson') {
            final raw =
                responses['moderation.personFlagInbox']!['items'] as List;
            final row = raw.first as Map;
            row['viewerVote'] = true;
          }
        },
      );
      await tester.pumpAndSettle();
      expect(find.text('label-event-1:none'), findsOneWidget);

      await tester.tap(find.text('agree'));
      await tester.pumpAndSettle();
      expect(find.text('label-event-1:true'), findsOneWidget);

      final votes = requests.where(
        (request) =>
            request.module == 'moderation' && request.operation == 'votePerson',
      );
      expect(votes, hasLength(1));
      expect(votes.single.payload['labelEventId'], 'label-event-1');
      expect(votes.single.payload['labeler'], 'b');
      expect(votes.single.payload['namespace'], 'ugc');
      expect(votes.single.payload['value'], 'harassment');
      expect(votes.single.payload['agree'], isTrue);
    },
  );

  // The gate's read side (moderation-ux ticket 05): a flagger whose
  // influence is switched off still renders their flag in the inbox — a
  // decision surface, not an archive — and the row says so; the caption
  // is absent when the switch is on.
  testWidgets('excluded flagger row states the switched-off fact', (
    WidgetTester tester,
  ) async {
    final responses = <String, Map<String, Object?>>{
      'moderation.mutes': <String, Object?>{'pubkeys': <String>[]},
      'moderation.personFlagInbox': <String, Object?>{
        'items': <Object?>[
          <String, Object?>{
            'label': <String, Object?>{
              'subjectPubkey': 'c',
              'labelerPubkey': 'b',
              'namespace': 'ugc',
              'value': 'harassment',
              'reason': 'behavior',
              'createdAt': 100,
              'eventId': 'label-event-1',
            },
            'flaggerTrust': 0.8,
            'blocked': false,
            'excluded': true,
          },
        ],
      },
    };
    await pumpLocalizedApp(
      tester,
      Consumer(
        builder: (context, ref, _) {
          final state = ref.watch(personFlagInboxProvider);
          if (state.items.isEmpty) {
            return const Text('empty inbox');
          }
          final item = state.items.first;
          return Text('excluded=${item.excluded}');
        },
      ),
      responses: responses,
    );
    await tester.pumpAndSettle();
    expect(find.text('excluded=true'), findsOneWidget);
  });
}
