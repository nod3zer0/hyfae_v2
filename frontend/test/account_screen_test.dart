// User-testing ticket 05, stage 4c: the account screen, the recovery phrase, and
// the log out. What is pinned here is the part the Go side cannot pin for
// itself: which rows a given account gets, that a passphrase change shows the
// same sentence the gate shows for the same refusal, and that the one action
// which stops the node asks first.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/app.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/src/app/account_screen.dart';
import 'package:frontend/src/app/app_control.dart';
import 'package:frontend/src/app/recovery_phrase_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

import 'localized_app_harness.dart';

Future<AppLocalizations> _en() =>
    AppLocalizations.delegate.load(const Locale('en'));

const String _localState = 'local';
const String _extensionState = 'extension';

Map<String, Map<String, Object?>> _identity({
  String custody = _localState,
  bool revealable = true,
  String legacyPlaintext = '',
}) => <String, Map<String, Object?>>{
  'identity.state': <String, Object?>{
    'pubkey': 'a' * 64,
    'npub': 'npub1diplomateexample',
    'custody': custody,
    'revealable': revealable,
    if (legacyPlaintext.isNotEmpty) 'legacyPlaintext': legacyPlaintext,
  },
};

/// The account screen, with the app-level actions supplied by the caller. The
/// log-out action belongs to whoever owns the engine - in the real app that is
/// `HyfaeApp`, one provider override below the root - so a test of the screen
/// has to stand in for that owner rather than let the screen pretend.
Future<MockHyfaeEngine> pumpAccount(
  WidgetTester tester, {
  Map<String, Map<String, Object?>>? responses,
  Map<String, Map<String, Object?>>? failures,
  void Function(EngineRequest request)? onSend,
  AppControl control = AppControl.unwired,
}) async {
  final MockHyfaeEngine engine = await pumpLocalizedApp(
    tester,
    const AccountScreen(),
    responses: responses,
    failures: failures,
    onSend: onSend,
    appTheme: true,
    overrides: [appControlProvider.overrideWithValue(control)],
  );
  // The screen reads `identity.state` through an AsyncNotifier, so the first
  // frame is the loading text and the rows only exist one round trip later.
  await tester.pumpAndSettle();
  return engine;
}

/// Pushes the fake clock past riverpod's retry budget.
///
/// A provider whose `build` throws is not in an error state immediately:
/// riverpod retries it ten times with exponential backoff (200ms doubling to a
/// 6.4s cap - `ProviderContainer.defaultRetry`) and until those are spent the
/// state is an `AsyncLoading` that happens to carry an error, which
/// `AsyncValue.when` reads as loading. So an error surface in this app arrives
/// roughly forty seconds after the failure, and a widget test has to walk the
/// clock past it - pumping frames alone never gets there, because a pending
/// retry timer schedules no frame. Verified, not assumed: the account screen
/// shows "Asking this node about its key" for the first 36 seconds of fake time
/// and the refusal at 40.
Future<void> _exhaustRetries(WidgetTester tester) async {
  for (int i = 0; i < 12; i++) {
    await tester.pump(const Duration(seconds: 4));
  }
}

/// Scrolls the account list until [target] exists on screen.
///
/// The screen is a `ListView`, so anything below the passphrase form - the
/// legacy-key notice, the log-out row - is not merely off screen but not built
/// at all, which is why `ensureVisible` is not enough here: it needs an element.
/// Entering text into a field does not need a visible widget either, so only the
/// rows this file taps or reads after scrolling need this.
Future<void> _revealRow(WidgetTester tester, Finder target) async {
  await tester.dragUntilVisible(
    target,
    find.byType(ListView),
    const Offset(0, -240),
  );
  await tester.pumpAndSettle();
}

/// Taps the re-seal button, scrolling it into view first.
Future<void> _tapChange(WidgetTester tester, AppLocalizations l10n) async {
  final Finder action = find.widgetWithText(
    FilledButton,
    l10n.accountChangeAction,
  );
  await _revealRow(tester, action);
  await tester.tap(action);
}

class _RecordingControl implements AppControl {
  int logOuts = 0;
  final List<String> deleted = <String>[];

  @override
  Future<void> logOut() async {
    logOuts++;
  }

