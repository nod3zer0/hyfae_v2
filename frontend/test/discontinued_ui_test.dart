import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/shared/widgets/improve_sheet.dart';
import 'package:frontend/src/core/modules/active_modules_provider.dart';

import 'localized_app_harness.dart';

void main() {
  test('wiki/fact-check visibility agrees on discontinued modules', () {
    expect(
      const ModuleVisibility(<String>{
        'post',
        'moderation',
      }).factChecksAvailable,
      isFalse,
    );
    expect(
      const ModuleVisibility(<String>{'wiki', 'post'}).factChecksAvailable,
      isFalse,
    );
    expect(
      const ModuleVisibility(<String>{
        'community',
        'wiki',
        'post',
      }).factChecksAvailable,
      isTrue,
    );
    // Unknown is fail-open for an isolated host, not evidence of a broken
    // budget: deliberate retirement must be proved by actual absence instead
    // of a missing op or a mocked host without this read.
    expect(
      const ModuleVisibility(<String>{
        '__registry_unknown__',
      }).factChecksAvailable,
      isTrue,
    );
  });

  testWidgets('a missing registry pair never opens the improvement sheet', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      Builder(
        builder: (BuildContext context) => TextButton(
          onPressed: () => ImproveSheet.show(
            context,
            postId: 'root',
            targetNickname: 'Alice',
            targetContent: 'Post needing review',
          ),
          child: const Text('open improvement'),
        ),
      ),
      responses: <String, Map<String, Object?>>{
        'net.modules': <String, Object?>{
          'result': <String>['post', 'moderation', 'profile'],
        },
      },
    );
    await tester.tap(find.text('open improvement'));
    await tester.pumpAndSettle();
    expect(find.byType(ImproveSheet), findsNothing);
  });
}
