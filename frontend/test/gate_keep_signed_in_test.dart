// Auth-login ticket 02: the gate's ask beside a passphrase, and the sentence for
// the one way that ask can fail to be honoured (ADR 0044). The reader's complaint
// was "App logouts anyway on reload" - the Worker dies with the page, so every
// reload asked for the sealing passphrase again - and the answer is a browser that
// keeps the passphrase wrapped under a key it cannot export, offered as a box
// nobody has ticked yet.
//
// Pinned here: the box exists only where the tier could keep anything; it starts
// unticked, in every state; the tick is what the boot carries, and the extension's
// key never carries one (there is no passphrase of ours to keep); and a saved
// sign-in this browser could not open says so instead of silently demanding a
// passphrase the reader never typed.
//
// What is NOT verified here, and cannot be from a Dart test: WebCrypto itself.
// Wrapping, unwrapping, the non-extractable flag, the delete on log out and the
// re-wrap on a passphrase change all live in web/hyfae_bridge.js, which has no JS
// harness - `node --check` plus these seams is the standard for that file
// (multi-account 03 set it, ticket 03 kept it).
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/src/app/account_gate.dart';
import 'package:frontend/src/app/account_slots_provider.dart';
import 'package:frontend/src/app/keep_signed_in_provider.dart';
import 'package:frontend/src/app/nip07_provider.dart';
import 'package:frontend/src/core/contracts/account_reasons.dart';
// Exports AccountSlot, which is how the gate under test gets it too.
import 'package:frontend/src/core/ffi/account_store_seam.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
// ignore: depend_on_referenced_packages
import 'package:riverpod/misc.dart' show Override;

import 'localized_app_harness.dart';

Future<AppLocalizations> _en() =>
    AppLocalizations.delegate.load(const Locale('en'));

const String _workKey =
    'e8bcf3823669444d0b49ad45d65088635d9fd8500a75b5f20b59abefa56a144f';

const AccountSlot _work = AccountSlot(
  pubkey8: 'e8bcf382',
  pubkey: _workKey,
  mode: 'local',
  displayName: 'Work',
);

