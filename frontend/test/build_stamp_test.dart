import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/settings/settings_screen.dart';
import 'package:frontend/shared/app_stamp.dart';
import 'package:frontend/shared/l10n/locale_provider.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'localized_app_harness.dart';

/// The build stamp row (user-testing ticket 09): Settings → About quotes
/// the `BUILD_STAMP` this binary was compiled with, so "which build were
/// you on?" is a line a tester reads off the screen. The test asserts the
/// tile renders whatever the const holds - the suite runs without a
/// dart-define, which is exactly the `dev` fallback path a debug build
/// takes; that the SHIPPED stamp reaches the artifact is the build
/// script's own verify step, not something a test run can prove from
/// inside (a test seam here would be the escape hatch the whole point is
/// to remove).
void main() {
  final String? Function() realPlatformLanguageCode = platformLanguageCode;

  setUp(() {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    platformLanguageCode = () => 'en';
  });

  tearDown(() => platformLanguageCode = realPlatformLanguageCode);

  test('without a build define the stamp reads as dev', () {
    // The debug/CI default: an unstamped build says so rather than
    // impersonating a testbuild artifact.
    if (AppStamp.stamp.isEmpty) {
      expect(AppStamp.display, 'dev');
    } else {
      expect(AppStamp.display, AppStamp.stamp);
    }
  });

  testWidgets('the About section shows the stamp beside the version', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(tester, const SettingsScreen());
    await tester.pump();

    // The stamp is rendered even where the version FutureBuilder is still
    // waiting on package_info (no plugin in tests): two siblings, not one
    // future.
    final Finder stamp = find.text('Build ${AppStamp.display}');
    await tester.dragUntilVisible(
      stamp,
      find.byType(ListView).first,
      const Offset(0, -200),
    );
    expect(stamp, findsOneWidget);
  });
}
