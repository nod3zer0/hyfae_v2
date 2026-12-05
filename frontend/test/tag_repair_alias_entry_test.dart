import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/shared/providers/media_labels_provider.dart';
import 'package:frontend/modules/feed/tags_screen.dart';
import 'package:frontend/modules/feed/widgets/tag_alias_sheet.dart';
import 'package:frontend/modules/feed/widgets/tag_repair_sheet.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'localized_app_harness.dart';
// ignore: depend_on_referenced_packages
import 'package:riverpod/misc.dart' show Override;

void main() {
  Future<List<EngineRequest>> pumpRepair(WidgetTester tester) async {
    final List<EngineRequest> requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const Scaffold(
        body: TagRepairSheet(postId: 'post-1', currentTags: <String>['rust']),
      ),
      overrides: <Override>[
        mediaTagSuggestionsProvider(
          'post-1',
        ).overrideWith((_) async => const <MediaTagSuggestionView>[]),
      ],
      onSend: requests.add,
    );
    await tester.pumpAndSettle();
    return requests;
  }

  testWidgets('a new repair tag submits as a post label, not a dispute', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> requests = await pumpRepair(tester);
    await tester.tap(find.text('Add tag'));
    await tester.pump();
    await tester.enterText(find.byType(TextField), 'go');
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pump();
    await tester.ensureVisible(find.text('Submit Repair'));
    await tester.tap(find.text('Submit Repair'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 500));

    // A new tag rides the community-tag write path (moderation.tagPost);
    // the handler narrows {postId, tag} to annotation:tag/<name> itself.
    final EngineRequest write = requests.singleWhere(
      (EngineRequest req) =>
          req.operation == 'tagPost' || req.operation == 'dispute',
    );
    expect(write.module, 'moderation');
    expect(write.operation, 'tagPost');
    expect(write.payload, <String, Object?>{
      'postId': 'post-1',
      'tag': 'go',
    });
  });

  testWidgets('a tag on the source still seeks a trust-bearing dispute', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> requests = await pumpRepair(tester);
    await tester.tap(find.text('Add tag'));
    await tester.pump();
    await tester.enterText(find.byType(TextField), 'rust');
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pump();
    await tester.ensureVisible(find.text('Submit Repair'));
    await tester.tap(find.text('Submit Repair'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 500));

    final EngineRequest write = requests.singleWhere(
      (EngineRequest req) => req.operation == 'dispute',
    );
    expect(write.module, 'rating');
    expect(write.payload, <String, Object?>{'postId': 'post-1', 'tag': 'rust'});
  });

  testWidgets('subscribing exposes the alias catalogue and per-tag entry', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{
      'pinned_feed_tags': <String>['rust'],
    });
    final AppLocalizations l10n = await AppLocalizations.delegate.load(
      const Locale('en'),
    );
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: TagsScreen(),
      ),
      responses: <String, Map<String, Object?>>{
        'post.tagCounts': <String, Object?>{
          'tags': <Object?>[
            <String, Object?>{'tag': 'rust', 'count': 2},
          ],
        },
      },
    );
    await tester.pumpAndSettle();

    // The per-row menu (the subscriptions sheet's menu, retired into
    // this screen) opens the alias editor seeded with the row's tag:
    // the sheet is on screen with the seed visible.
    await tester.tap(find.byIcon(Icons.more_vert).first);
    await tester.pumpAndSettle();
    await tester.tap(find.text(l10n.tagAliasManageEntry));
    await tester.pumpAndSettle();
    expect(find.byType(TagAliasSheet), findsOneWidget);

    // The catalogue entry lists every alias: reachable without any
    // seed-specific long press (the same guarantee the sheet's entry
    // carried).
    await tester.tap(find.text(l10n.tagAliasAllTitle));
    await tester.pumpAndSettle();
    expect(find.byType(TagAliasSheet), findsOneWidget);
  });
}
