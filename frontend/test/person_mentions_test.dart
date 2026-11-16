import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/search/search_screen.dart';
import 'package:frontend/shared/widgets/person_mention_picker.dart';
import 'package:frontend/shared/widgets/person_mentions_bar.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

const String _alicePubkey =
    'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
const String _bobPubkey =
    'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';

void main() {
  test(
    'mention insertion preserves a selected range and positions the caret',
    () {
      final updated = insertPersonMention(
        const TextEditingValue(
          text: 'before chosen after',
          selection: TextSelection(baseOffset: 7, extentOffset: 13),
        ),
        const PersonHit(pubkey: _bobPubkey, name: 'Bob', avatarUrl: ''),
      );
      expect(updated.text, 'before chosen after @Bob ');
      expect(updated.selection, const TextSelection.collapsed(offset: 25));
      expect(updated.selection.isCollapsed, isTrue);
    },
  );

  testWidgets('shared picker searches local people and inserts a selection', (
    WidgetTester tester,
  ) async {
    final text = TextEditingController();
    final focus = FocusNode();
    final people = PersonMentionsController();
    addTearDown(text.dispose);
    addTearDown(focus.dispose);
    addTearDown(people.dispose);
    final queries = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: Column(
          children: <Widget>[
            TextField(controller: text, focusNode: focus),
            PersonMentionsBar(
              controller: people,
              textController: text,
              focusNode: focus,
            ),
          ],
        ),
      ),
      responses: <String, Map<String, Object?>>{
        'follow.list': <String, Object?>{'pubkeys': <String>[]},
        'search.query': <String, Object?>{
          'people': <Object>[
            <String, Object?>{
              'pubkey': _alicePubkey,
              'name': 'Alice',
              'avatarUrl': '',
            },
          ],
          'posts': <Object>[],
          'tags': <Object>[],
          'articles': <Object>[],
        },
      },
      onSend: queries.add,
    );
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField).first, 'Checking');
    await tester.tap(find.byTooltip('Mention someone'));
    await tester.pumpAndSettle();
    expect(find.byType(PersonMentionPicker), findsOneWidget);

    await tester.enterText(
      find.byKey(const ValueKey<String>('person-mention-search')),
      'Alice',
    );
    await tester.pump(const Duration(milliseconds: 350));
    await tester.pumpAndSettle();
    expect(find.widgetWithText(ListTile, 'Alice'), findsOneWidget);
    final personSearches = queries.where(
      (request) => request.module == 'search' && request.operation == 'query',
    );
    expect(personSearches, hasLength(1));
    expect(personSearches.single.payload['query'], 'Alice');
    expect(personSearches.single.payload['scopes'], <String>['people']);
    expect(personSearches.single.payload['askNetwork'], isFalse);

    await tester.tap(find.widgetWithText(ListTile, 'Alice'));
    await tester.pumpAndSettle();
    expect(text.text, 'Checking @Alice ');
    expect(text.selection.baseOffset, 16);
    expect(people.pubkeys, <String>[_alicePubkey]);
    expect(focus.hasFocus, isTrue);

    await tester.tap(find.byIcon(Icons.close));
    await tester.pumpAndSettle();
    expect(people.pubkeys, isEmpty);
  });
}
