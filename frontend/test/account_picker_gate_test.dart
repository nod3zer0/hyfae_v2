// Multi-account ticket 04: the gate's account picker. When the device lists
// at least one account, the locked gate opens on the list rather than on a
// bare passphrase form; tapping a slot narrows to that slot's form (or boots
// an extension marker outright); the add row reveals the unchanged entry
// forms; and a refused boot never moves the reader away from the field they
// are standing in.
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/shared/utils/npub.dart';
import 'package:frontend/src/app/account_gate.dart';
import 'package:frontend/src/app/account_slots_provider.dart';
import 'package:frontend/src/core/contracts/account_reasons.dart';
import 'package:frontend/src/core/ffi/account_store_seam.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
// ignore: depend_on_referenced_packages
import 'package:riverpod/misc.dart' show Override;

import 'localized_app_harness.dart';

Future<AppLocalizations> _en() =>
    AppLocalizations.delegate.load(const Locale('en'));

const String _longEnough = 'correct horse battery staple';

/// Full hex pubkeys: the selector the rows carry. Values from the fixtures in
/// backend/cmd/hyfae_ffi/account_test.go's vocabulary, extended with a twin
/// that shares no slot key.
const String _workKey =
    'e8bcf3823669444d0b49ad45d65088635d9fd8500a75b5f20b59abefa56a144f';
const String _anonKey =
    'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';

const AccountSlot _work = AccountSlot(
  pubkey8: 'e8bcf382',
  pubkey: _workKey,
  mode: 'local',
  displayName: 'Work',
);

const AccountSlot _anonymous = AccountSlot(
  pubkey8: 'bbbbbbbb',
  pubkey: _anonKey,
  mode: 'local',
);

const AccountSlot _extension = AccountSlot(
  pubkey8: 'e8bcf382',
  pubkey: _workKey,
  mode: 'extension',
  displayName: 'Extension me',
);