void main() {
  late AppLocalizations l10n;

  setUp(() async {
    l10n = await _en();
  });

  // The seam's note, modelled as a one-shot and installed for every pump rather
  // than per test: the glue answers once per page load and forgets, and a stub
  // that answered on every gate would let a sentence about one load follow the
  // reader around the session - which is exactly the failure the "spent once"
  // test below is there to catch, so the stub must not be the thing that hides
  // it. Assigned over the seam's variable for the reason `holdSession` gives in
  // `identity_mode_seam.dart`: the call site is the thing a test has to see.
  late bool Function() realNote;
  late bool pendingNote;
  setUp(() {
    realNote = takeResumeNote;
    pendingNote = false;
    takeResumeNote = () {
      final bool answer = pendingNote;
      pendingNote = false;
      return answer;
    };
  });
  tearDown(() => takeResumeNote = realNote);

  /// The gate on a browser that either can or cannot keep a passphrase, with the
  /// listing pinned so a picker can be stood up without a store.
  Future<List<BootRequest>> pumpGate(
    WidgetTester tester,
    String reason, {
    required bool canKeep,
    List<AccountSlot> slots = const <AccountSlot>[],
    String tag = 'gate',
  }) async {
    final List<BootRequest> booted = <BootRequest>[];
    await pumpLocalizedApp(
      tester,
      AccountGate(
        key: ValueKey<String>(tag),
        failure: EngineInitException(
          stage: 'identity',
          reason: reason,
          message: 'engine prose for a bug report',
        ),
        onBoot: (BootRequest account) async {
          booted.add(account);
          return true;
        },
      ),
      appTheme: true,
      overrides: <Override>[
        accountSlotsProvider.overrideWith(
          (Ref ref) => Future<List<AccountSlot>>.value(slots),
        ),
        // Never a provider on its own: where the row is offered, so is the
        // extension, and a test that wanted one and got the other would still
        // find a way in.
        nip07AvailableProvider.overrideWith(
          (Ref ref) => Future<bool>.value(true),
        ),
        keepSignedInProvider.overrideWithValue(canKeep),
      ],
    );
    await tester.pump();
    await tester.pump();
    await tester.pump();
    return booted;
  }

  /// Scrolls to [text] and taps it, then settles the boot (the create form's
  /// lower half sits below the 800x600 test fold).
  Future<void> tapText(WidgetTester tester, String text) async {
    await tester.ensureVisible(find.text(text));
    await tester.pump();
    await tester.tap(find.text(text));
    await tester.pump();
    await tester.pump();
  }

  Future<void> tick(WidgetTester tester) async {
    await tester.ensureVisible(find.byType(CheckboxListTile));
    await tester.pump();
    await tester.tap(find.byType(Checkbox));
    await tester.pump();
  }

  testWidgets('a browser that can keep a passphrase is asked, unticked', (
    WidgetTester tester,
  ) async {
    await pumpGate(tester, AccountReasons.noAccount, canKeep: true);

    expect(find.text(l10n.accountGateKeepSignedIn), findsOneWidget);
    // The cost in the same breath, not a tooltip: ADR 0044 refuses to call this
    // security, and a label that only promised convenience would imply it.
    expect(find.text(l10n.accountGateKeepSignedInNote), findsOneWidget);
    // ADR 0040's rule, in the one form that can be asserted: nothing here is
    // ticked on the reader's behalf, on any state or any load.
    expect(
      tester.widget<CheckboxListTile>(find.byType(CheckboxListTile)).value,
      isFalse,
    );
  });

  testWidgets('a tier that cannot keep anything is not asked', (
    WidgetTester tester,
  ) async {
    await pumpGate(tester, AccountReasons.noAccount, canKeep: false);

    // Absent rather than greyed out: on the native tiers the key already lives
    // wherever its owner's machine does, so a box there asks for a change no
    // tier can make.
    expect(find.byType(CheckboxListTile), findsNothing);
    expect(find.text(l10n.accountGateKeepSignedIn), findsNothing);
  });

  testWidgets('the tick is what the create boot carries', (
    WidgetTester tester,
  ) async {
    final List<BootRequest> booted = await pumpGate(
      tester,
      AccountReasons.noAccount,
      canKeep: true,
    );

    await tick(tester);
    await tester.enterText(
      find.byType(TextFormField).first,
      'long-enough-phrase',
    );
    await tester.enterText(
      find.byType(TextFormField).last,
      'long-enough-phrase',
    );
    await tapText(tester, l10n.accountGateActionCreate);

    expect(booted, hasLength(1));
    expect(booted.single.keepSignedIn, isTrue);
    // Still a passphrase boot: the ask rides along with the secret it keeps, it
    // does not replace it.
    expect(booted.single.passphrase, 'long-enough-phrase');
    expect(booted.single.createAccount, isTrue);
  });

  testWidgets('left alone, the boot says nothing was agreed', (
    WidgetTester tester,
  ) async {
    final List<BootRequest> booted = await pumpGate(
      tester,
      AccountReasons.noAccount,
      canKeep: true,
    );

    await tester.enterText(
      find.byType(TextFormField).first,
      'long-enough-phrase',
    );
    await tester.enterText(
      find.byType(TextFormField).last,
      'long-enough-phrase',
    );
    await tapText(tester, l10n.accountGateActionCreate);

    // false, not absent: a boot that could not say whether it was asked would
    // be a boot the glue had to guess about, and guessing is how a consent like
    // this ends up honoured by default.
    expect(booted.single.keepSignedIn, isFalse);
  });

  testWidgets('an unlock carries it too, not only a create', (
    WidgetTester tester,
  ) async {
    final List<BootRequest> booted = await pumpGate(
      tester,
      AccountReasons.locked,
      canKeep: true,
      slots: <AccountSlot>[_work],
    );

    await tapText(tester, 'Work');
    await tick(tester);
    await tester.enterText(
      find.byType(TextFormField).first,
      'typed-passphrase',
    );
    await tapText(tester, l10n.accountGateActionUnlock);

    // The everyday path, which is the one the owner's complaint was about: the
    // reload after an unlock that was asked to be remembered asks for nothing.
    expect(booted.last.keepSignedIn, isTrue);
    expect(booted.last.accountPubkey, _workKey);
  });

  testWidgets('the extension ask never carries a passphrase to keep', (
    WidgetTester tester,
  ) async {
    // On the create form rather than the picker, because that is where both
    // offers are on screen at once: the box under the passphrase and the fourth
    // way in under the button, one tap apart. The picker's list asks for no
    // passphrase at all, so it offers no box either.
    final List<BootRequest> booted = await pumpGate(
      tester,
      AccountReasons.noAccount,
      canKeep: true,
    );

    await tick(tester);
    await tapText(tester, l10n.accountGateActionSignWithExtension);

    // Ticked or not, the extension's boot carries nothing: that key was never
    // this browser's to hold, so there is no passphrase for it to wrap (the
    // ticket-03 boundary ADR 0044 keeps).
    expect(booted, hasLength(1));
    expect(booted.single.extensionAccount, isTrue);
    expect(booted.single.keepSignedIn, isFalse);
    expect(booted.single.passphrase, isEmpty);
  });

  testWidgets('a saved sign-in that could not be opened names itself', (
    WidgetTester tester,
  ) async {
    pendingNote = true;
    await pumpGate(
      tester,
      AccountReasons.locked,
      canKeep: true,
      slots: <AccountSlot>[_work],
    );

    // The sentence, over the screen the reader lands on. Silent is the failure
    // mode this exists to prevent: a passphrase demanded of somebody who never
    // typed one reads as an account that is gone, when what stopped working is
    // this browser's memory of the passphrase.
    expect(find.text(l10n.accountGateErrorResumeFailed), findsOneWidget);
    // The state underneath is untouched: the account is still listed, still
    // sealed, still openable by the passphrase they are about to type.
    expect(find.text(l10n.accountGatePickerTitle), findsOneWidget);
    expect(find.text('Work'), findsOneWidget);
  });

  testWidgets('the note is spent once, so a later gate does not repeat it', (
    WidgetTester tester,
  ) async {
    pendingNote = true;
    await pumpGate(
      tester,
      AccountReasons.locked,
      canKeep: true,
      slots: <AccountSlot>[_work],
    );
    expect(find.text(l10n.accountGateErrorResumeFailed), findsOneWidget);

    // A second gate in the same page load, with the seam left as it was: the
    // answer was spent above, which is what one-shot means. The case that
    // matters is a log out - a gate reached that way revoked the saved sign-ins
    // on purpose, and repeating the sentence there would report a fault where
    // the reader chose the outcome.
    await pumpGate(
      tester,
      AccountReasons.locked,
      canKeep: true,
      slots: <AccountSlot>[_work],
      tag: 'gate2',
    );
    expect(find.text(l10n.accountGateErrorResumeFailed), findsNothing);
    expect(find.text(l10n.accountGatePickerTitle), findsOneWidget);
  });

  testWidgets('a mistake the reader can fix outranks the note', (
    WidgetTester tester,
  ) async {
    pendingNote = true;
    await pumpGate(tester, AccountReasons.noAccount, canKeep: true);
    expect(find.text(l10n.accountGateErrorResumeFailed), findsOneWidget);

    await tester.enterText(find.byType(TextFormField).first, 'short');
    await tapText(tester, l10n.accountGateActionCreate);

    expect(
      find.text(l10n.accountGateErrorWeakPassphrase(kMinPassphraseLength)),
      findsOneWidget,
    );
    expect(find.text(l10n.accountGateErrorResumeFailed), findsNothing);
  });
}
