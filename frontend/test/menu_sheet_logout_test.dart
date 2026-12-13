// Live report 2026-10-29: the only way out of a session was menu -> Account
// -> the bottom of a list, and even that route, once taken, left the reader
// stranded - a real log out swaps the shell for the gate but pops nothing, so
// the account screen (and the sheet) stayed pushed above a lock screen the
// reader could no longer see. Pinned here: the menu's own way out, one tap
// deep, asking first like the account screen does; and the stack unwind that
// makes a taken log out land on the gate rather than on a leftover route.
//
// Auth-login ticket 01 adds a third thing pinned here, on the same two paths:
// a taken log out asks the browser to STAY closed before it stops anything, and
// a cancelled one asks for nothing. The consult lives in web/hyfae_bridge.js
// and has no JS harness to run in (this repo's standard for that file is
// `node --check` plus the Dart seams - multi-account ticket 03 set it); what a
// Dart test can hold the line on is the call site, which is these two tests.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/shared/widgets/menu_sheet.dart';
import 'package:frontend/src/app/account_screen.dart';
import 'package:frontend/src/app/app_control.dart';
import 'package:frontend/src/core/ffi/identity_mode_seam.dart';

import 'localized_app_harness.dart';

Future<AppLocalizations> _en() =>
    AppLocalizations.delegate.load(const Locale('en'));

Map<String, Map<String, Object?>> _identity() => <String, Map<String, Object?>>{
  'identity.state': <String, Object?>{
    'pubkey': 'a' * 64,
    'npub': 'npub1diplomateexample',
    'custody': 'local',
    'revealable': true,
  },
};

/// What a close did, in the order it did it. Ticket 01's claim is about the
/// order (the browser is told to stay closed BEFORE the node stops), which is
/// why the two halves record into one list rather than counting themselves.
final List<String> acts = <String>[];

class _RecordingControl implements AppControl {
  int logOuts = 0;

  @override
  Future<void> logOut() async {
    logOuts++;
    acts.add('log out');
  }

  @override
  Future<void> deleteAccount(String pubkey) {
    throw UnsupportedError('unexpected account deletion in the log-out tests');
  }
}

/// A home stand-in with the sheet presented the way the app's one call site
/// presents it - as a modal over a shell - because the tile's confirm closes
/// the route it was tapped from, and pumping the sheet AS home would make
/// that close try to pop the root.
Future<void> _pumpShellWithMenuOpen(
  WidgetTester tester, {
  required AppControl control,
}) async {
  await pumpLocalizedApp(
    tester,
    Builder(
      builder: (BuildContext context) => Scaffold(
        body: Center(
          child: FilledButton(
            onPressed: () => MenuSheet.show(context),
            child: const Text('open menu'),
          ),
        ),
      ),
    ),
    overrides: [appControlProvider.overrideWithValue(control)],
    appTheme: true,
  );
  await tester.tap(find.text('open menu'));
  await tester.pumpAndSettle();
}

