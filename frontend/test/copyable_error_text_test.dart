import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/modules/dm/dm_chat_screen.dart';
import 'package:frontend/shared/theme/app_theme.dart';
import 'package:frontend/shared/widgets/copyable_error_text.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'localized_app_harness.dart';

Future<void> _pumpError(
  WidgetTester tester,
  String message, {
  Locale locale = const Locale('en'),
}) async {
  await tester.pumpWidget(
    MaterialApp(
      locale: locale,
      supportedLocales: AppLocalizations.supportedLocales,
      localizationsDelegates: const <LocalizationsDelegate<dynamic>>[
        AppLocalizations.delegate,
        ...GlobalMaterialLocalizations.delegates,
      ],
      theme: AppTheme.darkTheme,
      darkTheme: AppTheme.darkTheme,
      themeMode: ThemeMode.dark,
      home: Scaffold(
        body: Builder(
          builder: (BuildContext context) => TextButton(
            onPressed: () {
              ScaffoldMessenger.of(context).showSnackBar(
                SnackBar(
                  backgroundColor: HyfaeTokens.red,
                  duration: const Duration(minutes: 1),
                  content: CopyableErrorText(message),
                ),
              );
            },
            child: const Text('Show error'),
          ),
        ),
      ),
    ),
  );
  await tester.tap(find.text('Show error'));
  await tester.pumpAndSettle();
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUp(() {
    SharedPreferences.setMockInitialValues(<String, Object>{});
  });

  for (final String languageCode in <String>['en', 'cs']) {
    testWidgets(
      'error text is selectable and copy is localized ($languageCode)',
      (WidgetTester tester) async {
        const String message = 'The complete operation failure stays readable.';
        final Locale locale = Locale(languageCode);
        final AppLocalizations l10n = lookupAppLocalizations(locale);
        await _pumpError(tester, message, locale: locale);

        final SelectableText selectable = tester.widget<SelectableText>(
          find.byType(SelectableText),
        );
        expect(selectable.data, message);
        expect(find.byTooltip(l10n.engineFailedCopy), findsOneWidget);
        expect(
          tester.getSemantics(find.byType(IconButton)),
          matchesSemantics(
            label: l10n.engineFailedCopy,
            isButton: true,
            hasEnabledState: true,
            isEnabled: true,
            hasTapAction: true,
          ),
        );
      },
    );
  }

  testWidgets(
    'copies exactly the displayed payload without a confirmation bar',
    (WidgetTester tester) async {
      const String message =
          'Send failed: Exception: Go original: EOF\npath=/tmp/á barely legal';
      final AppLocalizations l10n = lookupAppLocalizations(const Locale('en'));
      final List<MethodCall> platformCalls = <MethodCall>[];
      tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
        SystemChannels.platform,
        (MethodCall call) async {
          platformCalls.add(call);
          return null;
        },
      );
      addTearDown(
        () => tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
          SystemChannels.platform,
          null,
        ),
      );
      await _pumpError(tester, message);

      await tester.tap(find.byType(IconButton));
      await tester.pump();

      final MethodCall write = platformCalls.singleWhere(
        (MethodCall call) => call.method == 'Clipboard.setData',
      );
      expect((write.arguments! as Map<Object?, Object?>)['text'], message);
      expect(find.byType(SnackBar), findsOneWidget);
      expect(find.text(l10n.debugCopiedToClipboard), findsNothing);
    },
  );

  testWidgets('keeps semantic error color and reading-tier text', (
    WidgetTester tester,
  ) async {
    await _pumpError(tester, 'Readable failure');

    final SnackBar snackBar = tester.widget<SnackBar>(find.byType(SnackBar));
    final SelectableText selectable = tester.widget<SelectableText>(
      find.byType(SelectableText),
    );
    final IconButton copy = tester.widget<IconButton>(find.byType(IconButton));
    expect(snackBar.backgroundColor, HyfaeTokens.red);
    expect(selectable.style?.color, HyfaeTokens.textPrimary);
    expect(copy.color, HyfaeTokens.textPrimary);
  });

  testWidgets('long unbroken payloads fit a narrow snackbar', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(180, 400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);

    await _pumpError(tester, 'go_error_${'x' * 240}_with_more_context');
    await tester.pump(const Duration(milliseconds: 250));

    expect(tester.takeException(), isNull);
    final Rect text = tester.getRect(find.byType(SelectableText));
    final Rect copy = tester.getRect(find.byType(IconButton));
    expect(text.left, greaterThanOrEqualTo(0));
    expect(text.right, lessThanOrEqualTo(copy.left));
    expect(copy.right, lessThanOrEqualTo(180));
  });

  testWidgets('a real dm.send failure keeps its Go exception selectable', (
    WidgetTester tester,
  ) async {
    const String goError =
        'dm: mailbox relay write failed: permission denied (original Go error)';
    final List<EngineRequest> sent = <EngineRequest>[];
    final AppLocalizations l10n = lookupAppLocalizations(const Locale('en'));
    await pumpLocalizedApp(
      tester,
      const DmChatScreen(peerPubkey: 'peer'),
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'success': true,
          'pubkey': 'localkey',
          'npub': 'npub1localidentity',
        },
        'dm.history': <String, Object?>{'messages': <Object?>[]},
      },
      failures: <String, Map<String, Object?>>{
        'dm.send': <String, Object?>{'message': goError},
      },
      onSend: sent.add,
      appTheme: true,
    );
    await tester.pump();
    await tester.pump();

    await tester.enterText(find.byType(TextField), 'hello');
    await tester.pump();
    await tester.tap(find.byIcon(Icons.send));
    for (int i = 0; i < 3; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }

    final String expected = l10n.dmSendFailed('Exception: $goError');
    final CopyableErrorText error = tester.widget<CopyableErrorText>(
      find.byType(CopyableErrorText),
    );
    expect(error.message, expected);
    expect(
      tester.widget<SelectableText>(find.byType(SelectableText)).data,
      expected,
    );
    expect(error.message, contains(goError));
    expect(
      sent.where(
        (EngineRequest request) =>
            request.module == 'dm' &&
            request.operation == 'send' &&
            request.type == EngineOperationType.command,
      ),
      hasLength(1),
    );

    final List<MethodCall> platformCalls = <MethodCall>[];
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform,
      (MethodCall call) async {
        platformCalls.add(call);
        return null;
      },
    );
    addTearDown(
      () => tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
        SystemChannels.platform,
        null,
      ),
    );
    await tester.tap(
      find.descendant(
        of: find.byType(CopyableErrorText),
        matching: find.byType(IconButton),
      ),
    );
    await tester.pump();
    final MethodCall write = platformCalls.singleWhere(
      (MethodCall call) => call.method == 'Clipboard.setData',
    );
    expect((write.arguments! as Map<Object?, Object?>)['text'], expected);
  });

  test('owned failure snackbars cannot revert to plain Text', () {
    // profile_screen carries 10 sites: the original owned failures +
    // the standing triad's three (vouch/exclude/block) — the surface
    // problem snackbar retired with its false-positive report (ui
    // review round 3). A floor, not an exact pin: the guard exists to
    // catch a failure downgraded to plain Text, not to freeze the
    // count against every new owned failure.
    const Map<String, int> minUsages = <String, int>{
      'lib/modules/dm/dm_chat_screen.dart': 1,
      'lib/modules/profile/identity_state_section.dart': 2,
      'lib/modules/profile/profile_screen.dart': 10,
      'lib/modules/search/search_screen.dart': 1,
      'lib/modules/settings/cached_media_screen.dart': 1,
      'lib/modules/settings/hidden_content_log_screen.dart': 1,
      'lib/modules/settings/node_status_screen.dart': 1,
      'lib/shared/widgets/comment_thread_widget.dart': 1,
      'lib/shared/widgets/content_rating_mixin.dart': 2,
    };
    final RegExp usage = RegExp(r'CopyableErrorText\(');
    for (final MapEntry<String, int> entry in minUsages.entries) {
      final String source = File(entry.key).readAsStringSync();
      expect(
        usage.allMatches(source).length,
        greaterThanOrEqualTo(entry.value),
        reason: '${entry.key} must keep every owned failure selectable',
      );
    }
  });
}
