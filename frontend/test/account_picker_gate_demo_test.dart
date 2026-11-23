// Demo-account ticket 04: the picker's demo row. The seam variables the row
// reads are assigned over (the takeResumeNote idiom) so the tests stage the
// row without a native library - under `flutter test` the honest availability
// answer is false, which is exactly the old-.so and web-tier face the row
// must hide behind. What is pinned: the seed-then-boot happy path (the boot
// carries the public passphrase, the seeded pubkey, and never a create), the
// failure that keeps the reader on the row with a sentence and no boot, the
// existing demo slot's tap-to-open (no form asks for a published constant),
// and the long-press reset that confirms before it reseeds with force.
import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/src/app/account_gate.dart';
import 'package:frontend/src/app/account_slots_provider.dart';
import 'package:frontend/src/core/contracts/account_reasons.dart';
import 'package:frontend/src/core/ffi/account_store_seam.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
// ignore: depend_on_referenced_packages

import 'localized_app_harness.dart';

Future<AppLocalizations> _en() =>
    AppLocalizations.delegate.load(const Locale('en'));

/// The demo account's pinned pubkey (demoseed's cast is on fixed mnemonics,
/// so this is the key every device seeds). Used as the boot selector the
/// tests read back, proving the request the gate built names the account the
/// seam said it made.
const String _demoKey =
    '691146de8058a753d80da72700a1f7dd19493600a7d28e46a713e2123174a977';

const AccountSlot _work = AccountSlot(
  pubkey8: 'e8bcf382',
  pubkey: 'e8bcf3823669444d0b49ad45d65088635d9fd8500a75b5f20b59abefa56a144f',
  mode: 'local',
  displayName: 'Work',
);

const AccountSlot _demoSlot = AccountSlot(
  pubkey8: '691146de',
  pubkey: _demoKey,
  mode: 'demo',
  displayName: 'Demo Explorer',
);

