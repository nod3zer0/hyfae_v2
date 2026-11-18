import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/wiki/models/wiki_block.dart';
import 'package:frontend/shared/widgets/compass_rating_sheet.dart';
import 'package:frontend/shared/widgets/context_list_widget.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

void main() {
  testWidgets('attached contexts use binary, revisable validity votes', (
    tester,
  ) async {
    final requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const Scaffold(
        body: ContextListWidget(
          postId: 'post-1',
          blocks: <WikiBlock>[
            WikiBlock(
              id: 'revision-1',
              author: 'alice',
              dTag: 'cook-at-home',
              attacher: 'bee',
              content: 'Store leftovers in a closed container.',
              wotScore: 0.8,
              myVote: true,
            ),
          ],
        ),
      ),
      onSend: requests.add,
      responses: <String, Map<String, Object?>>{
        'post.getContext': <String, Object?>{'blocks': <Object>[]},
      },
      appTheme: true,
    );
    await tester.pump();
    final l10n = AppLocalizations.of(
      tester.element(find.byType(ContextListWidget)),
    );
    expect(find.text(l10n.checkVoteRecordedValid), findsOneWidget);

    await tester.tap(find.text('Store leftovers in a closed container.'));
    await tester.pump();
    expect(find.byType(CompassRatingSheet), findsNothing);

    await tester.tap(find.text(l10n.checkVoteInvalid));
    await tester.pump();
    expect(find.text(l10n.checkVoteRecordedInvalid), findsOneWidget);
    expect(
      requests.where((r) => r.operation == 'vote').last.payload['agree'],
      isFalse,
    );

    await tester.tap(find.text(l10n.checkVoteValid));
    await tester.pump();
    expect(find.text(l10n.checkVoteRecordedValid), findsOneWidget);
    expect(
      requests.where((r) => r.operation == 'vote').last.payload['agree'],
      isTrue,
    );
    expect(requests.where((r) => r.operation == 'vote'), hasLength(2));
  });
}
