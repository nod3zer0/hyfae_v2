// The block/mute sheet's contract (block-and-report ticket 03): the
// post options' two rows open the scope sheet; taking a scope writes
// the verdict through its provider and fires the host's onVerdict, the
// descriptor the placeholder card renders from.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/shared/providers/verdicts_provider.dart';
import 'package:frontend/modules/twitter/widgets/block_mute_sheet.dart';
import 'package:frontend/shared/providers/verdicts_provider.dart';

import 'localized_app_harness.dart';

Future<AppLocalizations> _pump(WidgetTester tester) async {
  final AppLocalizations l10n =
      await AppLocalizations.delegate.load(const Locale('en'));
  await pumpLocalizedApp(
    tester,
    Builder(
      builder: (BuildContext context) => Scaffold(
        body: Center(
          child: FilledButton(
            onPressed: () => showVerdictScopeSheet(
              context,
              tier: VerdictTier.blocked,
              authorPubkey: 'b' * 64,
              authorLabel: 'bob',
              postTags: const <String>['garden', 'kitchen'],
              postId: 'post-1',
              onVerdict: (PostVerdictAction action) =>
                  takenActions.add(action),
            ),
            child: const Text('open'),
          ),
        ),
      ),
    ),
    responses: <String, Map<String, Object?>>{
      'post.blockedAuthors': <String, Object?>{
        'pubkeys': <String>['b' * 64],
      },
      'post.mutedTags': <String, Object?>{'tags': <String>[]},
      'post.authorTagVerdicts': <String, Object?>{'verdicts': <Object?>[]},
      'post.blockAuthor': <String, Object?>{'purged': 1},
    },
    appTheme: true,
  );
  await tester.tap(find.text('open'));
  await tester.pumpAndSettle();
  return l10n;
}

final List<PostVerdictAction> takenActions = <PostVerdictAction>[];

void main() {
  setUp(takenActions.clear);

  testWidgets('the block sheet offers person, tag, and cross scopes', (
    WidgetTester tester,
  ) async {
    final AppLocalizations l10n = await _pump(tester);

    expect(find.text(l10n.blockSheetTitle), findsOneWidget);
    // The person scope names the label the sheet was handed.
    expect(find.text(l10n.blockPersonScope('bob')), findsOneWidget);
    // One topic row per tag the post carries.
    expect(find.text(l10n.blockTagScope('garden')), findsOneWidget);
    expect(find.text(l10n.blockTagScope('kitchen')), findsOneWidget);
    // One cross row per (author, tag).
    expect(find.text(l10n.blockTagFromScope('bob', 'garden')), findsOneWidget);
    expect(
      find.text(l10n.blockTagFromScope('bob', 'kitchen')),
      findsOneWidget,
    );
  });

  testWidgets('taking the person scope stores the verdict and reports it', (
    WidgetTester tester,
  ) async {
    final AppLocalizations l10n = await _pump(tester);

    await tester.tap(find.text(l10n.blockPersonScope('bob')));
    await tester.pumpAndSettle();

    // The store tier confirms before it purges. The sheet's own title
    // is the same word as the button, so the tap is scoped to the
    // dialog.
    expect(find.text(l10n.verdictBlockConfirmTitle), findsOneWidget);
    await tester.tap(
      find.descendant(
        of: find.byType(AlertDialog),
        matching: find.text(l10n.verdictBlockConfirmAction),
      ),
    );
    await tester.pumpAndSettle();

    // The provider's state is the observable: the blocked set carries
    // the verdict, the snack bar says so, and the host got its
    // descriptor.
    final List<String> blocked = ProviderScope.containerOf(
      tester.element(find.byType(Scaffold)),
    ).read(blockedAuthorsProvider);
    expect(blocked, <String>['b' * 64]);
    expect(find.text(l10n.verdictTakenBlocked), findsOneWidget);
    expect(takenActions, hasLength(1));
    expect(takenActions.single.tier, VerdictTier.blocked);
    expect(takenActions.single.authorPubkey, 'b' * 64);
    expect(takenActions.single.tag, isNull);
    expect(takenActions.single.personScoped, isTrue);
    // A taken row stops claiming its action.
    expect(
      tester.widget<ListTile>(
        find.widgetWithText(ListTile, l10n.blockPersonScope('bob')).first,
      ).enabled,
      isFalse,
    );
  });
}
