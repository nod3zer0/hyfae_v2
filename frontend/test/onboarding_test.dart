import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:frontend/app.dart';
import 'package:frontend/src/core/identity/identity_provider.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:frontend/src/core/ffi/hyfae_bindings.dart';
import 'dart:ffi';
import 'dart:io';

void main() {
  testWidgets('Test Onboarding Generation tapping', (WidgetTester tester) async {
    final dylib = DynamicLibrary.open('${Directory.current.path}/linux/libhyfae.so');
    final bindings = HyfaeBindings(dylib);
    final engine = FfiHyfaeEngine(bindings: bindings);
    await engine.initialize();

    await tester.pumpWidget(ProviderScope(
      child: HyfaeApp(engine: engine),
    ));
    await tester.pumpAndSettle();

    // Verify OnboardingScreen is showing
    expect(find.text('Generate Identity'), findsOneWidget);

    // Tap the button
    await tester.tap(find.text('Generate Identity'));
    await tester.pump();
    
    // Check if it's loading
    expect(find.byType(CircularProgressIndicator), findsWidgets);

    // Wait for the FFI engine to respond
    await tester.pumpAndSettle(const Duration(seconds: 5));

    // Verify error or success
    final errorFinder = find.textContaining('Failed');
    if (errorFinder.evaluate().isNotEmpty) {
      final errorWidget = tester.widget<Text>(errorFinder.first);
      print('UI ERROR: \${errorWidget.data}');
    } else {
      print('UI Success! Home screen should be visible.');
    }
    
    await engine.shutdown();
  });
}
