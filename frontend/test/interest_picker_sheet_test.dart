// The first-run interest picker (feed tailoring): Save pins every
// selection — the one editable subscription list, never a second
// parallel interest mechanism — and either button marks the picker
// done so it never nags again. Options come from the trending read
// with the census as the cold fallback.
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/interest_profile_provider.dart';
import 'package:frontend/modules/feed/widgets/interest_picker_sheet.dart';
import 'package:frontend/shared/providers/pinned_tags_provider.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'localized_app_harness.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  // A quiet network: trending answers nothing, so the census rows are
  // the cold-start fallback — the picker must work on a cold node too.
  final Map<String, Map<String, Object?>> responses =
      <String, Map<String, Object?>>{
        'post.trendingTags': <String, Object?>{
          'tags': <Object?>[
            <String, Object?>{'tag': 'mycology', 'count': 4},
          ],
        },
        'post.tagCounts': <String, Object?>{
          'tags': <Object?>[
            <String, Object?>{'tag': 'fermentation', 'count': 12},
            <String, Object?>{'tag': 'mycology', 'count': 30},
          ],
        },
      };

  setUp(() {
    SharedPreferences.setMockInitialValues(<String, Object>{});
  });

  Future<ProviderContainer> pumpSheet(WidgetTester tester) async {
    await pumpLocalizedApp(
      tester,
      const Scaffold(body: InterestPickerSheet()),
      responses: responses,
    );
    await tester.pumpAndSettle();
    return ProviderScope.containerOf(
      tester.element(find.byType(InterestPickerSheet)),
    );
  }

  testWidgets('Save pins every selection and marks the picker done', (
    WidgetTester tester,
  ) async {
    final ProviderContainer container = await pumpSheet(tester);

    await tester.ensureVisible(find.text('#mycology'));
    await tester.tap(find.text('#mycology'));
    await tester.ensureVisible(find.text('#fermentation'));
    await tester.tap(find.text('#fermentation'));
    await tester.pump();

    final Rect save = tester.getRect(find.text('Follow 2 tags'));
    expect(save.bottom, lessThanOrEqualTo(600));
    await tester.tap(find.text('Follow 2 tags'));
    await tester.pumpAndSettle();

    expect(
      container.read(pinnedTagsProvider),
      containsAll(<String>['mycology', 'fermentation']),
    );
    expect(container.read(interestPickerDoneProvider), isTrue);
  });

  testWidgets('cold-start choices cover mainstream interests', (
    WidgetTester tester,
  ) async {
    await pumpSheet(tester);

    for (final String tag in <String>[
      '#news',
      '#science',
      '#movies',
      '#books',
      '#sports',
      '#health',
      '#parenting',
      '#local',
    ]) {
      expect(find.text(tag), findsOneWidget, reason: '$tag is a starter topic');
    }
  });

  testWidgets('Skip marks the picker done without pinning anything', (
    WidgetTester tester,
  ) async {
    final ProviderContainer container = await pumpSheet(tester);

    await tester.tap(find.text('Skip'));
    await tester.pumpAndSettle();

    expect(container.read(pinnedTagsProvider), isEmpty);
    expect(container.read(interestPickerDoneProvider), isTrue);
  });
}
