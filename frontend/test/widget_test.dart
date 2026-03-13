import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/src/app/app.dart';
import 'package:frontend/src/app/bootstrap.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';
import 'package:frontend/src/module_host/module_descriptor.dart';
import 'package:frontend/src/module_host/module_registry.dart';
import 'package:frontend/src/modules/reddit/reddit_module.dart';
import 'package:frontend/src/modules/stories/stories_module.dart';
import 'package:frontend/src/modules/twitter/twitter_module.dart';
import 'package:frontend/src/modules/wiki/wiki_module.dart';

void main() {
  testWidgets('Hyfae shell renders module cards', (WidgetTester tester) async {
    final MockHyfaeEngine engine = MockHyfaeEngine();
    await engine.initialize();

    final AppBootstrap bootstrap = AppBootstrap(
      engine: engine,
      registry: ModuleRegistry(<ModuleDescriptor>[
        createStoriesModule(),
        createTwitterModule(),
        createRedditModule(),
        createWikiModule(),
      ]),
    );

    await tester.pumpWidget(HyfaeApp(bootstrap: bootstrap));
    await tester.pumpAndSettle();

    expect(find.text('hyfae'), findsOneWidget);
    expect(find.text('Stories'), findsWidgets);
    expect(find.text('Twitter'), findsOneWidget);
    expect(find.text('Reddit'), findsOneWidget);

    final Finder moduleList = find.byType(ListView).first;
    for (int i = 0; i < 5 && find.text('Wiki').evaluate().isEmpty; i++) {
      await tester.drag(moduleList, const Offset(0, -250));
      await tester.pumpAndSettle();
    }

    expect(find.text('Wiki'), findsWidgets);
  });
}
