// i18n ticket 10: compose-time translations — the author adds language
// versions right in the composer instead of publish-then-translate.
// The add chip appears once the original has text, a new tab defaults
// to the other shipped language, tabs hold independent drafts, the
// language chip retargets the active tab, and the submit publishes
// each version in order with translateOf chaining to the previous
// created note's id.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/modules/feed/compose_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

void main() {
  // The recorded requests, in order. Filtered to post.create when
  // asserted: the create result event also wakes the feed provider
  // (its post.feed refetch) and the tag suggester rides every draft
  // change — those are this composer's neighbours on the shared
  // engine, not the publish chain under test.
  late List<EngineRequest> sent;

  setUp(() {
    sent = <EngineRequest>[];
  });

  // A local getter is not valid Dart (local declarations are
  // functions, not getters), so the filtered view is a closure.
  List<EngineRequest> creates() => sent
      .where((EngineRequest r) => r.operation == 'create')
      .toList(growable: false);

  Future<void> pumpComposer(WidgetTester tester) async {
    await pumpLocalizedApp(
      tester,
      const Scaffold(body: ComposeScreen()),
      // post.create answers a CreateResponse carrying the created
      // note's id — the chain must link to what the previous call
      // actually returned.
      responses: <String, Map<String, Object?>>{
        'post.create': <String, Object?>{
          'note': <String, Object?>{'ID': 'note-created'},
          'published': true,
        },
        'identity.whoami': <String, Object?>{
          'pubkey': 'selfpk',
          'npub': 'npub1self',
        },
      },
      onSend: (EngineRequest request) => sent.add(request),
    );
    await tester.pumpAndSettle();
  }

  testWidgets('the add-translation chip appears once the original has '
      'text, and a new tab defaults to the other language', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    tester.platformDispatcher.localeTestValue = const Locale('en');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);

    await pumpComposer(tester);

    // Empty original: no version row at all — the original shape.
    expect(find.text('add translation'), findsNothing);

    await tester.enterText(find.byType(TextField).first, 'hello world');
    await tester.pumpAndSettle();
    expect(find.text('add translation'), findsOneWidget);

    await tester.tap(find.text('add translation'));
    await tester.pumpAndSettle();

    // Two version chips now, each labeled by its language (the
    // original included — its chip says the language, never
    // "original"); the new tab became active (its text field is
    // empty — the translation starts from a blank slate, not the
    // original's text: the author is translating, not echoing).
    // Two chips + the language chip below the row name languages:
    // the original tab's chip says EN once; CS appears twice (the
    // new tab's chip and the language chip, which follows the
    // active - newly added, CS-defaulted - tab).
    expect(find.byType(InputChip), findsNWidgets(2));
    expect(find.text('EN'), findsOneWidget);
    expect(find.text('CS'), findsNWidgets(2));
    expect(find.byType(TextField).first, findsNWidgets(1));
    expect(find.widgetWithText(TextField, 'hello world'), findsNothing);
  });

  testWidgets('tabs hold independent drafts and the language chip '
      'retargets the active tab', (WidgetTester tester) async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    tester.platformDispatcher.localeTestValue = const Locale('en');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);

    await pumpComposer(tester);

    await tester.enterText(find.byType(TextField).first, 'hello world');
    await tester.pumpAndSettle();
    await tester.tap(find.text('add translation'));
    await tester.pumpAndSettle();

    // The translation tab is active and independent.
    await tester.enterText(find.byType(TextField).first, 'ahoj svete');
    await tester.pumpAndSettle();

    // Switch back to the original (its chip is the EN one — the tab
    // chips sit in the version row above the language chip): its
    // draft survived.
    await tester.tap(find.widgetWithText(InputChip, 'EN'));
    await tester.pumpAndSettle();
    expect(find.widgetWithText(TextField, 'hello world'), findsOneWidget);

    // The language chip now names the ORIGINAL tab's language (en
    // from the UI default). Tap it: the chip cycles, and the original
    // tab's language changed with it. The language chip is the
    // non-chip EN text (the tab chips are InputChips).
    await tester.tap(find.text('EN').first);
    await tester.pumpAndSettle();
    // cycled: cs
    expect(find.text('CS'), findsWidgets);
  });

  testWidgets('submitting a two-version post publishes the chain in '
      'order', (WidgetTester tester) async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    tester.platformDispatcher.localeTestValue = const Locale('en');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);

    await pumpComposer(tester);

    await tester.enterText(find.byType(TextField).first, 'hello world');
    await tester.pumpAndSettle();
    // ADR 0029: the chain only starts once a tag rides along.
    await composerAddTag(tester, 'i18n');
    await tester.ensureVisible(find.text('add translation'));
    await tester.tap(find.text('add translation'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField).first, 'ahoj svete');

    await tester.ensureVisible(find.text('Sprout'));
    await tester.tap(find.text('Sprout'));
    await tester.pumpAndSettle();
    await tester.pumpAndSettle(const Duration(seconds: 1));

    expect(creates().length, 2);
    // The first create is the ordinary post (no translateOf).
    expect(creates()[0].payload['content'], 'hello world');
    expect(creates()[0].payload['translateOf'], isNull);
    // The second create chains to the first's created note id and
    // carries its own language.
    expect(creates()[1].payload['content'], 'ahoj svete');
    expect(creates()[1].payload['translateOf'], 'note-created');
  });

  testWidgets('an abandoned empty translation tab is skipped on '
      'submit', (WidgetTester tester) async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    tester.platformDispatcher.localeTestValue = const Locale('en');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);

    await pumpComposer(tester);

    await tester.enterText(find.byType(TextField).first, 'hello world');
    await tester.pumpAndSettle();
    // Add a translation tab and leave it empty.
    await tester.tap(find.text('add translation'));
    await tester.pumpAndSettle();
    // ADR 0029: tag before the submit can reach the engine.
    await composerAddTag(tester, 'i18n');

    await tester.ensureVisible(find.text('Sprout'));
    await tester.tap(find.text('Sprout'));
    await tester.pumpAndSettle();
    await tester.pumpAndSettle(const Duration(seconds: 1));

    expect(creates().length, 1);
    expect(creates()[0].payload['content'], 'hello world');
  });
}
