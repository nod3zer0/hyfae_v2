// Auth-login ticket 03: the browser extension's key is a way onto an account,
// offered where accounts are chosen. The owner's report was that NIP-07 was
// framed as a second login over "the" account (a Settings switch plus a restart)
// when the key the extension holds IS an account - so the gate, which is the
// picker and the add path, has to offer it. Pinned here: the verb exists when
// the browser can honour it and does not exist when it cannot; a tap boots the
// extension's key with nothing typed; the same key is never offered twice on one
// screen; and a boot the extension never answers says so instead of leaving the
// reader standing in an unchanged form (the complaint this app already had about
// log out, which is ticket 01).
//
// What is NOT verified here, and cannot be from a Dart test: the handshake
// itself. `window.nostr` is the browser's, web/hyfae_bridge.js owns it, and this
// repo has no JS harness for that file - the standard for it is `node --check`
// plus these seams (multi-account ticket 03 set that, ticket 01 kept it).
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/src/app/account_gate.dart';
import 'package:frontend/src/app/account_slots_provider.dart';
import 'package:frontend/src/app/nip07_provider.dart';
import 'package:frontend/src/core/contracts/account_reasons.dart';
import 'package:frontend/src/core/ffi/account_slot.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
// ignore: depend_on_referenced_packages
import 'package:riverpod/misc.dart' show Override;

import 'localized_app_harness.dart';

Future<AppLocalizations> _en() =>
    AppLocalizations.delegate.load(const Locale('en'));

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

/// The record a successful extension boot writes: no envelope, because the key
/// was never this browser's to hold.
const AccountSlot _extensionSlot = AccountSlot(
  pubkey8: 'bbbbbbbb',
  pubkey: _anonKey,
  mode: 'extension',
  displayName: 'Extension me',
);

