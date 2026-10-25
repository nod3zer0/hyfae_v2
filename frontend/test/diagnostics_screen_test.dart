import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/settings/diagnostics_screen.dart';
import 'package:frontend/modules/settings/settings_screen.dart';
import 'package:frontend/shared/diagnostics/diagnostics_store.dart';
import 'package:frontend/shared/l10n/locale_provider.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'localized_app_harness.dart';

/// The Settings → Diagnostics screen (user-testing ticket 07): buffer
/// contents rendered newest-first, the copy affordance, the report
/// affordance, and the Settings row that reaches it.
DiagnosticsStore get store => DiagnosticsStore.instance;

void main() {
  final String? Function() realPlatformLanguageCode = platformLanguageCode;

  setUp(() {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    platformLanguageCode = () => 'en';
    DiagnosticsStore.instance.reset();
  });

  tearDown(() => platformLanguageCode = realPlatformLanguageCode);

  testWidgets('an empty buffer reads as good news', (WidgetTester tester) async {
    await pumpLocalizedApp(tester, const DiagnosticsScreen());
    await tester.pump();

    expect(find.text('Diagnostics'), findsOneWidget);
    expect(find.textContaining('lives on this device only'), findsOneWidget);
    expect(
      find.text('Nothing has failed in this session yet.'),
      findsOneWidget,
    );
    expect(find.text('Copy diagnostics'), findsOneWidget);
    expect(find.text('Report a problem'), findsOneWidget);
  });

  testWidgets('entries render newest-first with kind, op and message',
      (WidgetTester tester) async {
    store.recordBootError(stage: 'identity', message: 'no key on this device');
    store.recordOpError(
      module: 'post',
      operation: 'sync',
      message: 'relay unreachable',
      latencyMs: 412,
    );
    await pumpLocalizedApp(tester, const DiagnosticsScreen());
    await tester.pump();

    // Kind labels from l10n, the op pair, the message, the round trip.
    expect(find.text('The engine answered with an error'), findsOneWidget);
    expect(find.text('Startup failed'), findsOneWidget);
    expect(find.text('post.sync'), findsOneWidget);
    expect(find.text('relay unreachable'), findsOneWidget);
    expect(find.text('412 ms'), findsOneWidget);

    // Newest first: the opError (recorded after bootError) sits higher.
    final double opErrorTop =
        tester.getTopLeft(find.text('The engine answered with an error')).dy;
    final double bootTop =
        tester.getTopLeft(find.text('Startup failed')).dy;
    expect(opErrorTop, lessThan(bootTop));
  });

  testWidgets('copy puts the JSON bundle on the clipboard',
      (WidgetTester tester) async {
    store.recordOpError(
      module: 'post',
      operation: 'sync',
      message: 'relay unreachable',
    );
    final List<MethodCall> platformCalls = <MethodCall>[];
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform,
      (MethodCall call) async {
        platformCalls.add(call);
        return null;
      },
    );

    await pumpLocalizedApp(tester, const DiagnosticsScreen());
    await tester.pump();
    await tester.tap(find.text('Copy diagnostics'));
    await tester.pump();
    await tester.pump();

    final Iterable<MethodCall> copies = platformCalls.where(
      (MethodCall c) => c.method == 'Clipboard.setData',
    );
    expect(copies.length, 1);
    final String copied = (copies.single.arguments
        as Map<Object?, Object?>)['text']! as String;
    expect(copied, contains('"app": "hyfae"'));
    expect(copied, contains('relay unreachable'));
    expect(find.textContaining('paste them into your report'), findsOneWidget);
  });

  testWidgets('report copies the bundle even with no mail client around',
      (WidgetTester tester) async {
    store.recordOpTimeout(
      module: 'wiki',
      operation: 'getPage',
      message: 'silent engine',
    );
    final List<MethodCall> platformCalls = <MethodCall>[];
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform,
      (MethodCall call) async {
        platformCalls.add(call);
        return null;
      },
    );

    await pumpLocalizedApp(tester, const DiagnosticsScreen());
    await tester.pump();
    await tester.tap(find.text('Report a problem'));
    await tester.pump();
    await tester.pump();

    // The url_launcher call throws MissingPluginException in tests (no
    // mail client) - the widget swallows it, because the clipboard, which
    // is the payload, already happened.
    expect(
      platformCalls.any((MethodCall c) => c.method == 'Clipboard.setData'),
      isTrue,
    );
    expect(tester.takeException(), isNull);
  });

  testWidgets('the Settings About row pushes the diagnostics screen',
      (WidgetTester tester) async {
    await pumpLocalizedApp(tester, const SettingsScreen());
    await tester.pump();

    final Finder row = find.text('Diagnostics');
    await tester.dragUntilVisible(
      row,
      find.byType(ListView).first,
      const Offset(0, -200),
    );
    await tester.pumpAndSettle(const Duration(milliseconds: 50));
    await tester.tap(row);
    await tester.pump();
    await tester.pump();

    expect(find.byType(DiagnosticsScreen), findsOneWidget);
    // Not asserting the empty state here: the settings screen's own boot
    // queries run against the unstubbed mock and land in the buffer as
    // opNoData entries first - which is the ticket's point, but which of
    // the two states shows depends on nothing this test is about.
  });

  testWidgets('the Czech build speaks Czech on this screen',
      (WidgetTester tester) async {
    platformLanguageCode = () => 'cs';
    store.recordBootError(stage: 'identity', message: 'no key');
    await pumpLocalizedApp(tester, const DiagnosticsScreen());
    await tester.pump();

    expect(find.text('Diagnostika'), findsOneWidget);
    expect(find.text('Spuštění selhalo'), findsOneWidget);
    expect(find.text('Zkopírovat diagnostiku'), findsOneWidget);
  });
}
