// User-testing ticket 02: keeping the phrase's two secrets somewhere that outlives
// the screen.
//
// What is pinned here is the reporting, not the keyring. The screen cannot know
// whether a vault entry survives a month, but it can be wrong about the one round
// trip it just did - and "Kept in this device's vault" over a write that never
// landed is the single worst sentence this feature can produce, because the reader
// stops looking for their backup at exactly the moment they start needing it. So
// every outcome the seam can answer (kept, refused, unconfirmed, and the two
// refusals that come from the module instead of the vault) gets a test of its own
// wording, and the fakes record what was asked for so a wrong *artifact* - the
// wrong secret, the wrong account, the phrase where the ciphertext belongs - fails
// here rather than in someone's keyring UI.
//
// What is NOT here, and cannot be on this machine: which tier's button the screen
// shows on a browser. `vaultSupported()` is a compile-time fact about the build, so
// `flutter test` always selects the desktop arm; the tier mapping is asserted as a
// mapping (`tier -> label`) rather than as this machine's answer, and the three
// arms' own answers are pinned at source level in secret_store_guard_test.dart.
import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/shared/utils/npub.dart';
import 'package:frontend/src/app/account_gate.dart' show kMinPassphraseLength;
import 'package:frontend/src/app/recovery_phrase_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/secret_store_actions.dart';
import 'package:frontend/src/core/ffi/secret_store_seam.dart';

import 'localized_app_harness.dart';

// 64 hex characters, which is what `encodeNpub` needs to have an npub to build.
final String _pubkey = 'a' * 64;
const String _phrase =
    'pod academy crane shift walnut ember meadow sparrow timber cobweb falcon harbor';
const String _blob = 'ncryptsec1qgg994435kpulh5lghx8e9lnv5txr0g7kp0l3ym3';
const String _backupPassword = 'a backup password';

/// One recorded `saveVaultSecret`, so a test can read what the screen actually
/// filed rather than that a call happened.
class RecordedSave {
  const RecordedSave({
    required this.entry,
    required this.account,
    required this.secret,
    required this.label,
  });

  final VaultEntry entry;
  final String account;
  final String secret;
  final String label;
}

class FakeVault {
  FakeVault({
    this.result = VaultWrite.kept,
    this.hang = false,
    this.throws = false,
    this.passkeyResult = PasskeyWrite.unavailable,
    this.passkeyTakes = false,
    this.passkeySecret,
  });

  final VaultWrite result;

  /// Never resolves, to catch the frame in which a second tap would fire a second
  /// export of the same key.
  final bool hang;
  final bool throws;

  /// The passkey vault's answers (ADR 0040 amendment). [passkeyTakes] false is
  /// the default because the test VM's build answers for a desktop tier; a
  /// test that wants the browser's row says so out loud, the same way one
  /// that wants the keep-signed-in box does.
  final PasskeyWrite passkeyResult;
  final bool passkeyTakes;

  /// What a read hands back, when the test drives the gate's fill row.
  final String? passkeySecret;

  final List<RecordedSave> saves = <RecordedSave>[];
  final List<RecordedSave> passkeySaves = <RecordedSave>[];
  final List<String> filenames = <String>[];
  final List<String> downloads = <String>[];
  final List<String> clipboard = <String>[];

  Future<VaultWrite> save({
    required VaultEntry entry,
    required String account,
    required String secret,
    required String label,
  }) async {
    saves.add(
      RecordedSave(
        entry: entry,
        account: account,
        secret: secret,
        label: label,
      ),
    );
    if (throws) {
      throw Exception('vault: the session bus refused the call');
    }
    if (hang) {
      // Never completed on purpose: the future this returns is what keeps `_busy`
      // true, which is the state the assertion below is about.
      return Completer<VaultWrite>().future;
    }
    return result;
  }

  Future<PasskeyWrite> passkeySave({
    required String account,
    required String secret,
  }) async {
    passkeySaves.add(
      RecordedSave(
        entry: VaultEntry.accountKey,
        account: account,
        secret: secret,
        label: '',
      ),
    );
    if (hang) return Completer<PasskeyWrite>().future;
    return passkeyResult;
  }