void main() {
  late AppLocalizations l10n;
  late Future<void> Function() realHoldSession;

  setUp(() async {
    l10n = await _en();
    acts.clear();
    // The seam is a variable holding the function precisely so a test can see
    // the ask (the `platformLanguageCode` pattern in locale_provider.dart), and
    // restored afterwards for the same reason: leaving a recorder installed
    // hands the next file a log out that writes into a list nothing reads.
    realHoldSession = holdSession;
    holdSession = () async => acts.add('hold the gate');
  });

  tearDown(() {
    holdSession = realHoldSession;
  });

  testWidgets('the menu has a way out, and it asks before it stops anything', (
    WidgetTester tester,
  ) async {
    final _RecordingControl control = _RecordingControl();
    await _pumpShellWithMenuOpen(tester, control: control);

    // One tap deep, which was the report: the row exists in the sheet's own
    // list, not three screens into the app. The section is near the bottom of
    // a capped sheet, so it may take a scroll to become hittable.
    final Finder tile = find.text(l10n.accountLogOutRow);
    await tester.ensureVisible(tile);
    await tester.pumpAndSettle();
    await tester.tap(tile);
    await tester.pumpAndSettle();

    // The same sentences the account screen asks with: one action, one
    // confirm, however many doors lead to it - and the node is untouched
    // until the reader answers.
    expect(find.text(l10n.accountLogOutConfirmTitle), findsOneWidget);
    expect(find.text(l10n.accountLogOutConfirmBody), findsOneWidget);
    expect(control.logOuts, 0);

    await tester.tap(find.text(l10n.commonCancel));
    await tester.pumpAndSettle();

    // A cancel is not a half-done log out: the sheet is still standing where
    // the reader left it, node still running. (The 'hyfae' header, not the
    // section label: 'settings' is both a section header and a tile, and a
    // finder that matches two things proves nothing about either.)
    expect(control.logOuts, 0);
    expect(find.text('hyfae'), findsOneWidget);
    // Ticket 01's other half: nothing was written to the browser either. A
    // confirm turned down must not leave the next load meeting a lock screen
    // nobody agreed to.
    expect(acts, isEmpty);
  });

  testWidgets('a confirmed log out stops the node once and closes the sheet', (
    WidgetTester tester,
  ) async {
    final _RecordingControl control = _RecordingControl();
    await _pumpShellWithMenuOpen(tester, control: control);

    final Finder tile = find.text(l10n.accountLogOutRow);
    await tester.ensureVisible(tile);
    await tester.pumpAndSettle();
    await tester.tap(tile);
    await tester.pumpAndSettle();

    await tester.tap(find.widgetWithText(FilledButton, l10n.accountLogOutRow));
    await tester.pumpAndSettle();

    expect(control.logOuts, 1);
    // Asked to stay closed, and asked FIRST. The order is the ticket: an ask
    // that lands after the shutdown is one a reload between the two can lose,
    // and the direction it then loses in is the reader back inside the session
    // they just left.
    expect(acts, <String>['hold the gate', 'log out']);
    // The sheet its tap came from is gone with the session: stranded above
    // the gate it would be one more leftover route, not an answer.
    expect(find.text('hyfae'), findsNothing);
    expect(find.text('open menu'), findsOneWidget);
  });

  testWidgets(
    'a log out taken from a pushed route lands on the screen underneath',
    (WidgetTester tester) async {
      // The stranded-route half of the report: the close used to stop the node
      // and leave the account sheet it was tapped from exactly where it was,
      // on top of the gate. The unwind is the caller's job now, because only
      // the caller knows which navigator its route is in.
      final _RecordingControl control = _RecordingControl();
      await pumpLocalizedApp(
        tester,
        Builder(
          builder: (BuildContext context) => Scaffold(
            body: Center(
              child: FilledButton(
                onPressed: () => Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    builder: (_) => const AccountScreen(),
                  ),
                ),
                child: const Text('open account'),
              ),
            ),
          ),
        ),
        responses: _identity(),
        overrides: [appControlProvider.overrideWithValue(control)],
        appTheme: true,
      );

      await tester.tap(find.text('open account'));
      await tester.pumpAndSettle();
      expect(find.text(l10n.accountTitle), findsOneWidget);

      final Finder logOut = find.text(l10n.accountLogOutRow);
      await tester.dragUntilVisible(
        logOut,
        find.byType(ListView),
        const Offset(0, -240),
      );
      await tester.pumpAndSettle();
      await tester.tap(logOut);
      await tester.pumpAndSettle();
      await tester.tap(
        find.widgetWithText(FilledButton, l10n.accountLogOutRow),
      );
      await tester.pumpAndSettle();

      expect(control.logOuts, 1);
      // The second door asks the same way: `closeSession` is the one closing
      // half, so no surface can log out without the browser being told.
      expect(acts, <String>['hold the gate', 'log out']);
      // Underneath, not stranded: the route the close was taken from is
      // popped, and what shows is the shell that carried it (the gate, in the
      // app; this stand-in, here).
      expect(find.text(l10n.accountTitle), findsNothing);
      expect(find.text('open account'), findsOneWidget);
    },
  );
}