void main() {
  late AppLocalizations l10n;
  late Future<void> Function(String pubkey) realDeleteAccountSlot;

  setUp(() async {
    l10n = await _en();
    realDeleteAccountSlot = deleteAccountSlot;
  });

  tearDown(() {
    deleteAccountSlot = realDeleteAccountSlot;
  });

  /// [pumpGate]'s picker twin: the gate, plus a slot listing the provider
  /// answers with instead of the native seam's (unreadable in tests, by
  /// design). [listed] is read through a closure so a test can shrink the
  /// device mid-scene and let a `no-such-account` re-listing see the change.
  List<AccountSlot> listed = const <AccountSlot>[];

  Future<List<BootRequest>> pumpGate(
    WidgetTester tester,
    String reason, {
    List<AccountSlot> slots = const <AccountSlot>[],
    bool busy = false,
  }) async {
    listed = slots;
    final List<BootRequest> booted = <BootRequest>[];
    await pumpLocalizedApp(
      tester,
      AccountGate(
        failure: EngineInitException(
          stage: 'identity',
          reason: reason,
          message: 'engine prose for a bug report',
        ),
        // Answers "an account opened" since auth-login ticket 03 made that the
        // boot's return value: these tests read the request the gate built, and
        // a stub reporting a refusal would paint a refusal sentence none of
        // them is about. `_askExtension` is the only reader of the answer, and
        // gate_extension_test.dart is where a refused boot is modelled.
        onBoot: (BootRequest account) async {
          booted.add(account);
          return true;
        },
        busy: busy,
      ),
      appTheme: true,
      overrides: <Override>[
        accountSlotsProvider.overrideWith(
          (Ref ref) => Future<List<AccountSlot>>.value(listed),
        ),
      ],
    );
    // Two bounded pumps: one to settle the listing future, one to build the
    // state the listing picked (mirrors pumpGate's own comment).
    await tester.pump();
    await tester.pump();
    return booted;
  }

  testWidgets('several accounts open on the list, not on a bare form', (
    WidgetTester tester,
  ) async {
    await pumpGate(
      tester,
      AccountReasons.chooseAccount,
      slots: const <AccountSlot>[_work, _anonymous],
    );

    expect(find.text(l10n.accountGatePickerTitle), findsOneWidget);
    expect(find.text(l10n.accountGatePickerBody), findsOneWidget);
    // One row per record: the cached name where one was published, the
    // truncated npub where nothing was - and never a letter carved out of a
    // key pretending to be a name.
    expect(find.text('Work'), findsOneWidget);
    expect(find.text(shortPubkey(_anonKey)), findsOneWidget);
    // The list is the question; there is nothing to fill in.
    expect(find.byType(TextFormField), findsNothing);
    // Adding is a row, not a state of the device.
    expect(find.text(l10n.accountGateAddAccount), findsOneWidget);
  });

  testWidgets('a named account narrows to its passphrase and boots its slot', (
    WidgetTester tester,
  ) async {
    final List<BootRequest> booted = await pumpGate(
      tester,
      AccountReasons.chooseAccount,
      slots: const <AccountSlot>[_work, _anonymous],
    );

    await tester.tap(find.text('Work'));
    await tester.pump();

    // The narrowed form: unlock copy, one field, the account named beside it,
    // and a way back to the list.
    expect(find.text(l10n.accountGateUnlockTitle), findsOneWidget);
    expect(find.byType(TextFormField), findsOneWidget);
    expect(find.text('Work'), findsOneWidget);
    expect(find.text(shortPubkey(_anonKey)), findsNothing);
    expect(find.text(l10n.accountGateBackToAccounts), findsOneWidget);

    await tester.enterText(find.byType(TextFormField).first, _longEnough);
    await tester.tap(
      find.widgetWithText(FilledButton, l10n.accountGateActionUnlock),
    );
    await tester.pump();

    expect(booted.single.passphrase, _longEnough);
    // The selector is the whole point of the tap: the passphrase opens the
    // account the reader named, never "whichever one is there".
    expect(booted.single.accountPubkey, _workKey);
    expect(booted.single.createAccount, isFalse);
  });

  testWidgets('a wrong passphrase keeps the reader at the same account', (
    WidgetTester tester,
  ) async {
    await pumpGate(
      tester,
      AccountReasons.chooseAccount,
      slots: const <AccountSlot>[_work, _anonymous],
    );
    await tester.tap(find.text('Work'));
    await tester.pump();
    await tester.enterText(find.byType(TextFormField).first, 'mistyped word');

    // The refusal answers the field the reader is standing in: the screen
    // does not bounce back to the list, and the text stays typed (the same
    // trust rule the bare unlock form has always kept).
    await pumpGate(
      tester,
      AccountReasons.wrongPassphrase,
      slots: const <AccountSlot>[_work, _anonymous],
    );
    await tester.pump();

    expect(find.text(l10n.accountGateErrorWrongPassphrase), findsOneWidget);
    expect(find.text('Work'), findsOneWidget);
    expect(find.text(l10n.accountGatePickerTitle), findsNothing);
    final TextEditingController kept = tester
        .widget<TextFormField>(find.byType(TextFormField).first)
        .controller!;
    expect(kept.text, 'mistyped word');
  });

  testWidgets(
    'a marker slot boots on the tap alone, custody sentence and all',
    (WidgetTester tester) async {
      final List<BootRequest> booted = await pumpGate(
        tester,
        AccountReasons.chooseAccount,
        slots: const <AccountSlot>[_anonymous, _extension],
      );

      // The row says what the list would otherwise claim by omission: this
      // device holds no key for this account.
      expect(find.text(l10n.accountGatePickerExtensionNote), findsOneWidget);

      await tester.tap(find.text('Extension me'));
      await tester.pump();

      // No form ever appeared: an extension key has no passphrase on this
      // device, so the tap IS the boot.
      expect(booted.single.accountPubkey, _workKey);
      expect(booted.single.passphrase, isEmpty);
      expect(find.byType(TextFormField), findsNothing);
    },
  );

  testWidgets('a name nothing answers to re-asks the list, freshly', (
    WidgetTester tester,
  ) async {
    await pumpGate(
      tester,
      AccountReasons.chooseAccount,
      slots: const <AccountSlot>[_work, _anonymous],
    );

    await tester.tap(find.text('Work'));
    await tester.pump();
    await tester.enterText(find.byType(TextFormField).first, _longEnough);
    await tester.tap(
      find.widgetWithText(FilledButton, l10n.accountGateActionUnlock),
    );
    await tester.pump();

    // The record went away between the tap and the boot (a second device, a
    // racing remove): the engine answers no-such-account, and the gate's
    // answer is to ask the list again - with the listing re-read, so the
    // phantom row is gone rather than re-tappable forever.
    await pumpGate(
      tester,
      AccountReasons.noSuchAccount,
      slots: const <AccountSlot>[_anonymous],
    );
    await tester.pump();

    expect(find.text(l10n.accountGatePickerTitle), findsOneWidget);
    expect(find.text('Work'), findsNothing);
    expect(find.text(shortPubkey(_anonKey)), findsOneWidget);
  });

  testWidgets('the add row reveals the create form, with a road back', (
    WidgetTester tester,
  ) async {
    final List<BootRequest> booted = await pumpGate(
      tester,
      AccountReasons.chooseAccount,
      slots: const <AccountSlot>[_work],
    );

    await tester.tap(find.text(l10n.accountGateAddAccount));
    await tester.pump();

    // The create form, but not the cold device's copy: this one adds.
    expect(find.text(l10n.accountGateCreateAnotherTitle), findsOneWidget);
    expect(find.text(l10n.accountGateCreateTitle), findsNothing);
    expect(find.text(l10n.accountGateActionHavePhrase), findsOneWidget);
    expect(find.text(l10n.accountGateBackToAccounts), findsOneWidget);

    await tester.enterText(find.byType(TextFormField).first, _longEnough);
    await tester.enterText(find.byType(TextFormField).last, _longEnough);
    await tester.tap(
      find.widgetWithText(FilledButton, l10n.accountGateActionCreate),
    );
    await tester.pump();

    // A device that already lists an account confirms before a create lands:
    // the session logs show an unconfirmed Enter minting a fresh account on a
    // twelve-account device (ui-crash-fixes ticket 08). The dialog is the
    // guard, and its cancel is the reader's way back.
    expect(find.text(l10n.accountGateCreateConfirmTitle), findsOneWidget);
    await tester.tap(find.widgetWithText(TextButton, l10n.commonCancel));
    await tester.pump();
    expect(booted, isEmpty);

    // The confirmed path boots the create as before.
    await tester.tap(
      find.widgetWithText(FilledButton, l10n.accountGateActionCreate),
    );
    await tester.pump();
    await tester.tap(
      find.widgetWithText(FilledButton, l10n.accountGateCreateConfirmAction),
    );
    await tester.pump();

    // A create names no account to open: the engine makes the slot, the
    // host learns the key from the boot that sealed it.
    expect(booted.single.createAccount, isTrue);
    expect(booted.single.accountPubkey, isEmpty);
  });

  testWidgets(
    'one account is still the list first - the picker decides the state',
    (WidgetTester tester) async {
      // `locked` with a listed account: the count, not the reason, picks
      // between form and list (ticket 04: "the locked gate opens on the
      // account list"). Zero slots keeps the pre-picker form verbatim, which
      // account_gate_test.dart pins through the no-listing seam.
      await pumpGate(
        tester,
        AccountReasons.locked,
        slots: const <AccountSlot>[_anonymous],
      );

      expect(find.text(l10n.accountGatePickerTitle), findsOneWidget);
      expect(find.byType(TextFormField), findsNothing);
    },
  );

  testWidgets('deleting a picker account confirms and removes only that row', (
    WidgetTester tester,
  ) async {
    final List<String> deleted = <String>[];
    deleteAccountSlot = (String pubkey) async {
      deleted.add(pubkey);
      listed = listed
          .where((AccountSlot slot) => slot.pubkey != pubkey)
          .toList(growable: false);
    };
    await pumpGate(
      tester,
      AccountReasons.chooseAccount,
      slots: const <AccountSlot>[_work, _anonymous],
    );

    final Finder delete = find.byTooltip(l10n.accountDeleteRow).first;
    await tester.tap(delete);
    await tester.pumpAndSettle();
    expect(find.text(l10n.accountDeleteConfirmTitle), findsOneWidget);
    expect(find.text(l10n.accountDeleteConfirmBody('Work')), findsOneWidget);
    expect(deleted, isEmpty);

    await tester.tap(find.text(l10n.commonCancel));
    await tester.pumpAndSettle();
    expect(deleted, isEmpty);

    await tester.tap(delete);
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, l10n.accountDeleteRow));
    await tester.pump();
    await tester.pump();
    await tester.pump();

    expect(deleted, <String>[_workKey]);
    expect(find.text('Work'), findsNothing);
    expect(find.text(shortPubkey(_anonKey)), findsOneWidget);
    expect(find.text(l10n.accountDeleteFailed), findsNothing);
  });

  testWidgets('a failed picker deletion keeps the account and says why', (
    WidgetTester tester,
  ) async {
    deleteAccountSlot = (String pubkey) async {
      throw StateError('storage is read-only');
    };
    await pumpGate(
      tester,
      AccountReasons.chooseAccount,
      slots: const <AccountSlot>[_work, _anonymous],
    );

    await tester.tap(find.byTooltip(l10n.accountDeleteRow).first);
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, l10n.accountDeleteRow));
    await tester.pumpAndSettle();

    expect(find.text(l10n.accountDeleteFailed), findsOneWidget);
    expect(find.text('Work'), findsOneWidget);
    expect(find.text(shortPubkey(_anonKey)), findsOneWidget);
  });
}
