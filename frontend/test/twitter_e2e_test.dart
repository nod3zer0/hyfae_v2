import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/src/app/app.dart';
import 'package:frontend/src/app/bootstrap.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';
import 'package:frontend/src/module_host/module_descriptor.dart';
import 'package:frontend/src/module_host/module_registry.dart';
import 'package:frontend/src/modules/twitter/twitter_module.dart';

void main() {
  late MockHyfaeEngine engine;

  setUpAll(() async {
    engine = MockHyfaeEngine();
    await engine.initialize();
  });

  tearDownAll(() async {
    await engine.shutdown();
  });

  Future<AppBootstrap> _createBootstrap() async {
    return AppBootstrap(
      engine: engine,
      registry: ModuleRegistry([createTwitterModule()]),
    );
  }

  group('Twitter Module Basic Rendering', () {
    testWidgets('renders Twitter module with compose field', (WidgetTester tester) async {
      final bootstrap = await _createBootstrap();
      await tester.pumpWidget(HyfaeApp(bootstrap: bootstrap));
      await tester.pumpAndSettle();

      // Verify app loads
      expect(find.text('hyfae'), findsOneWidget);

      // Verify compose field is present (from ModuleComposer)
      expect(find.byType(TextField), findsWidgets);
    });

    testWidgets('has Post button in composer', (WidgetTester tester) async {
      final bootstrap = await _createBootstrap();
      await tester.pumpWidget(HyfaeApp(bootstrap: bootstrap));
      await tester.pumpAndSettle();

      // Verify Post button exists
      expect(find.text('Post'), findsWidgets);
    });
  });

  group('Twitter Tag Input', () {
    testWidgets('has tag input field', (WidgetTester tester) async {
      final bootstrap = await _createBootstrap();
      await tester.pumpWidget(HyfaeApp(bootstrap: bootstrap));
      await tester.pumpAndSettle();

      // Verify tag input TextField exists
      expect(find.byType(TextField), findsWidgets);
    });

    testWidgets('has Follow tag button', (WidgetTester tester) async {
      final bootstrap = await _createBootstrap();
      await tester.pumpWidget(HyfaeApp(bootstrap: bootstrap));
      await tester.pumpAndSettle();

      // Multiple modules may have this button, just verify it exists
      expect(find.text('Follow tag'), findsWidgets);
    });

    testWidgets('has Refresh tag feed button', (WidgetTester tester) async {
      final bootstrap = await _createBootstrap();
      await tester.pumpWidget(HyfaeApp(bootstrap: bootstrap));
      await tester.pumpAndSettle();

      expect(find.text('Refresh tag feed'), findsOneWidget);
    });
  });

  group('Twitter Navigation', () {
    testWidgets('module displays correctly on startup', (WidgetTester tester) async {
      final bootstrap = await _createBootstrap();
      await tester.pumpWidget(HyfaeApp(bootstrap: bootstrap));
      await tester.pumpAndSettle();

      // With single module registered, it should be displayed by default
      expect(find.byType(Scaffold), findsWidgets);
    });
  });

  group('Twitter UI Components', () {
    testWidgets('renders Card widgets for posts/composer', (WidgetTester tester) async {
      final bootstrap = await _createBootstrap();
      await tester.pumpWidget(HyfaeApp(bootstrap: bootstrap));
      await tester.pumpAndSettle();

      expect(find.byType(Card), findsWidgets);
    });

    testWidgets('has image and link action buttons', (WidgetTester tester) async {
      final bootstrap = await _createBootstrap();
      await tester.pumpWidget(HyfaeApp(bootstrap: bootstrap));
      await tester.pumpAndSettle();

      expect(find.byIcon(Icons.image_outlined), findsWidgets);
      expect(find.byIcon(Icons.link), findsWidgets);
    });
  });
}