void main() {
  late AppLocalizations l10n;

  // The seam variables, restored after every test: they are library-level
  // state, and one test's staging must not decide another test's picker.
  final Future<bool> Function() realAvailable = demoAccountAvailable;
  final Future<DemoSeedOutcome?> Function({bool force}) realSeed =
      seedDemoAccount;

  setUp(() async {
    l10n = await _en();
    demoAccountAvailable = realAvailable;
    seedDemoAccount = realSeed;
  });

  /// The picker twin of account_picker_gate_test.dart's pumpGate: the gate,
  /// a slot listing the provider answers with, and the booted requests the
  /// onBoot stub collected. The demo seam reads as offered (a native library
  /// that exports hy_demo_seed) unless a test says otherwise.
  Future<List<BootRequest>> pumpGate(
    WidgetTester tester, {
    List<AccountSlot> slots = const <AccountSlot>[_work],
    bool offered = true,
    String reason = AccountReasons.chooseAccount,
  }) async {
    demoAccountAvailable = () async => offered;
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
          return true;
        },
      ),
      appTheme: true,
      overrides: <Override>[
        accountSlotsProvider.overrideWith(
          (Ref ref) => Future<List<AccountSlot>>.value(slots),
        ),
      ],
    );
    // The listing future settles on the first pump, the mode it picked
    // builds on the second, and the availability probe answers somewhere in
    // between - one more pump than the model file needs, for that probe.
    await tester.pump();
    await tester.pump();
    await tester.pump();
    return booted;
  }

  testWidgets(
    'a fresh device can open the demo instead of creating an account',
    (WidgetTester tester) async {
      await pumpGate(
        tester,
        slots: const <AccountSlot>[],
        reason: AccountReasons.noAccount,
      );

      expect(find.text(l10n.accountGateDemoRow), findsOneWidget);
      expect(find.byType(TextFormField), findsNothing);
    },
  );

  testWidgets('a fresh locked gate can still offer the demo', (
    WidgetTester tester,
  ) async {
    await pumpGate(
      tester,
      slots: const <AccountSlot>[],
      reason: AccountReasons.locked,
    );

    expect(find.text(l10n.accountGateDemoRow), findsOneWidget);
    expect(find.byType(TextFormField), findsNothing);
  });

  testWidgets('the demo row seeds, then boots the public-phrase account', (
    WidgetTester tester,
  ) async {
    final Completer<DemoSeedOutcome?> seed = Completer<DemoSeedOutcome?>();
    final List<bool> forces = <bool>[];
    seedDemoAccount = ({bool force = false}) {
      forces.add(force);
      return seed.future;
    };
    final List<BootRequest> booted = await pumpGate(tester);

    // The invitation, saying both halves: what the demo is, and that the
    // reader's own accounts are not part of it.
    expect(find.text(l10n.accountGateDemoRow), findsOneWidget);
    expect(find.text(l10n.accountGateDemoOpenNote), findsOneWidget);

    await tester.tap(find.text(l10n.accountGateDemoRow));
    await tester.pump();

    // While the seed runs, the row's own note line is the working sentence -
    // the seed boots real engines, so the wait is real and the row says so.
    expect(find.text(l10n.accountGateDemoSeeding), findsOneWidget);
    expect(find.text(l10n.accountGateDemoOpenNote), findsNothing);
    expect(forces, <bool>[false], reason: 'a first tap never force-reseeds');

    seed.complete(const DemoSeedOutcome.ok(pubkey: _demoKey));
    await tester.pump();

    // The boot the seed hands over: the published passphrase, the account
    // the seam named, and never a create (the slot exists - the seed made
    // it, and `createAccount` staying false is what keeps the reader out of
    // the recovery-phrase and tour flows a real create runs).
    expect(booted.single.passphrase, kDemoPassphrase);
    expect(booted.single.accountPubkey, _demoKey);
    expect(booted.single.createAccount, isFalse);
    // The demo enrolls for keeps too: its passphrase is the seed's own
    // public constant, so wrapping it buys a picker tap back at zero
    // secrecy cost (the stay-signed-in seam's native sibling).
    expect(booted.single.keepSignedIn, isTrue);
  });

  testWidgets('a failed seed says so, sends no boot, and stays re-tappable', (
    WidgetTester tester,
  ) async {
    int asked = 0;
    seedDemoAccount = ({bool force = false}) async {
      asked++;
      return const DemoSeedOutcome.failed('engine prose for the logs');
    };
    final List<BootRequest> booted = await pumpGate(tester);

    await tester.tap(find.text(l10n.accountGateDemoRow));
    await tester.pump();
    await tester.pump();

    // The sentence where a form error would show, and no boot: nothing
    // about the device changed, so there is no reason to name and no state
    // to move to - the same shape the extension refusal settled.
    expect(find.text(l10n.accountGateDemoFailed), findsOneWidget);
    expect(find.text(l10n.accountGateDemoSeeding), findsNothing);
    expect(booted, isEmpty);

    // The row is enabled again: the reader can simply retry.
    await tester.tap(find.text(l10n.accountGateDemoRow));
    await tester.pump();
    await tester.pump();
    expect(asked, 2);
    expect(booted, isEmpty);
  });

  testWidgets('a listed demo slot opens on the tap alone, like a marker slot', (
    WidgetTester tester,
  ) async {
    seedDemoAccount = ({bool force = false}) async {
      fail('a listed slot needs no seed');
    };
    final List<BootRequest> booted = await pumpGate(
      tester,
      slots: const <AccountSlot>[_demoSlot, _work],
    );

    // The invitation row is gone once the slot exists - the same gap rule
    // the extension's row follows - and the slot's own row is the demo.
    expect(find.text(l10n.accountGateDemoRow), findsNothing);

    await tester.tap(find.text('Demo Explorer'));
    await tester.pump();

    // No form ever appeared: the demo's passphrase is a published constant,
    // so asking for it would be theater. The tap IS the boot.
    expect(booted.single.passphrase, kDemoPassphrase);
    expect(booted.single.accountPubkey, _demoKey);
    expect(booted.single.createAccount, isFalse);
    expect(find.byType(TextFormField), findsNothing);
  });

  testWidgets('long-press on the demo row resets only after a confirm', (
    WidgetTester tester,
  ) async {
    final List<bool> forces = <bool>[];
    seedDemoAccount = ({bool force = false}) async {
      forces.add(force);
      return const DemoSeedOutcome.ok(pubkey: _demoKey);
    };
    final List<BootRequest> booted = await pumpGate(
      tester,
      slots: const <AccountSlot>[_demoSlot],
    );

    await tester.longPress(find.text('Demo Explorer'));
    await tester.pump();
    expect(find.text(l10n.accountGateDemoResetTitle), findsOneWidget);

    // A refusal is a full stop: nothing seeded, nothing deleted.
    await tester.tap(find.text(l10n.commonCancel));
    await tester.pump();
    expect(forces, isEmpty);
    expect(booted, isEmpty);

    // The confirm is the only road to the reseed, and the reseed is a
    // force: the slot exists, so the fresh copy deletes it first.
    await tester.longPress(find.text('Demo Explorer'));
    await tester.pump();
    await tester.tap(find.text(l10n.accountGateDemoResetAction));
    await tester.pump();
    await tester.pump();

    expect(forces, <bool>[true]);
    expect(booted.single.passphrase, kDemoPassphrase);
    expect(booted.single.accountPubkey, _demoKey);
  });

  testWidgets('the row is absent where the tier offers no seed', (
    WidgetTester tester,
  ) async {
    await pumpGate(tester, offered: false);

    expect(find.text(l10n.accountGateDemoRow), findsNothing);
  });
}