  Future<bool> passkeyProbe(VaultEntry entry) async =>
      entry == VaultEntry.accountKey && passkeyTakes;

  Future<String?> passkeyRead() async => passkeySecret;

  Future<bool> download({
    required String filename,
    required String contents,
  }) async {
    filenames.add(filename);
    downloads.add(contents);
    // This tier cannot reach the download branch at all (`vaultSupported()` is
    // true here, and the screen asks that first), so the answer only has to be
    // unambiguous: secret_store_guard_test.dart is where the arms themselves are
    // pinned.
    return true;
  }
}

Future<AppLocalizations> _en() =>
    AppLocalizations.delegate.load(const Locale('en'));

/// Swaps in [vault] for the length of one test and puts the platform's own back.
///
/// The restore is the point: `SecretVaultActions.current` is a static, and a test
/// that left a fake behind would make every later test in the same process believe
/// it had a keyring that answered whatever its neighbour wanted.
void useVault(FakeVault vault) {
  final SecretVaultActions real = SecretVaultActions.current;
  SecretVaultActions.current = SecretVaultActions(
    save: vault.save,
    download: vault.download,
    passkeyProbe: vault.passkeyProbe,
    passkeySave: vault.passkeySave,
    passkeyRead: vault.passkeyRead,
  );
  addTearDown(() => SecretVaultActions.current = real);
}

/// Records everything the screen puts on the clipboard.
///
/// A mock handler rather than a read-back, because on the desktop test host the
/// clipboard is a platform channel with no implementation; what this pins is that
/// the screen *asked*, which is the half the sentence on screen claims.
void watchClipboard(WidgetTester tester, FakeVault sink) {
  tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
    SystemChannels.platform,
    (MethodCall call) async {
      if (call.method == 'Clipboard.setData') {
        final Object? args = call.arguments;
        sink.clipboard.add('${(args is Map ? args['text'] : args) ?? ''}');
      }
      return null;
    },
  );
  addTearDown(
    () => tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform,
      null,
    ),
  );
}

/// The recovery screen, with the engine answers a local identity gives.
Future<List<EngineRequest>> pumpRecovery(
  WidgetTester tester, {
  VoidCallback? onDone,
  Map<String, Map<String, Object?>>? export,
  Map<String, Map<String, Object?>>? reveal,
}) async {
  final List<EngineRequest> sent = <EngineRequest>[];
  await pumpLocalizedApp(
    tester,
    RecoveryPhraseScreen(onDone: onDone),
    responses: <String, Map<String, Object?>>{
      'identity.reveal': <String, Object?>{'mnemonic': _phrase},
      'identity.whoami': <String, Object?>{'pubkey': _pubkey},
      ...?export,
      ...?reveal,
    },
    onSend: sent.add,
    appTheme: true,
  );
  await tester.pumpAndSettle();
  return sent;
}

Future<void> _revealAndTap(WidgetTester tester, Finder target) async {
  await tester.ensureVisible(target);
  await tester.pump();
  await tester.tap(target);
  await tester.pumpAndSettle();
}

Future<void> _type(WidgetTester tester, Finder field, String text) async {
  await tester.ensureVisible(field);
  await tester.pump();
  await tester.enterText(field, text);
  await tester.pump();
}

Finder _field(String label) =>
    find.ancestor(of: find.text(label), matching: find.byType(TextFormField));

/// The button carrying [label]. `bySubtype`, because the app's buttons are
/// `OutlinedButton`s and `find.byType` matches the exact class only.
Finder _buttonFinder(String label) => find
    .ancestor(
      of: find.text(label),
      matching: find.bySubtype<ButtonStyleButton>(),
    )
    .first;

