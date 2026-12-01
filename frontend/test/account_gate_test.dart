// User-testing ticket 05, stage 4b: the screen a device shows when its account
// is not open. The Go half (a keyless composition root refuses with a named
// reason instead of booting a signerless node) is pinned in
// backend/pkg/v3/account and cmd/hyfae_ffi; what is pinned here is the reading
// of that answer: which state the reason picks, what the form refuses to send,
// and the two things a passphrase screen must never do - throw away what was
// typed, or offer an action the engine is known to refuse.
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/app.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/src/app/account_form_copy.dart';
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
    // The gate's slot listing reads the data directory through path_provider,
    // and the test binding never answers an unmocked platform channel - the
    // future hangs rather than erroring. These tests mean "a device with no
    // listed accounts" (the picker's twin file, account_picker_gate_test.dart,
    // owns every non-empty listing through a provider override), so an empty
    // reply IS the device under test; without it every count-dependent reason
    // would stall on the waiting scaffold forever.
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(
          const MethodChannel('plugins.flutter.io/path_provider'),
          (MethodCall call) async => '',
        );
    addTearDown(() {
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(
            const MethodChannel('plugins.flutter.io/path_provider'),
            null,
          );
    });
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
        // The stub answers "an account opened" (auth-login ticket 03 made the
        // answer a bool): what is under test here is the request the gate
        // builds, and a stub that claimed a refusal would be modelling a
        // sentence none of these tests is about.
        onBoot: (BootRequest account) async {
          booted.add(account);
          return true;
        },
        busy: busy,
      ),
      appTheme: true,
    );
    // One bounded pump, not pumpAndSettle: the legacy state's storage read is a
    // completed Future, and a settled pump would hang on any spinner the tree
    // never resolves (the ledger this suite already pays for).
    await tester.pump();
    // Since multi-account ticket 04 the gate reads the slot listing before it
    // settles states like `locked` (one account is a form, several is the
    // picker), so a gate whose reason depends on the count settles on the
    // SECOND pump: the first resolves the listing's future, this one builds
    // the state it picked. The listing reads the native seam over the mocked
    // path_provider channel from setUp, which answers empty - every reason in
    // this file therefore behaves as a zero-account device, exactly what these
    // tests predate the picker for.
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
    // It is a passphrase being CHOSEN, not typed-from-memory, so it is
    // confirmed exactly as create and import confirm theirs.
    expect(find.byType(TextFormField), findsNWidgets(3));

    // Tree order: the words first (they are what is being recovered), then the
    // passphrase this device will seal them with, then its confirmation.
    await tester.enterText(
      find.byType(TextFormField).first,
      '  pod academy crane shift  ',
    );
    await tester.enterText(find.byType(TextFormField).at(1), _longEnough);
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

  // ---------------------------------------------------------------------
  // The import form: a NIP-49 backup pasted at a cold device (ticket 01's boot
  // input, ADR 0040). What is pinned here is the shape of the boot it produces
  // and the three things it must refuse to send.
  // ---------------------------------------------------------------------

  /// A blob of the right shape. Nothing parses it on this side: the whole string
  /// goes to `hy_init`, which is the only place NIP-49 lives.
  const String blob =
      'ncryptsec1qg9z8v3c6x2k9m4t7p1r5s0y6h3j4f2d8b0n1q7w3e5r9t2y6u';

  /// The gate on a cold device, walked into the import form.
  ///
  /// The surface is stretched first because this form carries four fields (the
  /// backup, its password, the new passphrase, and that passphrase repeated) and
  /// the default 800x600 test window cuts the last two below the fold. A field
  /// that cannot be hit is a field that cannot be asserted on, and scrolling a
  /// form into view for every test would be testing the scroll view.
  Future<List<BootRequest>> pumpImportForm(WidgetTester tester) async {
    tester.view.physicalSize = const Size(1200, 2400);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    final List<BootRequest> booted = await pumpGate(
      tester,
      AccountReasons.noAccount,
    );
    await tester.tap(find.text(l10n.accountGateActionHaveBackup));
    await tester.pump();
    return booted;
  }

  testWidgets('the cold device offers the backup beside the words, not below them', (
    WidgetTester tester,
  ) async {
    final List<BootRequest> booted = await pumpGate(
      tester,
      AccountReasons.noAccount,
    );

    // Both ways in are on the create screen. A NIP-49 backup has no words in it,
    // so a reader holding one had no route at all while the phrase link was the
    // only verb here.
    expect(find.text(l10n.accountGateActionHavePhrase), findsOneWidget);
    expect(find.text(l10n.accountGateActionHaveBackup), findsOneWidget);

    await tester.tap(find.text(l10n.accountGateActionHaveBackup));
    await tester.pump();

    expect(find.text(l10n.accountGateImportTitle), findsOneWidget);
    // Nothing is a boot: choosing how to arrive is not arriving.
    expect(booted, isEmpty);
    // Four fields, in this order: what is recovered first, then the two secrets
    // that open it and lock it here, then the lock typed twice because a passphrase
    // this device has never had cannot be recovered by anyone.
    expect(find.byType(TextFormField), findsNWidgets(4));
    expect(find.text(l10n.accountGateBackupLabel), findsOneWidget);
    expect(find.text(l10n.accountGateBackupPasswordLabel), findsOneWidget);
    expect(find.text(l10n.accountGatePassphraseConfirmLabel), findsOneWidget);
    // The consequence of the format, stated before anything is signed: this
    // account will never have words to show.
    expect(find.text(l10n.accountGateImportBody), findsOneWidget);
    // And a way back, because on a cold device "make a new account instead" is
    // something the engine will honour.
    expect(find.text(l10n.accountGateActionCreateInstead), findsOneWidget);
  });

  testWidgets('the import boots three separate secrets and does not create', (
    WidgetTester tester,
  ) async {
    final List<BootRequest> booted = await pumpImportForm(tester);

    await tester.enterText(find.byType(TextFormField).at(0), '  $blob \n');
    await tester.enterText(find.byType(TextFormField).at(1), 'backup password');
    await tester.enterText(find.byType(TextFormField).at(2), _longEnough);
    await tester.enterText(find.byType(TextFormField).at(3), _longEnough);
    await tester.tap(
      find.widgetWithText(FilledButton, l10n.accountGateActionImport),
    );
    await tester.pump();

    expect(booted, hasLength(1));
    // Whitespace trimmed, case and everything else left exactly as pasted: a
    // paste from a password manager brings a newline, and bech32 refuses it, but
    // rewriting key material to be helpful is not this screen's call.
    expect(booted.single.ncryptsec, blob);
    // Two fields, two secrets, and no code anywhere that copies one into the
    // other (ADR 0040): the backup's password outlives the sealing passphrase.
    expect(booted.single.ncryptsecPassword, 'backup password');
    expect(booted.single.passphrase, _longEnough);
    // An import is not a create, so the one-time phrase screen must not follow
    // it. It would have nothing to show: this account has no words.
    expect(booted.single.createAccount, isFalse);
    expect(booted.single.restoreMnemonic, isNull);
    expect(booted.single.toJson()['ncryptsec'], blob);
    expect(booted.single.toJson()['ncryptsecPassword'], 'backup password');
  });

  testWidgets('a forgotten paste is refused here, not turned into a lock screen', (
    WidgetTester tester,
  ) async {
    final List<BootRequest> booted = await pumpImportForm(tester);

    await tester.enterText(find.byType(TextFormField).at(1), 'backup password');
    await tester.enterText(find.byType(TextFormField).at(2), _longEnough);
    await tester.enterText(find.byType(TextFormField).at(3), _longEnough);
    await tester.tap(
      find.widgetWithText(FilledButton, l10n.accountGateActionImport),
    );
    await tester.pump();

    // The boot that an empty blob would have become is an ordinary unlock: the
    // engine reads nothing in the field, answers `no-account`, and the reader is
    // moved to a create screen with their paste gone. So nothing leaves.
    expect(booted, isEmpty);
    expect(find.text(l10n.accountGateErrorBackupMissing), findsOneWidget);
    expect(find.text(l10n.accountGateImportTitle), findsOneWidget);
  });

  testWidgets('text that is not a backup never reaches the engine', (
    WidgetTester tester,
  ) async {
    final List<BootRequest> booted = await pumpImportForm(tester);

    // An nsec is the right kind of secret in the wrong envelope. It is refused on
    // shape here and by the engine on parse; what matters is that the sentence
    // points at the field, and that the form does not move.
    await tester.enterText(find.byType(TextFormField).at(0), 'nsec1qqqqqqqqq');
    await tester.enterText(find.byType(TextFormField).at(1), 'backup password');
    await tester.enterText(find.byType(TextFormField).at(2), _longEnough);
    await tester.enterText(find.byType(TextFormField).at(3), _longEnough);
    await tester.tap(
      find.widgetWithText(FilledButton, l10n.accountGateActionImport),
    );
    await tester.pump();

    expect(booted, isEmpty);
    expect(find.text(l10n.accountGateErrorBackupMissing), findsOneWidget);
  });

  testWidgets('an empty backup password is refused before a derivation is spent', (
    WidgetTester tester,
  ) async {
    final List<BootRequest> booted = await pumpImportForm(tester);

    await tester.enterText(find.byType(TextFormField).at(0), blob);
    await tester.enterText(find.byType(TextFormField).at(2), _longEnough);
    await tester.enterText(find.byType(TextFormField).at(3), _longEnough);
    await tester.tap(
      find.widgetWithText(FilledButton, l10n.accountGateActionImport),
    );
    await tester.pump();

    // NIP-49 permits an empty password; this app does not. The engine would say
    // so, after ~100 ms of scrypt, with the sentence meant for a wrong password -
    // which is a worse reading of an empty box than this one.
    expect(booted, isEmpty);
    expect(
      find.text(l10n.accountGateErrorBackupPasswordMissing),
      findsOneWidget,
    );
    expect(find.text(l10n.accountGateErrorWrongExportPassword), findsNothing);
  });

  testWidgets('a short passphrase is refused before an import seals anything', (
    WidgetTester tester,
  ) async {
    final List<BootRequest> booted = await pumpImportForm(tester);

    // The blob is fine and so is its password: what fails is the passphrase this
    // device is about to be locked with, which is the engine's rule and checked
    // early for the same reason the create form checks it (no Argon2id spent).
    await tester.enterText(find.byType(TextFormField).at(0), blob);
    await tester.enterText(find.byType(TextFormField).at(1), 'backup password');
    await tester.enterText(find.byType(TextFormField).at(2), 'short');
    await tester.enterText(find.byType(TextFormField).at(3), 'short');
    await tester.tap(
      find.widgetWithText(FilledButton, l10n.accountGateActionImport),
    );
    await tester.pump();

    expect(booted, isEmpty);
    expect(
      find.text(l10n.accountGateErrorWeakPassphrase(kMinPassphraseLength)),
      findsOneWidget,
    );
    expect(find.text(l10n.accountGateErrorBackupMissing), findsNothing);
  });

  testWidgets('a wrong backup password re-asks the backup box, not the device one', (
    WidgetTester tester,
  ) async {
    await pumpImportForm(tester);
    await tester.enterText(find.byType(TextFormField).at(0), blob);
    await tester.enterText(find.byType(TextFormField).at(1), 'mistyped');

    // The engine's own words for this are wrong-export-password, spelled apart
    // from wrong-passphrase precisely so a screen does not send the reader back to
    // the other field. Staying on this form is half of that; the sentence is the
    // other half.
    await pumpGate(tester, AccountReasons.wrongExportPassword);
    await tester.pump();

    expect(find.text(l10n.accountGateImportTitle), findsOneWidget);
    expect(find.text(l10n.accountGateUnlockTitle), findsNothing);
    expect(find.text(l10n.accountGateErrorWrongExportPassword), findsOneWidget);
    expect(find.text(l10n.accountGateErrorWrongPassphrase), findsNothing);
    // And the paste survived the wrong password: retyping 140 characters of
    // ciphertext is how a recoverable account becomes an afternoon.
    final TextEditingController kept = tester
        .widget<TextFormField>(find.byType(TextFormField).at(0))
        .controller!;
    expect(kept.text, blob);
  });

  testWidgets('an unreadable backup is named as the backup, not the stored key', (
    WidgetTester tester,
  ) async {
    await pumpImportForm(tester);

    // corrupt-key from an import is about the bytes that were just pasted. The
    // gate's usual sentence for it talks about the key stored on this device and
    // offers a recovery phrase, which is advice nobody in this form can take.
    await pumpGate(tester, AccountReasons.corruptKey);
    await tester.pump();

    expect(find.text(l10n.accountGateImportTitle), findsOneWidget);
    expect(find.text(l10n.accountGateErrorBackupUnreadable), findsOneWidget);
    expect(find.text(l10n.accountGateErrorCorruptKey), findsNothing);
  });

  testWidgets(
    'an unrecognised reason asks for a passphrase rather than guessing',
    (WidgetTester tester) async {
      // corrupt-key is a real reason but not a state of its own: what it needs is
      // the same field, plus the engine's advice, which the copy carries.
      await pumpGate(tester, AccountReasons.corruptKey);
      expect(find.text(l10n.accountGateUnlockTitle), findsOneWidget);
      expect(find.text(l10n.accountGateErrorCorruptKey), findsOneWidget);
      // The backup wording belongs to the import form only: outside it, the
      // unreadable thing is this device's stored key and nothing else.
      expect(find.text(l10n.accountGateErrorBackupUnreadable), findsNothing);
    },
  );

  test('a boot carries the backup fields only when it has a backup', () {
    // The widget checks the form, and this is the layer below it: an empty
    // ncryptsec must not be sent at all, because to `hy_init` a present-but-empty
    // field would read as a boot that is not importing anything.
    expect(BootRequest.unlockExisting.toJson(), isEmpty);
    expect(
      const BootRequest(
        passphrase: 'x',
        ncryptsec: '',
        ncryptsecPassword: '',
      ).toJson().keys,
      isNot(contains('ncryptsec')),
    );
    const BootRequest withBackup = BootRequest(
      passphrase: 'device passphrase',
      ncryptsec: blob,
      ncryptsecPassword: 'backup password',
    );
    expect(withBackup.toJson()['ncryptsec'], blob);
    expect(withBackup.toJson()['ncryptsecPassword'], 'backup password');
    expect(withBackup.toJson()['createAccount'], isNull);
  });

  test('the browser-only asks never reach a Go engine', () {
    // NIP-07 is `window.nostr` and a wrap key is IndexedDB, so the native tier
    // has no code path that could honour either flag and no refusal to answer
    // with: both stay on the Dart side, where WasmHyfaeEngine hands them to its
    // own browser glue as arguments of init (auth-login tickets 03 and 02).
    // Sending them would be describing a capability to an engine that cannot
    // keep the promise - and a Go engine that got `keepSignedIn` would have
    // nothing to answer with except a refusal the reader never asked for.
    //
    // The `toString` half is the same fields' other duty: neither is secret, and
    // a log line that cannot say which boot was asked for cannot say which one
    // failed.
    const BootRequest ext = BootRequest(extensionAccount: true);
    expect(ext.toJson(), isEmpty);
    expect(ext.toString(), contains('extension: true'));
    expect(BootRequest.unlockExisting.toString(), contains('extension: false'));

    const BootRequest kept = BootRequest(
      passphrase: 'long-enough-phrase',
      keepSignedIn: true,
    );
    // The one thing this must not do is put the ask in the config the engine
    // redacts: the flag is not secret, but it is also not the engine's business,
    // and the passphrase beside it is exactly the pairing that would make a
    // future reader think the Go side was being asked to remember something.
    expect(
      kept.toJson(),
      equals(<String, Object?>{'password': kept.passphrase}),
    );
    expect(kept.toString(), contains('keepSignedIn: true'));
    expect(
      BootRequest.unlockExisting.toString(),
      contains('keepSignedIn: false'),
    );
  });

  test('the boot a log prints names neither the backup nor either secret', () {
    // FfiHyfaeEngine spreads toJson() into the hy_init config, which the engine
    // redacts before printing it; `toString` is the one path that prints a boot
    // without that guard, so it is the one that has to hold the line itself.
    const BootRequest req = BootRequest(
      passphrase: 'device passphrase',
      ncryptsec: blob,
      ncryptsecPassword: 'backup password',
    );
    final String printed = req.toString();
    expect(printed, isNot(contains(blob)));
    expect(printed, isNot(contains('backup password')));
    expect(printed, isNot(contains('device passphrase')));
    expect(printed, contains('backup: set'));
    expect(printed, contains('backupPassword: set'));
    expect(printed, contains('passphrase: set'));
    expect(BootRequest.unlockExisting.toString(), contains('backup: none'));
  });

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
        l10n.accountGateImportTitle,
        l10n.accountGateLegacyTitle,
        l10n.accountGatePickerTitle,
      ].where((String t) => find.text(t).evaluate().isNotEmpty).length;
      expect(
        titles,
        1,
        reason: 'reason "$reason" should render exactly one state title',
      );
    }
  });

  test('every reason that answers a form has a sentence for that form', () {
    // The other half of the same promise. A gate reason moves the screen and is
    // explained by that screen's body; a form reason has nowhere to live except
    // this table, so a reason added in pkg/v3/account without a line here reads as
    // the generic "something went wrong" on the screen whose field is the problem.
    // It also catches the subtler miss: a line added to the table with no ARB
    // string behind it would not compile, which is why this is cheap to assert.
    for (final String reason in AccountReasons.all) {
      if (AccountReasons.gateReasons.contains(reason)) continue;
      expect(
        accountFormCopy(l10n, reason),
        isNotNull,
        reason: 'reason "$reason" reaches a form with no copy',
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
