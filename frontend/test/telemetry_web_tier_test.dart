import 'dart:convert';

import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/telemetry/telemetry_service.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  test('browser build reports web as its telemetry tier', () async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    await TelemetryService.instance.reset();
    await TelemetryService.instance.start();
    await TelemetryService.instance.setShareEnabled(true);
    TelemetryService.instance.recordNav('feed');
    final Map<String, Object?> line =
        jsonDecode(TelemetryService.instance.pendingSnapshot.single)
            as Map<String, Object?>;
    expect(line['tier'], 'web');
  }, skip: !kIsWeb);
}