  @override
  Future<void> deleteAccount(String pubkey) async {
    deleted.add(pubkey);
  }
}

void main() {
  late AppLocalizations l10n;

  setUp(() async {
    l10n = await _en();
  });

  testWidgets(
    'a local account gets its phrase, a passphrase form and a way out',
    (WidgetTester tester) async {
      await pumpAccount(tester, responses: _identity());

      expect(find.text('npub1diplomateexample'), findsOneWidget);
      expect(find.text(l10n.accountCustodyLocal), findsOneWidget);
      expect(find.text(l10n.accountRecoveryRow), findsOneWidget);
      await _revealRow(tester, find.text(l10n.accountChangeTitle));
      expect(find.text(l10n.accountChangeTitle), findsOneWidget);
      // The other custody story, and a warning about a key this device does not
      // have, are both absent.
      expect(find.text(l10n.accountCustodyExtension), findsNothing);
      expect(find.text(l10n.accountLegacyRow), findsNothing);
      // Deletion is visible immediately in the app bar, not only below the
      // fold. The bottom row remains as a second, explicit entry point.
      expect(find.byTooltip(l10n.accountDeleteRow), findsOneWidget);
      // The way out, once scrolled to.
      await _revealRow(tester, find.text(l10n.accountLogOutRow));
      expect(find.text(l10n.accountLogOutRow), findsOneWidget);
    },
  );

  testWidgets(
    'an extension account is told there is nothing here to write down',
    (WidgetTester tester) async {
      await pumpAccount(
        tester,
        responses: _identity(custody: _extensionState, revealable: false),
      );

      expect(find.text(l10n.accountCustodyExtension), findsOneWidget);
      // Not merely hidden-behind-a-failure: the rows are absent because there is
      // no key here to reveal or re-seal, and the sentence says that out loud so
      // the two missing rows do not read as a bug.
      expect(find.text(l10n.accountRecoveryRow), findsNothing);
      expect(find.text(l10n.accountChangeTitle), findsNothing);
      // Local data deletion is equally visible for an extension identity;
      // the extension's own key is outside this device's deletion scope.
      expect(find.byTooltip(l10n.accountDeleteRow), findsOneWidget);
      // Closing the session is still a thing an extension account can do.
      expect(find.text(l10n.accountLogOutRow), findsOneWidget);
    },
  );

  testWidgets('an unsealed key is named and left where it is', (
    WidgetTester tester,
  ) async {
    await pumpAccount(
      tester,
      responses: _identity(legacyPlaintext: 'IndexedDB hyfae-identity'),
    );

    // Below the fold, and a lazy list does not build what it has not scrolled
    // to: the row has to be brought on screen before it can be read.
    await _revealRow(tester, find.text(l10n.accountLegacyRow));
    expect(find.text(l10n.accountLegacyRow), findsOneWidget);
    // The store comes from identity.state, so the sentence names the real
    // location instead of a path this app guessed.
    expect(
      find.text(l10n.accountLegacyRowBody('IndexedDB hyfae-identity')),
      findsOneWidget,
    );
  });

  testWidgets(
    'a node that will not describe its key says so, and offers a retry',
    (WidgetTester tester) async {
      await pumpAccount(
        tester,
        failures: <String, Map<String, Object?>>{
          'identity.state': <String, Object?>{
            'message': 'identity: state closed',
          },
        },
      );
      await _exhaustRetries(tester);

      // The screen is the one place a reader would learn that the node is not
      // answering about their key, so it says that in words, carries the engine's
      // own line under it, and offers the re-read. (Forty seconds of "asking"
      // first: see [_exhaustRetries]. Whether that delay is the right one is
      // recorded as an open question in the ticket, not settled here.)
      expect(find.text(l10n.accountStateFailed), findsOneWidget);
      expect(find.textContaining('identity: state closed'), findsOneWidget);
      expect(find.text(l10n.commonRetry), findsOneWidget);
    },
  );

  testWidgets('a state answer missing its halves is named, not cast', (
    WidgetTester tester,
  ) async {
    // A `result` with no `pubkey`/`npub`/`custody` is the shape drift the
    // provider was written against: the honest surface is "this node would not
    // describe its own key" with the module's own words under it, not a
    // `Null is not a subtype of String` crash deep in a row builder - which is
    // the exact failure ticket 35 was about.
    await pumpAccount(
      tester,
      responses: <String, Map<String, Object?>>{
        'identity.state': <String, Object?>{'revealable': true},
      },
    );
    await _exhaustRetries(tester);

    expect(find.text(l10n.accountStateFailed), findsOneWidget);
    expect(
      find.textContaining('identity.state returned an unexpected shape'),
      findsOneWidget,
    );
  });

  testWidgets('a change sends both halves and says what changed', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> sent = <EngineRequest>[];
    await pumpAccount(
      tester,
      responses: <String, Map<String, Object?>>{
        ..._identity(),
        'identity.changePassword': <String, Object?>{'changed': true},
      },
      onSend: sent.add,
    );

    final List<Finder> fields = <Finder>[
      find.widgetWithText(TextFormField, l10n.accountChangeCurrentLabel),
      find.widgetWithText(TextFormField, l10n.accountChangeNewLabel),
      find.widgetWithText(TextFormField, l10n.accountChangeRepeatLabel),
    ];
    await _revealRow(tester, fields[0]);
    await tester.enterText(fields[0], 'the old words');
    await _revealRow(tester, fields[1]);
    await tester.enterText(fields[1], 'the new words, longer');
    await _revealRow(tester, fields[2]);
    await tester.enterText(fields[2], 'the new words, longer');
    await _tapChange(tester, l10n);
    await tester.pumpAndSettle();

    expect(find.text(l10n.accountChangeDone), findsOneWidget);
    final EngineRequest change = sent.singleWhere(
      (EngineRequest r) => r.operation == 'changePassword',
    );
    // `current` travels even though the app is already unlocked: the module
    // verifies it rather than trusting an open process.
    expect(change.payload['current'], 'the old words');
    expect(change.payload['next'], 'the new words, longer');
    // The typed passphrases are gone from the fields once the seal moved: the
    // form is not a place a passphrase waits in.
    final TextEditingController stillThere = tester
        .widget<TextFormField>(fields[0])
        .controller!;
    expect(stillThere.text, isEmpty);
  });

  testWidgets(
    'a refused change reads exactly like the same refusal at the gate',
    (WidgetTester tester) async {
      await pumpAccount(
        tester,
        responses: <String, Map<String, Object?>>{
          ..._identity(),
          'identity.changePassword': <String, Object?>{
            'changed': false,
            'reason': 'wrong-passphrase',
          },
        },
      );

      await _revealRow(
        tester,
        find.widgetWithText(TextFormField, l10n.accountChangeCurrentLabel),
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, l10n.accountChangeCurrentLabel),
        'mistyped',
      );
      await _revealRow(
        tester,
        find.widgetWithText(TextFormField, l10n.accountChangeNewLabel),
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, l10n.accountChangeNewLabel),
        'a new passphrase that is long',
      );
      await _revealRow(
        tester,
        find.widgetWithText(TextFormField, l10n.accountChangeRepeatLabel),
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, l10n.accountChangeRepeatLabel),
        'a new passphrase that is long',
      );
      await _tapChange(tester, l10n);
      await tester.pumpAndSettle();

      // The one table, on both sides of a boot: the same reason cannot read
      // differently here than it did at the unlock screen.
      expect(find.text(l10n.accountGateErrorWrongPassphrase), findsOneWidget);
      expect(find.text(l10n.accountChangeDone), findsNothing);
    },
  );

  testWidgets('a change the form can rule out never reaches the node', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> sent = <EngineRequest>[];
    await pumpAccount(tester, responses: _identity(), onSend: sent.add);

    await _revealRow(
      tester,
      find.widgetWithText(TextFormField, l10n.accountChangeCurrentLabel),
    );
    await tester.enterText(
      find.widgetWithText(TextFormField, l10n.accountChangeCurrentLabel),
      'the old words',
    );
    await _revealRow(
      tester,
      find.widgetWithText(TextFormField, l10n.accountChangeNewLabel),
    );
    await tester.enterText(
      find.widgetWithText(TextFormField, l10n.accountChangeNewLabel),
      'short',
    );
    await tester.enterText(
      find.widgetWithText(TextFormField, l10n.accountChangeRepeatLabel),
      'differing',
    );
    await _tapChange(tester, l10n);
    await tester.pump();

    expect(
      sent.where((EngineRequest r) => r.operation == 'changePassword'),
      isEmpty,
    );
    // The mismatch, not the length: two fields that disagree is the sharper
    // sentence, and both are true of what was typed.
    expect(find.text(l10n.accountGateErrorPassphrasesDiffer), findsOneWidget);
  });

  testWidgets('logging out asks first, and only then closes the node', (
    WidgetTester tester,
  ) async {
    final _RecordingControl control = _RecordingControl();
    await pumpAccount(tester, responses: _identity(), control: control);

    // The screen is a list and this row is last, so it is the one widget a test
    // cannot assume is even built at the default test-window height.
    final Finder logOut = find.text(l10n.accountLogOutRow);
    await _revealRow(tester, logOut);
    await tester.tap(logOut);
    await tester.pumpAndSettle();

    // The confirm exists because this is the one row on the screen that stops
    // the thing the whole app is running on, and its body is where "nothing is
    // deleted" has to be said before the press rather than after.
    expect(find.text(l10n.accountLogOutConfirmTitle), findsOneWidget);
    expect(find.text(l10n.accountLogOutConfirmBody), findsOneWidget);
    expect(control.logOuts, 0);

    await tester.tap(find.widgetWithText(FilledButton, l10n.accountLogOutRow));
    await tester.pumpAndSettle();
    expect(control.logOuts, 1);
  });

  testWidgets('a log out that is declined changes nothing', (
    WidgetTester tester,
  ) async {
    final _RecordingControl control = _RecordingControl();
    await pumpAccount(tester, responses: _identity(), control: control);

    final Finder logOut = find.text(l10n.accountLogOutRow);
    await _revealRow(tester, logOut);
    await tester.tap(logOut);
    await tester.pumpAndSettle();
    await tester.tap(find.text(l10n.commonCancel));
    await tester.pumpAndSettle();

    // Still on the account screen, with the button enabled again: declining is
    // not a half-done log out. (The title and the button, not the npub at the
    // top of the list: reaching this row scrolled the list, and a lazy list
    // disposes what it scrolls past. `bySubtype` because `OutlinedButton.icon`
    // returns an internal `_OutlinedButtonWithIcon`: `find.byType` matches the
    // exact runtime type, so `OutlinedButton` - or the shared `ButtonStyleButton`
    // - would find nothing at all.)
    expect(control.logOuts, 0);
    expect(find.text(l10n.accountTitle), findsOneWidget);
    expect(find.text(l10n.accountLoggingOut), findsNothing);
    expect(
      tester
          .widget<ButtonStyleButton>(
            find.ancestor(
              of: find.text(l10n.accountLogOutRow),
              matching: find.bySubtype<ButtonStyleButton>(),
            ),
          )
          .onPressed,
      isNotNull,
    );
  });

  testWidgets('account deletion confirms before naming the active pubkey', (
    WidgetTester tester,
  ) async {
    final _RecordingControl control = _RecordingControl();
    await pumpAccount(tester, responses: _identity(), control: control);

    final Finder delete = find.byTooltip(l10n.accountDeleteRow);
    await tester.tap(delete);
    await tester.pumpAndSettle();
    expect(find.text(l10n.accountDeleteConfirmTitle), findsOneWidget);
    expect(control.deleted, isEmpty);

    await tester.tap(find.text(l10n.commonCancel));
    await tester.pumpAndSettle();
    expect(control.deleted, isEmpty);

    await tester.tap(delete);
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, l10n.accountDeleteRow));
    await tester.pumpAndSettle();
    expect(control.deleted, <String>['a' * 64]);
  });

  testWidgets(
    'the phrase comes from the module and the acknowledgement ends the visit',
    (WidgetTester tester) async {
      bool acknowledged = false;
      await pumpLocalizedApp(
        tester,
        RecoveryPhraseScreen(onDone: () => acknowledged = true),
        responses: <String, Map<String, Object?>>{
          'identity.reveal': <String, Object?>{
            'mnemonic':
                'pod academy crane shift walnut ember '
                'meadow sparrow timber cobweb falcon harbor',
          },
        },
        appTheme: true,
      );
      await tester.pumpAndSettle();

      expect(find.text(l10n.recoveryTitle), findsOneWidget);
      expect(find.textContaining('pod academy crane shift'), findsOneWidget);
      // The words are selectable and copyable, and the screen says what a
      // clipboard is worth.
      expect(find.byType(SelectableText), findsOneWidget);
      expect(find.text(l10n.recoveryClipboardNote), findsOneWidget);

      // The one-time visit has no back affordance: dismissing it would be the app
      // forgetting, on the reader's behalf, that the phrase was never saved.
      expect(find.byIcon(Icons.arrow_back), findsNothing);

      final Finder confirm = find.text(l10n.recoveryConfirm);
      await tester.ensureVisible(confirm);
      await tester.pump();
      await tester.tap(confirm);
      expect(acknowledged, isTrue);
    },
  );

  testWidgets('an identity with no phrase is told so, in the module’s words', (
    WidgetTester tester,
  ) async {
    const String moduleSays =
        'identity: this identity has no recovery phrase to reveal '
        '(it is signed by a browser extension, not by a key this device holds)';
    await pumpLocalizedApp(
      tester,
      const RecoveryPhraseScreen(),
      failures: <String, Map<String, Object?>>{
        'identity.reveal': <String, Object?>{'message': moduleSays},
      },
      appTheme: true,
    );
    await tester.pumpAndSettle();

    // The refusal is shown rather than paraphrased: paraphrasing "there is
    // nothing to write down" into "something went wrong" sends the reader
    // hunting for a bug that does not exist.
    expect(find.textContaining('no recovery phrase to reveal'), findsOneWidget);
    expect(find.text(l10n.recoveryCopy), findsNothing);
    expect(find.byType(SelectableText), findsNothing);
  });

  testWidgets(
    'a created account is met by the phrase, then the name, and each ends once',
    (WidgetTester tester) async {
      // The app-level half of "show once": the flags come from the boot that
      // created the account, and the two acknowledgements are the only things
      // that clear them. `whoami` is stubbed to fail deliberately - what the
      // shell does with a working identity is a different test's business, and
      // mounting five live tabs to prove two screens go away would put a lot of
      // unrelated engine traffic between this test and what it claims.
      final MockHyfaeEngine engine = MockHyfaeEngine(
        responses: <String, Map<String, Object?>>{
          'identity.reveal': <String, Object?>{'mnemonic': 'one two three'},
        },
        failures: <String, Map<String, Object?>>{
          'identity.whoami': <String, Object?>{'message': 'no identity yet'},
        },
      );
      await engine.initialize();
      addTearDown(engine.shutdown);

      await tester.pumpWidget(HyfaeApp(engine: engine, createdAccount: true));
      await tester.pump();

      // In front of the app rather than over it: there is no feed behind this
      // screen yet, which is why it replaces the shell instead of being pushed.
      expect(find.text(l10n.recoveryTitle), findsOneWidget);
      expect(find.textContaining('one two three'), findsOneWidget);

      final Finder confirm = find.text(l10n.recoveryConfirm);
      await tester.ensureVisible(confirm);
      await tester.pump();
      await tester.tap(confirm);
      await tester.pump();

      // The phrase is the account itself and the name is a statement on its
      // behalf, so the name step comes second, not instead (live report
      // 2026-10-29: this step did not exist and a create never asked).
      expect(find.text(l10n.recoveryTitle), findsNothing);
      expect(find.text(l10n.accountNameTitle), findsOneWidget);

      await tester.tap(find.text(l10n.accountNameActionSkip));
      await tester.pump();
      expect(find.text(l10n.accountNameTitle), findsNothing);

      // Re-pumping the SAME widget - the one that asked for both screens -
      // brings neither back, so what ended the visits was state the app
      // consumed and not the screens dismissing themselves.
      await tester.pumpWidget(HyfaeApp(engine: engine, createdAccount: true));
      await tester.pump();
      expect(find.text(l10n.recoveryTitle), findsNothing);
      expect(find.text(l10n.accountNameTitle), findsNothing);
    },
  );
}
