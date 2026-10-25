// User-testing ticket 05, stage 4b: the screen a device shows when its account
// is not open. The Go half (a keyless composition root refuses with a named
// reason instead of booting a signerless node) is pinned in
// backend/pkg/v3/account and cmd/hyfae_ffi; what is pinned here is the reading
// of that answer: which state the reason picks, what the form refuses to send,
// and the two things a passphrase screen must never do - throw away what was
// typed, or offer an action the engine is known to refuse.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/app.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/src/app/account_gate.dart';
import 'package:frontend/src/app/engine_init_failed_screen.dart';
import 'package:frontend/src/core/contracts/account_reasons.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

import 'localized_app_harness.dart';

Future<AppLocalizations> _en() =>
    AppLocalizations.delegate.load(const Locale('en'));

const String _longEnough = 'correct horse battery staple';

void main() {
  late AppLocalizations l10n;

  setUp(() async {
    l10n = await _en();
  });

  /// The gate plus the record of what it asked the app to boot with. The app
  /// owns the engine (app.dart swaps it), so the gate's only output is here.
  Future<List<BootRequest>> pumpGate(
    WidgetTester tester,
    String reason, {
    bool busy = false,
  }) async {
    final List<BootRequest> booted = <BootRequest>[];
    await pumpLocalizedApp(
      tester,
      AccountGate(
        failure: EngineInitException(
          stage: 'identity',
          reason: reason,
          message: 'engine prose for a bug report',
        ),
        onBoot: (BootRequest account) async {
          booted.add(account);
        },
        busy: busy,
      ),
      appTheme: true,
    );
    // One bounded pump, not pumpAndSettle: the legacy state's storage read is a
    // completed Future, and a settled pump would hang on any spinner the tree
    // never resolves (the ledger this suite already pays for).
    await tester.pump();
    return booted;
  }

  testWidgets('a device with no account asks for a passphrase, not a retry', (
    WidgetTester tester,
  ) async {
    await pumpGate(tester, AccountReasons.noAccount);

    expect(find.text(l10n.accountGateCreateTitle), findsOneWidget);
    expect(find.text(l10n.accountGateCreateBody), findsOneWidget);
    // The engine's own prose is not shown on a state screen: it belongs on a
    // bug report, and here it would compete with the sentence to read.
    expect(find.text('engine prose for a bug report'), findsNothing);
    // The length rule is stated where the choice is made, and with the number
    // the engine enforces, not a number this file remembers.
    expect(
      find.text(l10n.accountGatePassphraseRule(kMinPassphraseLength)),
      findsOneWidget,
    );
    expect(find.text(l10n.accountGateActionCreate), findsOneWidget);
    // No account yet means no key to lose: "if the passphrase is gone" is a
    // sentence about the unlock screen.
    expect(find.text(l10n.accountGateNoRecovery), findsNothing);
    // Two fields: the passphrase and its repeat. No word field until asked for.
    expect(find.byType(TextFormField), findsNWidgets(2));
    expect(find.text(l10n.accountGateRecoveryPhraseLabel), findsNothing);
  });

  testWidgets('a passphrase under the minimum is refused before the engine', (
    WidgetTester tester,
  ) async {
    final List<BootRequest> booted = await pumpGate(
      tester,
      AccountReasons.noAccount,
    );

    await tester.enterText(find.byType(TextFormField).at(0), 'short');
    await tester.enterText(find.byType(TextFormField).at(1), 'short');
    await tester.tap(
      find.widgetWithText(FilledButton, l10n.accountGateActionCreate),
    );
    await tester.pump();

    // Nothing was booted: a short passphrase costs an Argon2id derivation to
    // refuse, and the rule is a character count.
    expect(booted, isEmpty);
    expect(
      find.text(l10n.accountGateErrorWeakPassphrase(kMinPassphraseLength)),
      findsOneWidget,
    );
    // Two fields that agree are not a mismatch, and saying they differ is how a
    // form teaches people to stop trusting it.
    expect(find.text(l10n.accountGateErrorPassphrasesDiffer), findsNothing);
  });

  testWidgets('two passphrases that disagree are caught here, not at 150 ms', (
    WidgetTester tester,
  ) async {
    final List<BootRequest> booted = await pumpGate(
      tester,
      AccountReasons.noAccount,
    );

    await tester.enterText(find.byType(TextFormField).at(0), _longEnough);
    await tester.enterText(find.byType(TextFormField).at(1), '${_longEnough}x');
    await tester.tap(
      find.widgetWithText(FilledButton, l10n.accountGateActionCreate),
    );
    await tester.pump();

    expect(booted, isEmpty);
    expect(find.text(l10n.accountGateErrorPassphrasesDiffer), findsOneWidget);
    expect(
      find.text(l10n.accountGateErrorWeakPassphrase(kMinPassphraseLength)),
      findsNothing,
    );

    // And the seal is not offered again until the fields agree.
    await tester.enterText(find.byType(TextFormField).at(1), _longEnough);
    await tester.tap(
      find.widgetWithText(FilledButton, l10n.accountGateActionCreate),
    );
    await tester.pump();
    expect(booted, hasLength(1));
    expect(booted.single.createAccount, isTrue);
    expect(booted.single.passphrase, _longEnough);
    expect(booted.single.restoreMnemonic, isNull);
  });

  testWidgets(
    'the sealed device asks for one field and says what a wrong guess means',
    (WidgetTester tester) async {
      final List<BootRequest> booted = await pumpGate(
        tester,
        AccountReasons.locked,
      );

      expect(find.text(l10n.accountGateUnlockTitle), findsOneWidget);
      expect(find.text(l10n.accountGateNoRecovery), findsOneWidget);
      // One field: the key already exists, so there is nothing to confirm and
      // nothing to choose.
      expect(find.byType(TextFormField), findsOneWidget);
      expect(find.text(l10n.accountGatePassphraseConfirmLabel), findsNothing);
      // And no route to the restore form: restoring onto a device that has an
      // account is answered with account-exists, so the button would be a promise
      // the engine is known to break.
      expect(find.text(l10n.accountGateActionHavePhrase), findsNothing);

      await tester.enterText(find.byType(TextFormField).first, _longEnough);
      await tester.tap(
        find.widgetWithText(FilledButton, l10n.accountGateActionUnlock),
      );
      await tester.pump();

      expect(booted.single.passphrase, _longEnough);
      expect(booted.single.createAccount, isFalse);
      expect(booted.single.restoreMnemonic, isNull);
    },
  );

  testWidgets('a wrong passphrase answers under the field and keeps the text', (
    WidgetTester tester,
  ) async {
    await pumpGate(tester, AccountReasons.locked);
    await tester.enterText(find.byType(TextFormField).first, 'mistyped word');

    // The next boot came back with wrong-passphrase. The screen must not move
    // and must not start over: the reader is standing at the field, with the
    // mistake already in it.
    await pumpGate(tester, AccountReasons.wrongPassphrase);
    await tester.pump();

    expect(find.text(l10n.accountGateErrorWrongPassphrase), findsOneWidget);
    expect(find.text(l10n.accountGateUnlockTitle), findsOneWidget);
    final TextEditingController kept = tester
        .widget<TextFormField>(find.byType(TextFormField).first)
        .controller!;
    expect(kept.text, 'mistyped word');
  });

  testWidgets('the create screen leads to the word form and boots a mnemonic', (
    WidgetTester tester,
  ) async {
    final List<BootRequest> booted = await pumpGate(
      tester,
      AccountReasons.noAccount,
    );

    await tester.tap(find.text(l10n.accountGateActionHavePhrase));
    await tester.pump();

    expect(find.text(l10n.accountGateRestoreTitle), findsOneWidget);
    expect(find.text(l10n.accountGateRecoveryPhraseLabel), findsOneWidget);
    // The sealing passphrase is still asked for: the words are the key, the
    // passphrase is what this device seals it with, and a restore needs both.
    expect(find.byType(TextFormField), findsNWidgets(2));

    // Tree order: the words first (they are what is being recovered), then the
    // passphrase this device will seal them with.
    await tester.enterText(
      find.byType(TextFormField).first,
      '  pod academy crane shift  ',
    );
    await tester.enterText(find.byType(TextFormField).last, _longEnough);
    await tester.tap(
      find.widgetWithText(FilledButton, l10n.accountGateActionRestore),
    );
    await tester.pump();

    expect(booted.single.restoreMnemonic, 'pod academy crane shift');
    expect(booted.single.passphrase, _longEnough);
    // A restore is not a create: the one-time reveal must not follow it.
    expect(booted.single.createAccount, isFalse);
  });

  testWidgets('a restore refused with account-exists does not move', (
    WidgetTester tester,
  ) async {
    await pumpGate(tester, AccountReasons.noAccount);
    await tester.tap(find.text(l10n.accountGateActionHavePhrase));
    await tester.pump();

    // The answer is about the form the reader is in, so the form stays and the
    // sentence appears: switching screens here would hide the words they typed
    // behind a passphrase field that cannot fix anything.
    await pumpGate(tester, AccountReasons.accountExists);
    await tester.pump();

    expect(find.text(l10n.accountGateRestoreTitle), findsOneWidget);
    expect(find.text(l10n.accountGateErrorAccountExists), findsOneWidget);
  });

  testWidgets('the legacy state shows no field and leads into the word form', (
    WidgetTester tester,
  ) async {
    final List<BootRequest> booted = await pumpGate(
      tester,
      AccountReasons.legacyPlaintext,
    );

    expect(find.text(l10n.accountGateLegacyTitle), findsOneWidget);
    expect(find.text(l10n.accountGateLegacyBody), findsOneWidget);
    // Nothing to type: no passphrase can open a key that was never sealed, so a
    // field here would invite the one answer the engine refuses.
    expect(find.byType(TextFormField), findsNothing);
    // On this tier (no browser storage to read) the honest label is the one that
    // does not claim a stored key.
    expect(find.text(l10n.accountGateActionUseStoredKey), findsNothing);
    expect(find.text(l10n.accountGateActionHavePhrase), findsOneWidget);
    // And no boot is possible from this state, which is why the action is a
    // route rather than a submit.
    await tester.tap(
      find.widgetWithText(FilledButton, l10n.accountGateActionHavePhrase),
    );
    await tester.pump();
    expect(booted, isEmpty);
    expect(find.text(l10n.accountGateRestoreTitle), findsOneWidget);
  });

  testWidgets(
    'an unrecognised reason asks for a passphrase rather than guessing',
    (WidgetTester tester) async {
      // corrupt-key is a real reason but not a state of its own: what it needs is
      // the same field, plus the engine's advice, which the copy carries.
      await pumpGate(tester, AccountReasons.corruptKey);
      expect(find.text(l10n.accountGateUnlockTitle), findsOneWidget);
      expect(find.text(l10n.accountGateErrorCorruptKey), findsOneWidget);
    },
  );

  testWidgets('a boot in flight disables the action and says so', (
    WidgetTester tester,
  ) async {
    await pumpGate(tester, AccountReasons.locked, busy: true);

    final FilledButton button = tester.widget<FilledButton>(
      find.byType(FilledButton),
    );
    expect(button.onPressed, isNull);
    expect(find.text(l10n.accountGateWorking), findsOneWidget);
  });

  testWidgets('a gate reason routes to the gate, not to the bug screen', (
    WidgetTester tester,
  ) async {
    // The routing itself (app.dart). The engine is a mock and the banner flag is
    // set, so a wrong routing would show BOTH the load-failure story and a node
    // that merely refused to open its key.
    final MockHyfaeEngine engine = MockHyfaeEngine();
    await engine.initialize();
    addTearDown(engine.shutdown);

    await tester.pumpWidget(
      HyfaeApp(
        engine: engine,
        usingMockEngine: true,
        initFailure: const EngineInitException(
          stage: 'identity',
          reason: AccountReasons.locked,
          message: 'sealed',
        ),
      ),
    );
    await tester.pump();

    expect(find.text(l10n.accountGateUnlockTitle), findsOneWidget);
    expect(find.byType(EngineInitFailedScreen), findsNothing);
    // Not a load failure, so the banner's different story stays off screen.
    expect(find.text(l10n.mockEngineBanner), findsNothing);
  });

  testWidgets('a refusal with no account reason still lands on the bug screen', (
    WidgetTester tester,
  ) async {
    // The other side of the same `if`, as its own test: HyfaeApp copies the
    // failure into its state on purpose (a re-boot replaces the engine, not the
    // widget), so one pump per screen is the only honest way to ask this.
    final MockHyfaeEngine engine = MockHyfaeEngine();
    await engine.initialize();
    addTearDown(engine.shutdown);

    await tester.pumpWidget(
      HyfaeApp(
        engine: engine,
        usingMockEngine: true,
        initFailure: const EngineInitException(
          stage: 'store',
          message: 'unable to open database file',
        ),
      ),
    );
    await tester.pump();

    expect(find.byType(AccountGate), findsNothing);
    expect(find.text(l10n.engineFailedTitle), findsOneWidget);
  });

  testWidgets('every reason the engine can answer with has a sentence', (
    WidgetTester tester,
  ) async {
    // The promise account_reasons.dart makes: the app handles every value the
    // boundary can carry. A reason added in pkg/v3/account and not here lands on
    // this assertion rather than on a screen with no title.
    for (final String reason in AccountReasons.all) {
      await pumpGate(tester, reason);
      final int titles = <String>[
        l10n.accountGateCreateTitle,
        l10n.accountGateUnlockTitle,
        l10n.accountGateRestoreTitle,
        l10n.accountGateLegacyTitle,
      ].where((String t) => find.text(t).evaluate().isNotEmpty).length;
      expect(
        titles,
        1,
        reason: 'reason "$reason" should render exactly one state title',
      );
    }
  });

  test('the gate reasons are the ones the engine answers at a cold device', () {
    // The list app.dart routes on. A reason added to pkg/v3/account without
    // being added here lands on the bug screen, which is the loud direction.
    expect(AccountReasons.gateReasons, contains(AccountReasons.noAccount));
    expect(AccountReasons.gateReasons, contains(AccountReasons.locked));
    expect(
      AccountReasons.gateReasons,
      contains(AccountReasons.legacyPlaintext),
    );
    expect(AccountReasons.gateReasons, everyElement(isNotEmpty));
    for (final String reason in AccountReasons.gateReasons) {
      expect(AccountReasons.all, contains(reason));
    }
  });
}
