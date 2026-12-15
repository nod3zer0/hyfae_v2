// Auth-login 06: the compact, six-row launcher and its one operator
// destination. Existing menu_sheet_logout_test.dart retains the
// confirmation/order/unwind contract; this file covers the approved
// navigation and live unread-state changes.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/feed/feed_screen.dart';
import 'package:frontend/modules/settings/network_diagnostics_screen.dart';
import 'package:frontend/modules/settings/node_status_screen.dart';
import 'package:frontend/shared/widgets/menu_sheet.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:shared_preferences/shared_preferences.dart';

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
  testWidgets('the drawer rows: custody, notifications, identity, settings', (
    WidgetTester tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(280, 640));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final AppLocalizations l10n = await _pumpMenu(tester);
    // The custody section first: the drawer is where saved posts and
    // the tag subscriptions live (ui-redesign).
    expect(find.text(l10n.drawerSaved), findsOneWidget);
    expect(find.text(l10n.drawerTags), findsOneWidget);
    for (final String label in <String>[
      l10n.menuNotifications,
      l10n.navTabProfile,
      l10n.accountTitle,
      l10n.flaggerRosterTitle,
      l10n.menuTrustHistory,
      l10n.menuSettings,
      l10n.menuNetworkDiagnostics,
      l10n.accountLogOutRow,
    ]) {
      expect(find.text(label), findsOneWidget);
    }
    // The removed tabs: wiki and bazaar exist nowhere, and the feed
    // tab stays in the bottom navigation, not duplicated here.
    for (final String destination in <String>[
      l10n.navTabFeed,
      l10n.navTabWiki,
      l10n.navTabBazaar,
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
      // The drawer rows (saved, tags, notifications, profile, account,
      // roster, history, settings, diagnostics, network map, logout)
      // each carry their own InkWell; the assertion is that none is a
      // dead tile.
      expect(tile.onTap, isNotNull);
    }
    final Rect sheet = tester.getRect(find.byType(MenuSheet));
    // Seven rows no longer all fit inside the sheet's 0.8-height cap at
    // 640dp; the sheet is scroll-controlled by design (the menu-sheet
    // overflow fix), so bring the last rows into view before measuring
    // their containment — the labels exist in the tree either way, but
    // their rest-position rects sit below the fold.
    await tester.scrollUntilVisible(
      find.text(l10n.accountLogOutRow),
      60,
      scrollable: find
          .descendant(
            of: find.byType(MenuSheet),
            matching: find.byType(Scrollable),
          )
          .first,
    );
    await tester.pumpAndSettle();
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

  testWidgets('reopening the drawer retries a cached identity failure', (
    WidgetTester tester,
  ) async {
    final failures = <String, Map<String, Object?>>{
      'identity.whoami': <String, Object?>{'message': 'busy'},
    };
    var failIdentity = true;
    final identityRequests = <EngineRequest>[];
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
          'unreadCount': 0,
        },
        'identity.whoami': <String, Object?>{
          'pubkey': 'a' * 64,
          'npub': 'npub1alice',
        },
        'profile.get': <String, Object?>{'name': 'Alice'},
      },
      failures: failures,
      onSend: (EngineRequest request) {
        if (request.module == 'identity' && request.operation == 'whoami') {
          identityRequests.add(request);
          if (!failIdentity) failures.remove('identity.whoami');
        }
      },
      appTheme: true,
    );

    await tester.tap(find.text('open menu'));
    await tester.pumpAndSettle();
    expect(find.text('Alice'), findsNothing);
    await tester.tapAt(const Offset(400, 100));
    await tester.pumpAndSettle();

    failIdentity = false;
    await tester.tap(find.text('open menu'));
    await tester.pumpAndSettle();

    expect(find.text('Alice'), findsOneWidget);
    expect(identityRequests.length, greaterThan(3));
    for (final request in identityRequests) {
      expect(request.payload['_priority'], 'interactive');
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

  testWidgets(
    'diagnostics opens the supported node-status view without swarm',
    (WidgetTester tester) async {
      final AppLocalizations l10n = await _pumpMenu(tester);
      // The Objects row (the objects feature) joined the custody
      // section, pushing the lower rows deeper into the scrollable
      // sheet — a tap on an offscreen tile is SILENT (the screenshot
      // pass's own lesson), so bring the target into view first.
      await tester.scrollUntilVisible(
        find.text(l10n.menuNetworkDiagnostics),
        60,
        scrollable: find
            .descendant(
              of: find.byType(MenuSheet),
              matching: find.byType(Scrollable),
            )
            .first,
      );
      await tester.pumpAndSettle();
      await tester.tap(find.text(l10n.menuNetworkDiagnostics));
      await tester.pumpAndSettle();
      expect(find.byType(NetworkDiagnosticsScreen), findsOneWidget);
      expect(find.byType(MenuSheet), findsNothing);
      expect(find.byType(NodeStatusView), findsOneWidget);
      expect(find.byType(TabBar), findsNothing);
    },
  );

  testWidgets('a tag row inside the drawer-opened tags page opens the tag feed', (
    WidgetTester tester,
  ) async {
    // The reported crash: the drawer's Tags page's open-tag row ran
    // `Navigator.of(drawerContext)` lazily from the onOpenTag closure —
    // by then _push had popped the drawer, the context was defunct, and
    // the lookup threw "Null check operator used on a null value" while
    // the feed never opened. The fix captures the root navigator before
    // the pop; this pins the whole path through the real drawer.
    SharedPreferences.setMockInitialValues(<String, Object>{
      'pinned_feed_tags': <String>['go'],
    });
    tester.platformDispatcher.localeTestValue = const Locale('en');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);

    await tester.binding.setSurfaceSize(const Size(280, 640));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final AppLocalizations l10n = await _pumpMenu(tester);
    await tester.tap(find.text(l10n.drawerTags));
    await tester.pumpAndSettle();

    // The tags page is up and its row rendered from the pin list.
    expect(find.text('#go'), findsOneWidget);
    await tester.tap(find.text('#go'));
    await tester.pumpAndSettle();

    // The feed opened for that tag — and no exception escaped.
    expect(find.byType(FeedScreen), findsOneWidget);
    expect(tester.takeException(), isNull);
  });
}
