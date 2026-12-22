import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/feed/widgets/moderation_sheet.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

// Moderation-ux ticket 17: the shared base flag vocabulary ships
// identically to every node; `ai-generated` joins it; custom values stay
// open beside it.
void main() {
  testWidgets('AI-generated is a base flag and submits the wire value', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> requests = <EngineRequest>[];
    final AppLocalizations l10n = await AppLocalizations.delegate.load(
      const Locale('en'),
    );
    await pumpLocalizedApp(
      tester,
      const Scaffold(
        body: ModerationSheet(postId: 'root', authorNickname: 'Alice'),
      ),
      responses: <String, Map<String, Object?>>{
        'moderation.cwCategories': <String, Object?>{'categories': <Object?>[]},
      },
      onSend: requests.add,
    );
    await tester.pumpAndSettle();

    // The AI chip renders in the Notes group beside off-topic and nsfw.
    expect(find.text(l10n.moderationReasonAiGenerated), findsOneWidget);

    await tester.ensureVisible(find.text(l10n.moderationReasonAiGenerated));
    await tester.tap(find.text(l10n.moderationReasonAiGenerated));
    await tester.pump();
    final selectedChip = tester.widget<ChoiceChip>(
      find.widgetWithText(ChoiceChip, l10n.moderationReasonAiGenerated),
    );
    expect(selectedChip.selected, isTrue);
    await tester.ensureVisible(find.text(l10n.moderationSubmitReport));
    await tester.tap(find.text(l10n.moderationSubmitReport));
    await tester.pumpAndSettle();

    final EngineRequest flag = requests.singleWhere(
      (EngineRequest req) =>
          req.module == 'moderation' && req.operation == 'flag',
    );
    expect(flag.payload['namespace'], 'annotation');
    expect(flag.payload['value'], 'ai-generated');
  });

  testWidgets('standalone custom flag submits without a predefined reason', (
    WidgetTester tester,
  ) async {
    final requests = <EngineRequest>[];
    final l10n = await AppLocalizations.delegate.load(const Locale('en'));
    await pumpLocalizedApp(
      tester,
      const Scaffold(
        body: ModerationSheet(postId: 'root', authorNickname: 'Alice'),
      ),
      responses: <String, Map<String, Object?>>{
        'moderation.cwCategories': <String, Object?>{'categories': <Object?>[]},
      },
      onSend: requests.add,
    );
    await tester.pumpAndSettle();
    await tester.enterText(
      find.byWidgetPredicate(
        (Widget w) =>
            w is TextField &&
            w.decoration?.hintText == l10n.moderationCustomValueHint,
      ),
      'coordinated-harassment',
    );
    await tester.pump();
    await tester.ensureVisible(find.text(l10n.moderationSubmitReport));
    await tester.tap(find.text(l10n.moderationSubmitReport));
    await tester.pumpAndSettle();

    final flag = requests.singleWhere(
      (request) =>
          request.module == 'moderation' && request.operation == 'flag',
    );
    expect(flag.payload['namespace'], 'annotation');
    expect(flag.payload['value'], 'coordinated-harassment');
  });

  testWidgets(
    'severe and account behavior reasons join the shared vocabulary',
    (WidgetTester tester) async {
      final l10n = await AppLocalizations.delegate.load(const Locale('en'));
      await pumpLocalizedApp(
        tester,
        const Scaffold(
          body: ModerationSheet(postId: 'root', authorNickname: 'Alice'),
        ),
        responses: <String, Map<String, Object?>>{
          'moderation.cwCategories': <String, Object?>{
            'categories': <Object?>[],
          },
        },
      );
      await tester.pumpAndSettle();
      expect(find.text(l10n.moderationReasonScam), findsOneWidget);
      expect(find.text(l10n.moderationReasonDoxxing), findsOneWidget);
      expect(find.text(l10n.moderationReasonCsam), findsOneWidget);
      expect(find.text(l10n.moderationReasonBot), findsOneWidget);
      expect(find.text(l10n.moderationReasonImpersonation), findsOneWidget);
    },
  );

  testWidgets('person reports exclude content-only provenance labels', (
    WidgetTester tester,
  ) async {
    final l10n = await AppLocalizations.delegate.load(const Locale('en'));
    await pumpLocalizedApp(
      tester,
      const Scaffold(
        body: ModerationSheet(
          subjectPubkey: 'subject-pubkey',
          authorNickname: 'Alice',
        ),
      ),
      responses: <String, Map<String, Object?>>{
        'moderation.cwCategories': <String, Object?>{'categories': <Object?>[]},
      },
    );
    await tester.pumpAndSettle();
    expect(find.text(l10n.moderationReasonAiGenerated), findsNothing);
    expect(find.text(l10n.moderationReasonManipulatedMedia), findsNothing);
    expect(find.text(l10n.moderationReasonBot), findsOneWidget);
    expect(find.text(l10n.moderationReasonImpersonation), findsOneWidget);
  });
}
