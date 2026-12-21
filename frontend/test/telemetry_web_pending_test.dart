import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/telemetry/telemetry_file_stub.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  test(
    'browser pending lines survive store reopen and clear explicitly',
    () async {
      SharedPreferences.setMockInitialValues(<String, Object>{});
      final TelemetryFileStore first = await TelemetryFileStore.open();
      await first.writePendingLines(<String>[
        '{"kind":"nav"}',
        '{"kind":"op"}',
      ]);

      final TelemetryFileStore reopened = await TelemetryFileStore.open();
      expect(await reopened.readPendingLines(), <String>[
        '{"kind":"nav"}',
        '{"kind":"op"}',
      ]);

      await reopened.clear();
      expect(await reopened.readPendingLines(), isEmpty);
    },
  );
}
