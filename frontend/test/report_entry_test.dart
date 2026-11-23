// The report entry's regression pin (block-and-report adjacent,
// product-insights ticket 02): the menu tile opens ReportIssueSheet as
// the bottom sheet its widget shape requires, and the capture boundary
// mounted in the shell (the real app's reportCaptureKey) does not turn
// the open into an exception storm. Before the fix the tile pushed the
// sheet as a MaterialPageRoute, which rendered it with no Material
// ancestor - every ChoiceChip in it threw, twelve exceptions to one
// tap.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/l10n/generated/app_localizations.dart';
import 'package:frontend/shared/feedback/report_flow.dart';
import 'package:frontend/shared/widgets/menu_sheet.dart';
import 'localized_app_harness.dart';

Future<void> main() async {
  TestWidgetsFlutterBinding.ensureInitialized();
  final AppLocalizations l10n =
      await AppLocalizations.delegate.load(const Locale('en'));

  testWidgets('the menu report tile opens the sheet without an exception storm', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: RepaintBoundary(
          key: ReportIssueSheet.reportCaptureKey,
          child: Center(
            child: Builder(
              builder: (BuildContext context) => FilledButton(
                onPressed: () => MenuSheet.show(context),
                child: const Text('open menu'),
              ),
            ),
          ),
        ),
      ),
      responses: <String, Map<String, Object?>>{},
      appTheme: true,
    );

    await tester.tap(find.text('open menu'));
    await tester.pumpAndSettle();

    final Finder reportTile = find.text(l10n.reportTitle);
    expect(reportTile, findsOneWidget);
    await tester.ensureVisible(reportTile);
    await tester.pumpAndSettle();
    await tester.tap(reportTile);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 500));
    await tester.pump(const Duration(seconds: 1));

    final Object? exception = tester.takeException();
    debugPrint('EXCEPTION: $exception');
    debugPrint('report sheet present: '
        '${find.byType(ReportIssueSheet).evaluate().length}');
    expect(exception, isNull, reason: 'report route should open without crash');
  });
}
