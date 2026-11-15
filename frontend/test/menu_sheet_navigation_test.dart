// Auth-login 06: the compact, six-row launcher and its one operator
// destination. Existing menu_sheet_logout_test.dart retains the
// confirmation/order/unwind contract; this file covers the approved
// navigation and live unread-state changes.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/settings/network_diagnostics_screen.dart';
import 'package:frontend/modules/settings/node_status_screen.dart';
import 'package:frontend/modules/settings/swarm_settings_screen.dart';
import 'package:frontend/shared/widgets/menu_sheet.dart';

import 'localized_app_harness.dart';

Future<AppLocalizations> _locale() =>
    AppLocalizations.delegate.load(const Locale('en'));

Future<AppLocalizations> _pumpMenu(
  WidgetTester tester, {
  int unread = 0,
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
    responses: <String, Map<String, Object?>>{
      'notification.list': <String, Object?>{
        'items': <Object?>[],
        'unreadCount': unread,
      },
      'identity.state': <String, Object?>{
        'pubkey': 'a' * 64,
        'npub': 'npub1diplomateexample',
        'custody': 'local',
        'revealable': true,
      },
    },
    appTheme: true,
  );
  await tester.tap(find.text('open menu'));
  await tester.pumpAndSettle();
  return _locale();
}

void main() {
  testWidgets('one flat six-row launcher, with no primary-nav duplication', (
    WidgetTester tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(280, 640));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final AppLocalizations l10n = await _pumpMenu(tester);
    for (final String label in <String>[
      l10n.menuNotifications,
      l10n.accountTitle,
      l10n.menuTrustHistory,
      l10n.menuSettings,
      l10n.menuNetworkDiagnostics,
      l10n.accountLogOutRow,
    ]) {
      expect(find.text(label), findsOneWidget);
    }
    for (final String destination in <String>[
      l10n.navTabFeed,
      l10n.navTabWiki,
      l10n.navTabBazaar,
      l10n.navTabChat,
      l10n.navTabProfile,
    ]) {
      expect(find.text(destination), findsNothing);
    }
    expect(
      find.byWidgetPredicate(
        (Widget w) =>
            w is Text && w.data == 'your own evaluations, newest first',
      ),
      findsNothing,
      reason: 'permanent menu subtitles are removed',
    );
    for (final InkWell tile in tester.widgetList<InkWell>(
      find.descendant(
        of: find.byType(MenuSheet),
        matching: find.byType(InkWell),
      ),
    )) {
      // Six launcher rows plus the close button's own InkWell.
      expect(tile.onTap, isNotNull);
    }
    final Rect sheet = tester.getRect(find.byType(MenuSheet));
    for (final String label in <String>[
      l10n.menuNetworkDiagnostics,
      l10n.accountLogOutRow,
    ]) {
      final Rect bounds = tester.getRect(find.text(label));
      expect(bounds.top, greaterThanOrEqualTo(sheet.top));
      expect(bounds.bottom, lessThanOrEqualTo(sheet.bottom));
      expect(bounds.left, greaterThanOrEqualTo(sheet.left));
      expect(bounds.right, lessThanOrEqualTo(sheet.right));
    }
  });

  testWidgets('genuine notification unread count is a badge, not a subtitle', (
    WidgetTester tester,
  ) async {
    await _pumpMenu(tester, unread: 3);
    expect(find.byType(Badge), findsOneWidget);
    expect(find.text('3'), findsOneWidget);
    expect(find.text('the notification center'), findsNothing);
  });

  testWidgets('Diagnostics replaces the sheet with its two tabs', (
    WidgetTester tester,
  ) async {
    final AppLocalizations l10n = await _pumpMenu(tester);
    await tester.tap(find.text(l10n.menuNetworkDiagnostics));
    await tester.pumpAndSettle();

    expect(find.byType(NetworkDiagnosticsScreen), findsOneWidget);
    expect(find.byType(MenuSheet), findsNothing);
    expect(find.widgetWithText(Tab, l10n.menuNodeStatus), findsOneWidget);
    expect(find.widgetWithText(Tab, l10n.menuSwarm), findsOneWidget);
    expect(find.byType(NodeStatusView), findsOneWidget);

    await tester.tap(find.widgetWithText(Tab, l10n.menuSwarm));
    await tester.pumpAndSettle();
    expect(find.byType(SwarmSettingsScreen), findsOneWidget);
    // The embedded surface reuses the existing body without a second
    // AppBar or nested menu.
    expect(find.text(l10n.p2pSwarmTitle), findsNothing);
    expect(find.byType(TabBar), findsOneWidget);
  });

  testWidgets('the direct Swarm route still owns its Scaffold and title', (
    WidgetTester tester,
  ) async {
    final AppLocalizations l10n = await _locale();
    await pumpLocalizedApp(tester, const SwarmSettingsScreen());
    expect(find.text(l10n.p2pSwarmTitle), findsOneWidget);
    expect(find.byType(TabBar), findsNothing);
    expect(find.byType(SwarmSettingsScreen), findsOneWidget);
  });
}