void main() {
  late AppLocalizations l10n;

  setUp(() async {
    l10n = await _en();
  });

  testWidgets(
    'the key action is exactly one button, wearing this tier\'s verb',
    (WidgetTester tester) async {
      final FakeVault vault = FakeVault();
      useVault(vault);
      await pumpRecovery(tester);

      final String expected = vaultSupported()
          ? l10n.recoverySaveKeyAction
          : vaultBackupDownloadable()
          ? l10n.recoveryDownloadKeyAction
          : l10n.recoveryCopyKeyAction;
      expect(find.text(expected), findsOneWidget);

      // The other verbs are absent, not merely unchosen: a screen offering
      // "download" on a desktop that writes no file, or "save to vault" on a
      // browser that has none, is the copy-lying-about-behaviour case. The
      // passkey verb belongs to the same rule — on this desktop build the
      // probe answers false, so it must not wear the button.
      for (final String other in <String>[
        l10n.recoverySaveKeyAction,
        l10n.recoveryDownloadKeyAction,
        l10n.recoveryCopyKeyAction,
        l10n.recoveryPasskeySaveAction,
      ]) {
        if (other != expected) {
          expect(
            find.text(other),
            findsNothing,
            reason: '$other next to $expected',
          );
        }
      }

      // The passphrase button belongs to the vault alone. A plaintext startup
      // passphrase in a downloads folder is the one artifact here that must not
      // exist, so the tier without a keyring does not get the button at all.
      expect(
        find.text(l10n.recoverySavePassphraseAction),
        vaultSupported() ? findsOneWidget : findsNothing,
      );

      // Paper is still first, and still above everything that arrived later.
      expect(
        tester.getTopLeft(find.text(l10n.recoveryPaperHeading)).dy,
        lessThan(tester.getTopLeft(find.text(l10n.recoveryKeepHeading)).dy),
      );
    },
  );

  testWidgets(
    'the backup prompt names the one confusion nobody can undo afterwards',
    (WidgetTester tester) async {
      final FakeVault vault = FakeVault();
      useVault(vault);
      await pumpRecovery(tester);
      await _revealAndTap(tester, find.text(l10n.recoverySaveKeyAction));

      expect(find.text(l10n.recoveryKeyPromptTitle), findsOneWidget);
      // The sentence ADR 0040 requires: the backup password and the sealing
      // passphrase fail differently, and "use the same one" quietly stops working
      // the day the passphrase is rotated.
      expect(
        find.textContaining(
          'Do not use the passphrase you type to open this app',
        ),
        findsOneWidget,
      );
      expect(find.text(l10n.recoveryPromptRepeatField), findsOneWidget);

      // Both fields obscure, with no autofill and no suggestions: this dialog can be
      // open in a browser, where the words would otherwise be readable over a
      // shoulder - and a field tagged as a page password is a field the browser
      // offers to file, which is not this app's decision to make for anyone.
      expect(
        tester.widgetList<TextField>(find.byType(TextField)),
        hasLength(2),
      );
      for (final TextField field in tester.widgetList<TextField>(
        find.byType(TextField),
      )) {
        expect(field.obscureText, isTrue);
        expect(field.enableSuggestions, isFalse);
        expect(field.autocorrect, isFalse);
      }
    },
  );

  testWidgets('a mistyped repeat is caught before anything is sent', (
    WidgetTester tester,
  ) async {
    final FakeVault vault = FakeVault();
    useVault(vault);
    final List<EngineRequest> sent = await pumpRecovery(tester);
    await _revealAndTap(tester, find.text(l10n.recoverySaveKeyAction));

    await _type(tester, _field(l10n.recoveryKeyPasswordField), _backupPassword);
    await _type(tester, _field(l10n.recoveryPromptRepeatField), 'typeda');
    await _revealAndTap(tester, find.text(l10n.recoveryPromptAction));

    expect(find.text(l10n.accountGateErrorPassphrasesDiffer), findsOneWidget);
    // Nothing left the screen: no export asked for, nothing filed, no dialog
    // dismissed to look like a success.
    expect(vault.saves, isEmpty);
    expect(
      sent.map((EngineRequest r) => r.operation),
      isNot(contains('exportEncrypted')),
    );
    expect(find.text(l10n.recoveryKeyPromptTitle), findsOneWidget);
  });

  testWidgets(
    'the backup password is held to the same floor as the passphrase',
    (WidgetTester tester) async {
      final FakeVault vault = FakeVault();
      useVault(vault);
      final List<EngineRequest> sent = await pumpRecovery(tester);
      await _revealAndTap(tester, find.text(l10n.recoverySaveKeyAction));

      final String short = 'a' * (kMinPassphraseLength - 1);
      await _type(tester, _field(l10n.recoveryKeyPasswordField), short);
      await _type(tester, _field(l10n.recoveryPromptRepeatField), short);
      await _revealAndTap(tester, find.text(l10n.recoveryPromptAction));

      expect(
        find.text(l10n.accountGateErrorWeakPassphrase(kMinPassphraseLength)),
        findsOneWidget,
      );
      expect(vault.saves, isEmpty);
      expect(
        sent.map((EngineRequest r) => r.operation),
        isNot(contains('exportEncrypted')),
      );
    },
  );

  testWidgets(
    'a vault that keeps it is told that way, with the ciphertext and this account',
    (WidgetTester tester) async {
      final FakeVault vault = FakeVault();
      useVault(vault);
      watchClipboard(tester, vault);
      final List<EngineRequest> sent = await pumpRecovery(
        tester,
        export: <String, Map<String, Object?>>{
          'identity.exportEncrypted': <String, Object?>{'ncryptsec': _blob},
        },
      );

      await _revealAndTap(tester, find.text(l10n.recoverySaveKeyAction));
      await _type(
        tester,
        _field(l10n.recoveryKeyPasswordField),
        _backupPassword,
      );
      await _type(
        tester,
        _field(l10n.recoveryPromptRepeatField),
        _backupPassword,
      );
      await _revealAndTap(tester, find.text(l10n.recoveryPromptAction));

      expect(find.text(l10n.recoveryVaultKept), findsOneWidget);
      expect(vault.saves, hasLength(1));
      final RecordedSave save = vault.saves.single;
      expect(save.entry, VaultEntry.accountKey);
      // The artifact is the encrypted key, never the phrase: the phrase is what the
      // vault is a convenience around, not what this button was ever for.
      expect(save.secret, _blob);
      expect(save.secret, isNot(contains(_phrase)));
      // Filed under this account, as a full npub rather than the truncated display
      // form two accounts could collide on.
      expect(save.account, encodeNpub(_pubkey));
      expect(save.account, startsWith('npub1'));
      expect(save.label, isNotEmpty);
      expect(save.label, isNot(save.secret));

      // The password travelled as the request's own field, and nowhere else.
      final EngineRequest export = sent.firstWhere(
        (EngineRequest r) => r.operation == 'exportEncrypted',
      );
      expect(export.payload['password'], _backupPassword);
      expect(export.payload.keys, <String>['password']);
      // A kept write is a kept write: no apology caption beneath it.
      expect(find.text(l10n.recoveryVaultUnavailable), findsNothing);
      expect(vault.clipboard, isEmpty);
    },
  );

  testWidgets('a vault that refuses says so, and hands over the key as it does', (
    WidgetTester tester,
  ) async {
    final FakeVault vault = FakeVault(result: VaultWrite.refused);
    useVault(vault);
    watchClipboard(tester, vault);
    await pumpRecovery(
      tester,
      export: <String, Map<String, Object?>>{
        'identity.exportEncrypted': <String, Object?>{'ncryptsec': _blob},
      },
    );

    await _revealAndTap(tester, find.text(l10n.recoverySaveKeyAction));
    await _type(tester, _field(l10n.recoveryKeyPasswordField), _backupPassword);
    await _type(
      tester,
      _field(l10n.recoveryPromptRepeatField),
      _backupPassword,
    );
    await _revealAndTap(tester, find.text(l10n.recoveryPromptAction));

    // Both halves, or neither is actionable: the refusal alone leaves the reader
    // with a ciphertext they have already lost.
    expect(find.text(l10n.recoveryVaultRefused), findsOneWidget);
    expect(find.text(l10n.recoveryKeyCopied), findsOneWidget);
    expect(find.text(l10n.recoveryVaultKept), findsNothing);
    expect(find.text(l10n.recoveryVaultUnavailable), findsOneWidget);
    // What went to the clipboard is the encrypted key - not the phrase, and not the
    // password that opens it, which is the pairing the screen exists to prevent.
    expect(vault.clipboard, <String>[_blob]);
  });

  testWidgets('an unconfirmed write is not reported as a kept one', (
    WidgetTester tester,
  ) async {
    final FakeVault vault = FakeVault(result: VaultWrite.unconfirmed);
    useVault(vault);
    watchClipboard(tester, vault);
    await pumpRecovery(
      tester,
      export: <String, Map<String, Object?>>{
        'identity.exportEncrypted': <String, Object?>{'ncryptsec': _blob},
      },
    );

    await _revealAndTap(tester, find.text(l10n.recoverySaveKeyAction));
    await _type(tester, _field(l10n.recoveryKeyPasswordField), _backupPassword);
    await _type(
      tester,
      _field(l10n.recoveryPromptRepeatField),
      _backupPassword,
    );
    await _revealAndTap(tester, find.text(l10n.recoveryPromptAction));

    expect(find.text(l10n.recoveryVaultUnconfirmed), findsOneWidget);
    expect(find.text(l10n.recoveryVaultKept), findsNothing);
    expect(find.text(l10n.recoveryVaultRefused), findsNothing);
    // Unconfirmed is not "somewhere to keep it", so the screen does not go on to
    // offer the clipboard as if the vault had failed: the key is already there or it
    // is not, and a second copy out of the process is not this sentence's job.
    expect(vault.clipboard, isEmpty);
  });

  testWidgets('a refusal from the module never reaches the vault', (
    WidgetTester tester,
  ) async {
    final FakeVault vault = FakeVault();
    useVault(vault);
    watchClipboard(tester, vault);
    await pumpRecovery(
      tester,
      export: <String, Map<String, Object?>>{
        'identity.exportEncrypted': <String, Object?>{
          'reason': 'weak-passphrase',
        },
      },
    );

    await _revealAndTap(tester, find.text(l10n.recoverySaveKeyAction));
    await _type(tester, _field(l10n.recoveryKeyPasswordField), 'short');
    await _type(tester, _field(l10n.recoveryPromptRepeatField), 'short');
    await _revealAndTap(tester, find.text(l10n.recoveryPromptAction));

    // The same sentence the gate shows for the same reason, because it is one rule
    // the backend owns and not two the screens invented.
    expect(
      find.text(l10n.accountGateErrorWeakPassphrase(kMinPassphraseLength)),
      findsOneWidget,
    );
    expect(vault.saves, isEmpty);
    expect(vault.clipboard, isEmpty);
    expect(find.text(l10n.recoveryVaultKept), findsNothing);
  });

  testWidgets(
    'a response with neither key nor reason is a failure, not a silence',
    (WidgetTester tester) async {
      final FakeVault vault = FakeVault();
      useVault(vault);
      // A payload that answered, and answered with something other than the key: the
      // shape a future version of the op produces if the field is renamed. (An
      // *empty* payload never gets here — `EngineHelper.sendQuery` turns a
      // no-data result into a thrown Exception, and the screen shows that sentence
      // instead, which is the other honest branch and not this one.)
      await pumpRecovery(
        tester,
        export: <String, Map<String, Object?>>{
          'identity.exportEncrypted': <String, Object?>{'exported': true},
        },
      );

      await _revealAndTap(tester, find.text(l10n.recoverySaveKeyAction));
      await _type(
        tester,
        _field(l10n.recoveryKeyPasswordField),
        _backupPassword,
      );
      await _type(
        tester,
        _field(l10n.recoveryPromptRepeatField),
        _backupPassword,
      );
      await _revealAndTap(tester, find.text(l10n.recoveryPromptAction));

      expect(find.text(l10n.recoveryKeyFailed), findsOneWidget);
      expect(vault.saves, isEmpty);
    },
  );

  testWidgets('a keyring that throws is reported, not swallowed', (
    WidgetTester tester,
  ) async {
    final FakeVault vault = FakeVault(throws: true);
    useVault(vault);
    await pumpRecovery(
      tester,
      export: <String, Map<String, Object?>>{
        'identity.exportEncrypted': <String, Object?>{'ncryptsec': _blob},
      },
    );

    await _revealAndTap(tester, find.text(l10n.recoverySaveKeyAction));
    await _type(tester, _field(l10n.recoveryKeyPasswordField), _backupPassword);
    await _type(
      tester,
      _field(l10n.recoveryPromptRepeatField),
      _backupPassword,
    );
    await _revealAndTap(tester, find.text(l10n.recoveryPromptAction));

    // This button is the only way to file the artifact, so silence here would read
    // as success.
    expect(find.textContaining('the session bus refused'), findsOneWidget);
    expect(find.text(l10n.recoveryVaultKept), findsNothing);
  });

  testWidgets('the startup passphrase goes to the vault and to no engine call', (
    WidgetTester tester,
  ) async {
    const String startup = 'the passphrase I type';
    final FakeVault vault = FakeVault();
    useVault(vault);
    watchClipboard(tester, vault);
    final List<EngineRequest> sent = await pumpRecovery(tester);

    await _revealAndTap(tester, find.text(l10n.recoverySavePassphraseAction));
    expect(find.text(l10n.recoveryPassphrasePromptTitle), findsOneWidget);
    // The honest half of this dialog: filing the passphrase is a convenience on
    // this device and not a backup of the account, and a reader who believes
    // otherwise has no backup at all.
    expect(
      find.textContaining('it is not a backup of your account'),
      findsOneWidget,
    );

    await _type(tester, _field(l10n.recoveryPassphraseField), startup);
    await _type(tester, _field(l10n.recoveryPromptRepeatField), startup);
    await _revealAndTap(tester, find.text(l10n.recoveryPromptAction));

    expect(find.text(l10n.recoveryVaultKept), findsOneWidget);
    expect(vault.saves, hasLength(1));
    expect(vault.saves.single.entry, VaultEntry.devicePassphrase);
    expect(vault.saves.single.secret, startup);
    expect(vault.saves.single.account, encodeNpub(_pubkey));
    // No export was asked for on the way, and the typed passphrase never rode a
    // request payload - the one op that carries a secret is the backup password.
    expect(
      sent.map((EngineRequest r) => r.operation),
      isNot(contains('exportEncrypted')),
    );
    for (final EngineRequest r in sent) {
      expect(
        r.payload.values.contains(startup),
        isFalse,
        reason: '${r.module}.${r.operation} carried the passphrase',
      );
    }
    expect(vault.clipboard, isEmpty);
  });

  testWidgets('a save in flight disables the buttons that started it', (
    WidgetTester tester,
  ) async {
    final FakeVault vault = FakeVault(hang: true);
    useVault(vault);
    await pumpRecovery(
      tester,
      export: <String, Map<String, Object?>>{
        'identity.exportEncrypted': <String, Object?>{'ncryptsec': _blob},
      },
    );

    await _revealAndTap(tester, find.text(l10n.recoverySaveKeyAction));
    await _type(tester, _field(l10n.recoveryKeyPasswordField), _backupPassword);
    await _type(
      tester,
      _field(l10n.recoveryPromptRepeatField),
      _backupPassword,
    );
    await _revealAndTap(tester, find.text(l10n.recoveryPromptAction));

    // The second export of the same key is the one a double tap causes, and the
    // second ciphertext would be the one the reader believes.
    expect(
      tester
          .widget<ButtonStyleButton>(_buttonFinder(l10n.recoverySaveKeyAction))
          .onPressed,
      isNull,
    );
    expect(
      tester
          .widget<ButtonStyleButton>(
            _buttonFinder(l10n.recoverySavePassphraseAction),
          )
          .onPressed,
      isNull,
    );
    expect(vault.saves, hasLength(1));
  });

  testWidgets('keeping something is not the same as having been shown it', (
    WidgetTester tester,
  ) async {
    bool acknowledged = false;
    final FakeVault vault = FakeVault();
    useVault(vault);
    await pumpRecovery(
      tester,
      onDone: () => acknowledged = true,
      export: <String, Map<String, Object?>>{
        'identity.exportEncrypted': <String, Object?>{'ncryptsec': _blob},
      },
    );

    await _revealAndTap(tester, find.text(l10n.recoverySaveKeyAction));
    await _type(tester, _field(l10n.recoveryKeyPasswordField), _backupPassword);
    await _type(
      tester,
      _field(l10n.recoveryPromptRepeatField),
      _backupPassword,
    );
    await _revealAndTap(tester, find.text(l10n.recoveryPromptAction));

    // A vault entry is a good thing and still not an acknowledgement: the flag that
    // brought this screen up means the person saw the words and said they had them,
    // and nothing else is allowed to say it for them.
    expect(acknowledged, isFalse);
    expect(find.text(l10n.recoveryTitle), findsOneWidget);

    await _revealAndTap(tester, find.text(l10n.recoveryConfirm));
    expect(acknowledged, isTrue);
  });

  testWidgets('a whoami that never answers costs the label and nothing else', (
    WidgetTester tester,
  ) async {
    final FakeVault vault = FakeVault();
    useVault(vault);
    // No `identity.whoami` fixture: the mock answers an unknown op with an ack, so
    // the pubkey never arrives, which is the state a slow or extension-backed
    // device leaves the screen in.
    await pumpLocalizedApp(
      tester,
      const RecoveryPhraseScreen(),
      responses: <String, Map<String, Object?>>{
        'identity.reveal': <String, Object?>{'mnemonic': _phrase},
        'identity.exportEncrypted': <String, Object?>{'ncryptsec': _blob},
      },
      appTheme: true,
    );
    await tester.pumpAndSettle();

    await _revealAndTap(tester, find.text(l10n.recoverySaveKeyAction));
    await _type(tester, _field(l10n.recoveryKeyPasswordField), _backupPassword);
    await _type(
      tester,
      _field(l10n.recoveryPromptRepeatField),
      _backupPassword,
    );
    await _revealAndTap(tester, find.text(l10n.recoveryPromptAction));

    expect(find.text(l10n.recoveryVaultKept), findsOneWidget);
    // The screen could not name the account, so it named nothing rather than
    // inventing one - and the io tier files that under a literal no-npub-can-be
    // rather than dropping the attribute (secret_store_io.dart).
    expect(vault.saves.single.account, isEmpty);
    expect(vault.saves.single.secret, _blob);
  });

  testWidgets(
    'a passkey-taking browser offers the passkey row and files the key there',
    (WidgetTester tester) async {
      final FakeVault vault = FakeVault(
        passkeyTakes: true,
        passkeyResult: PasskeyWrite.kept,
      );
      useVault(vault);
      watchClipboard(tester, vault);
      await pumpRecovery(
        tester,
        export: <String, Map<String, Object?>>{
          'identity.exportEncrypted': <String, Object?>{'ncryptsec': _blob},
        },
      );

      // One button, wearing the verb of the arm that runs: the passkey's.
      // The keyring/download verbs are absent, not merely unchosen.
      expect(find.text(l10n.recoveryPasskeySaveAction), findsOneWidget);
      expect(find.text(l10n.recoverySaveKeyAction), findsNothing);

      await _revealAndTap(tester, find.text(l10n.recoveryPasskeySaveAction));
      await _type(tester, _field(l10n.recoveryKeyPasswordField), _backupPassword);
      await _type(tester, _field(l10n.recoveryPromptRepeatField), _backupPassword);
      await _revealAndTap(tester, find.text(l10n.recoveryPromptAction));

      // The passkey vault got the ciphertext, under this account - and the
      // OS-keyring vault did not get a second copy of it: one save, one place,
      // or the two stores hold two backups that drift apart the first time a
      // passphrase changes.
      expect(vault.passkeySaves, hasLength(1));
      expect(vault.passkeySaves.single.secret, _blob);
      expect(vault.passkeySaves.single.secret, isNot(contains(_phrase)));
      expect(vault.passkeySaves.single.account, encodeNpub(_pubkey));
      expect(vault.saves, isEmpty);
      expect(find.text(l10n.recoveryPasskeyKept), findsOneWidget);
      // A kept write is a kept write: nothing copied over it.
      expect(vault.clipboard, isEmpty);
    },
  );

  testWidgets(
    'a dismissed passkey prompt is reported and files nothing anywhere',
    (WidgetTester tester) async {
      final FakeVault vault = FakeVault(passkeyTakes: true, passkeyResult: PasskeyWrite.refused);
      useVault(vault);
      watchClipboard(tester, vault);
      await pumpRecovery(
        tester,
        export: <String, Map<String, Object?>>{
          'identity.exportEncrypted': <String, Object?>{'ncryptsec': _blob},
        },
      );

      await _revealAndTap(tester, find.text(l10n.recoveryPasskeySaveAction));
      await _type(tester, _field(l10n.recoveryKeyPasswordField), _backupPassword);
      await _type(tester, _field(l10n.recoveryPromptRepeatField), _backupPassword);
      await _revealAndTap(tester, find.text(l10n.recoveryPromptAction));

      // The refusal sentence, not a save one.
      expect(find.text(l10n.recoveryPasskeyRefused), findsOneWidget);
      expect(find.text(l10n.recoveryVaultKept), findsNothing);
      // And the silence rule, in its strongest form: a dismissed prompt is not
      // consent to file the key somewhere quieter. No keyring write, no
      // download, no clipboard - the buttons stay and the reader chooses.
      expect(vault.saves, isEmpty);
      expect(vault.downloads, isEmpty);
      expect(vault.clipboard, isEmpty);
    },
  );

  testWidgets(
    'a passkey-less browser never shows the row and keeps the old paths',
    (WidgetTester tester) async {
      final FakeVault vault = FakeVault();
      useVault(vault);
      await pumpRecovery(tester);

      expect(find.text(l10n.recoveryPasskeySaveAction), findsNothing);
      // The tier's own verb is still exactly one button.
      expect(find.text(l10n.recoverySaveKeyAction), findsOneWidget);
    },
  );

  testWidgets(
    'a passkey that turned unavailable mid-save falls through to the keyring',
    (WidgetTester tester) async {
      final FakeVault vault = FakeVault(passkeyTakes: true);
      useVault(vault);
      await pumpRecovery(
        tester,
        export: <String, Map<String, Object?>>{
          'identity.exportEncrypted': <String, Object?>{'ncryptsec': _blob},
        },
      );

      await _revealAndTap(tester, find.text(l10n.recoveryPasskeySaveAction));
      await _type(tester, _field(l10n.recoveryKeyPasswordField), _backupPassword);
      await _type(tester, _field(l10n.recoveryPromptRepeatField), _backupPassword);
      await _revealAndTap(tester, find.text(l10n.recoveryPromptAction));

      // Unavailable (the provider vanished between the probe and the tap)
      // falls through to the ordinary vault arm rather than leaving the
      // reader with nothing: the probe's yes was this session's evidence and
      // it stopped being true, so the tier's own answer takes over.
      expect(vault.passkeySaves, hasLength(1));
      expect(vault.saves, hasLength(1));
      expect(vault.saves.single.secret, _blob);
      expect(find.text(l10n.recoveryVaultKept), findsOneWidget);
    },
  );
}
