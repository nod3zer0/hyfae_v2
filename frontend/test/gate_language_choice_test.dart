// auth-login ticket 04: the language choice on the account gate. The gate is the
// app's first screen, and Settings sits behind the account the gate is still
// asking for - so the choice has to be reachable from here. What this file
// holds the widget to: the control is in every state rather than in one form, it
// writes the provider the settings picker writes (so the choice persists into
// the app and back), and switching repaints without a reboot - which in
// practice means it must not eat the passphrase already typed into the form
// beside it.
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/shared/l10n/language_choice_row.dart';
import 'package:frontend/src/app/account_gate.dart';
import 'package:frontend/src/app/account_slots_provider.dart';
import 'package:frontend/src/core/contracts/account_reasons.dart';
import 'package:frontend/src/core/ffi/account_slot.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
// ignore: depend_on_referenced_packages
import 'package:riverpod/misc.dart' show Override;
import 'package:shared_preferences/shared_preferences.dart';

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

/// A passphrase the gate's own length rule accepts.
const String _longEnough = 'correct horse battery staple';

/// The control's three options as an English-localized gate shows them. The
/// names are asserted literally on purpose: they are the proof a reader can pick
/// their language without reading the screen they are picking it from.
const List<String> _options = <String>['Follow system', 'English', 'Čeština'];

void main() {
  late AppLocalizations l10n;

  setUp(() async {
    l10n = await _en();
    SharedPreferences.setMockInitialValues(<String, Object>{});
  });

  List<AccountSlot> listed = const <AccountSlot>[];

  /// [tag] keys the gate so a second [pumpGate] in one test gets a fresh
  /// [AccountGate] state: without a key the element is reused, its `_mode`
  /// carries over, and the second pump would be asserting on the first pump's
  /// screen.
  Future<void> pumpGate(
    WidgetTester tester,
    String reason, {
    List<AccountSlot> slots = const <AccountSlot>[],
    String tag = 'gate',
  }) async {
    listed = slots;
    await pumpLocalizedApp(
      tester,
      AccountGate(
        key: ValueKey<String>(tag),
        failure: EngineInitException(
          stage: 'identity',
          reason: reason,
          message: 'engine prose for a bug report',
        ),
        // "An account opened" - the bool is the boot's answer since auth-login
        // ticket 03, and nothing in this file is about a refused boot.
        onBoot: (BootRequest account) async => true,
      ),
      appTheme: true,
      overrides: <Override>[
        accountSlotsProvider.overrideWith(
          (Ref ref) => Future<List<AccountSlot>>.value(listed),
        ),
      ],
    );
    // Two bounded pumps: the listing's future, then the state it picked.
    await tester.pump();
    await tester.pump();
  }

  void expectAllOptions() {
    for (final String option in _options) {
      expect(find.text(option), findsOneWidget, reason: '$option is missing');
    }
  }

  testWidgets('every state the device can report carries the choice', (
    WidgetTester tester,
  ) async {
    // The ticket's clause is "visible in every mode", so every reason the boot
    // can answer is walked, not sampled: a control that rides one form's field
    // list is a control a re-boot can hide.
    for (final MapEntry<String, List<AccountSlot>> state
        in <String, List<AccountSlot>>{
          AccountReasons.noAccount: const <AccountSlot>[],
          AccountReasons.locked: const <AccountSlot>[],
          AccountReasons.chooseAccount: const <AccountSlot>[_work],
          AccountReasons.legacyPlaintext: const <AccountSlot>[],
        }.entries) {
      await pumpGate(tester, state.key, slots: state.value, tag: state.key);
      expectAllOptions();
    }
  });

  testWidgets('the add flows carry it too', (WidgetTester tester) async {
    // Restore and backup are not reasons a boot reports - they are states the
    // reader walks into - so they get their own walk from the create form.
    for (final String link in <String>[
      l10n.accountGateActionHavePhrase,
      l10n.accountGateActionHaveBackup,
    ]) {
      await pumpGate(tester, AccountReasons.noAccount, tag: link);
      await tester.tap(find.text(link));
      await tester.pump();
      expectAllOptions();
    }
  });

  testWidgets('a stored choice arrives as the filled chip', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'cs',
    });
    // The gate's own strings are English-only so far (the Czech pass has not
    // reached them), so the gate below may still read in English while the
    // control says Czech - which is exactly the state this test names.
    await pumpGate(tester, AccountReasons.noAccount);
    await tester.pump();

    expect(
      tester
          .widget<ChoiceChip>(find.widgetWithText(ChoiceChip, 'Čeština'))
          .selected,
      isTrue,
    );
    expect(
      tester
          .widget<ChoiceChip>(find.widgetWithText(ChoiceChip, 'English'))
          .selected,
      isFalse,
    );
  });

  testWidgets('choosing Čeština repaints the gate and is remembered', (
    WidgetTester tester,
  ) async {
    await pumpGate(tester, AccountReasons.noAccount);
    expect(find.text(l10n.accountGateCreateTitle), findsOneWidget);

    await tester.tap(find.text('Čeština'));
    await tester.pumpAndSettle(const Duration(milliseconds: 100));

    // The screen the reader is standing on, in the language they just asked
    // for - the same visible proof the settings picker has, with no restart
    // and no engine involved. Both, because Czech uses one wording
    // ("Vytvořit účet") for the heading and the verb under it.
    expect(find.text('Vytvořit účet'), findsWidgets);
    expect(find.text(l10n.accountGateCreateTitle), findsNothing);
    // The row's own proof: the translated option name moved.
    expect(find.text('Podle systému'), findsOneWidget);

    final SharedPreferences prefs = await SharedPreferences.getInstance();
    expect(prefs.getString('app_locale_preference'), 'cs');
  });

  testWidgets('switching language keeps the passphrase already typed', (
    WidgetTester tester,
  ) async {
    // The lesson app.dart records about kept placeholders, applied to the gate:
    // a repaint that rebuilds the form would be a form that says "type that
    // again" for a decision about labels.
    await pumpGate(
      tester,
      AccountReasons.chooseAccount,
      slots: const <AccountSlot>[_work],
    );
    await tester.tap(find.text('Work'));
    await tester.pump();
    await tester.enterText(find.byType(TextFormField).first, _longEnough);

    await tester.tap(find.text('Čeština'));
    await tester.pumpAndSettle(const Duration(milliseconds: 100));

    expect(find.text(_longEnough), findsOneWidget);
    // Still the narrowed form of the account that was picked, now in Czech:
    // the language changed, the place in the flow did not.
    expect(find.text('Odemknout účet'), findsOneWidget);
    expect(find.text('Work'), findsOneWidget);
  });

  testWidgets('the gate and the settings screen name the options alike', (
    WidgetTester tester,
  ) async {
    // One rule, one wording: the two surfaces may be different widgets, and
    // the second one's labels must not be its own invention.
    expect(appLanguageLabels(l10n).values.toList(), _options);
  });
}