void main() {
  late AppLocalizations l10n;

  setUp(() async {
    l10n = await _en();
  });

  List<AccountSlot> listed = const <AccountSlot>[];

  /// The gate, on a browser that either can or cannot reach a NIP-07 provider,
  /// with the slot listing pinned rather than read from a store.
  ///
  /// [opens] is what a boot answers - true for the usual "an account opened",
  /// false for the one refusal the gate has to speak for itself, because a
  /// silent extension changes no state of the device and so names no reason.
  /// [tag] keys the widget so two pumps in one test do not share a State (the
  /// lesson `gate_language_choice_test.dart` paid for).
  Future<List<BootRequest>> pumpGate(
    WidgetTester tester,
    String reason, {
    required bool provider,
    List<AccountSlot> slots = const <AccountSlot>[],
    bool opens = true,
    String tag = 'gate',
  }) async {
    listed = slots;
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
          return opens;
        },
      ),
      appTheme: true,
      overrides: <Override>[
        accountSlotsProvider.overrideWith(
          (Ref ref) => Future<List<AccountSlot>>.value(listed),
        ),
        nip07AvailableProvider.overrideWith(
          (Ref ref) => Future<bool>.value(provider),
        ),
      ],
    );
    // Three bounded pumps: the listing's future, the provider's, then the state
    // they picked. Bounded rather than settled because a settled pump hangs on
    // any spinner this tree never resolves.
    await tester.pump();
    await tester.pump();
    await tester.pump();
    return booted;
  }

  /// Scrolls to [text] and taps it, then settles the boot.
  ///
  /// The scroll is not decoration: the create form is a title, a body, two
  /// passphrase fields, the primary action and then the ways in, which puts the
  /// last link below the fold of the 800x600 test window - and a tap that never
  /// reaches a widget is exactly the invisible no-op this ticket exists to
  /// close, so it must not be what a test silently measures.
  Future<void> tapText(WidgetTester tester, String text) async {
    await tester.ensureVisible(find.text(text));
    await tester.pump();
    await tester.tap(find.text(text));
    await tester.pump();
    await tester.pump();
  }

  testWidgets(
    'a browser with an extension is offered its key on the create form',
    (WidgetTester tester) async {
      final List<BootRequest> booted = await pumpGate(
        tester,
        AccountReasons.noAccount,
        provider: true,
      );

      // The form is still the create form: the fourth way in sits beside the
      // other three rather than replacing the screen a cold device opens on.
      expect(find.text(l10n.accountGateCreateTitle), findsOneWidget);
      expect(
        find.text(l10n.accountGateActionSignWithExtension),
        findsOneWidget,
      );

      await tapText(tester, l10n.accountGateActionSignWithExtension);

      // Nothing typed, no passphrase field paid for: the key is behind
      // window.nostr, so the boot carries the ask and nothing else.
      expect(booted, hasLength(1));
      expect(booted.single.extensionAccount, isTrue);
      expect(booted.single.passphrase, isEmpty);
      expect(booted.single.accountPubkey, isEmpty);
      expect(booted.single.createAccount, isFalse);
    },
  );

  testWidgets('with no extension in the browser, the offer is absent', (
    WidgetTester tester,
  ) async {
    await pumpGate(tester, AccountReasons.noAccount, provider: false);

    // Not greyed out with a reason: the reader this row is for is the one who
    // installed an extension, and a row explaining that none is present
    // explains what they already know. The three ways that always work stay.
    expect(find.text(l10n.accountGateActionSignWithExtension), findsNothing);
    expect(find.text(l10n.accountGateActionHavePhrase), findsOneWidget);
    expect(find.text(l10n.accountGateActionHaveBackup), findsOneWidget);
  });

  testWidgets('the picker offers the extension as an account of its own', (
    WidgetTester tester,
  ) async {
    final List<BootRequest> booted = await pumpGate(
      tester,
      AccountReasons.locked,
      provider: true,
      slots: <AccountSlot>[_work],
    );

    // A list titled this device's accounts still has to say the key is not
    // there, which is what the row's note (the marker slot's own custody
    // sentence) does.
    expect(find.text(l10n.accountGateExtensionRow), findsOneWidget);
    expect(find.text(l10n.accountGatePickerExtensionNote), findsOneWidget);
    // Behind it, unchanged: the account this device does hold, and the add row
    // that stays last.
    expect(find.text('Work'), findsOneWidget);
    expect(find.text(l10n.accountGateAddAccount), findsOneWidget);

    await tapText(tester, l10n.accountGateExtensionRow);

    expect(booted, hasLength(1));
    expect(booted.single.extensionAccount, isTrue);
  });

  testWidgets('an extension account already on the list is not offered twice', (
    WidgetTester tester,
  ) async {
    await pumpGate(
      tester,
      AccountReasons.locked,
      provider: true,
      slots: <AccountSlot>[_extensionSlot],
    );

    // The row that lists it is its row now, under its own name: the same verb
    // twice on one screen is the habit the Settings toggle had, and the reason
    // that toggle goes away with this ticket.
    expect(find.text('Extension me'), findsOneWidget);
    expect(find.text(l10n.accountGateExtensionRow), findsNothing);
  });

  testWidgets('an extension that never answers says so, where the reader is', (
    WidgetTester tester,
  ) async {
    final List<BootRequest> booted = await pumpGate(
      tester,
      AccountReasons.noAccount,
      provider: true,
      opens: false,
    );

    await tapText(tester, l10n.accountGateActionSignWithExtension);

    // The sentence, and the same screen under it: an extension that stayed
    // quiet is not a new state of the device, so there is nowhere to move the
    // form to - and a tap that changed nothing visible is the bug report this
    // batch started with.
    expect(booted, hasLength(1));
    expect(find.text(l10n.accountGateErrorExtensionRefused), findsOneWidget);
    expect(find.text(l10n.accountGateCreateTitle), findsOneWidget);
    expect(find.text(l10n.accountGateActionCreate), findsOneWidget);
  });

  testWidgets('a passphrase refusal outranks the extension sentence', (
    WidgetTester tester,
  ) async {
    // Two failures, one line. The reader asked for the extension's key and got
    // nothing, then typed a short passphrase: the sentence about the box in
    // front of them is the one they can act on, so the older one steps back
    // rather than competing with it.
    await pumpGate(
      tester,
      AccountReasons.noAccount,
      provider: true,
      opens: false,
    );
    await tapText(tester, l10n.accountGateActionSignWithExtension);
    expect(
      find.text(l10n.accountGateErrorExtensionRefused),
      findsOneWidget,
      reason: 'the refusal is showing before the typing starts',
    );

    await tester.enterText(find.byType(TextFormField).first, 'short');
    await tapText(tester, l10n.accountGateActionCreate);

    expect(
      find.text(l10n.accountGateErrorWeakPassphrase(kMinPassphraseLength)),
      findsOneWidget,
    );
    expect(find.text(l10n.accountGateErrorExtensionRefused), findsNothing);
  });
}
