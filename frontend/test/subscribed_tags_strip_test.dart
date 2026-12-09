// The subscribed-tags strip at the top of Home (the owner's UI rework
// ask): the tags the reader subscribes to, busiest first, each chip
// carrying its held count 0–99+, capped — the glance surface that keeps
// subscriptions from being "that hidden". Subscriptions (the sheet)
// stays the config surface; the strip only routes.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/modules/feed/feed_screen.dart';
import 'package:frontend/modules/feed/widgets/subscribed_tags_strip.dart';

import 'localized_app_harness.dart';

Map<String, Map<String, Object?>> _responses({
  List<(String, int)> tags = const <(String, int)>[],
}) => <String, Map<String, Object?>>{
  'identity.whoami': <String, Object?>{
    'pubkey': 'localkey',
    'npub': 'npub1local',
  },
  'post.tagCounts': <String, Object?>{
    'tags': <Object>[
      for (final (String tag, int count) in tags)
        <String, Object?>{'tag': tag, 'count': count},
    ],
  },
  'post.tagNewest': <String, Object?>{'newest': <String, Object?>{}},
  'post.trendingTags': <String, Object?>{'tags': <Object>[]},
  'retention.interest.get': <String, Object?>{
    'rows': <Object>[
      for (final (String tag, _) in tags)
        <String, Object?>{
          'scope': 'exact-tag:$tag',
          'kind': 'exact-tag',
          'value': tag,
          'subscribed': true,
          'updatedAt': 1,
          'lastActivity': 1,
        },
    ],
  },
};

Future<SemanticsHandle> _pump(
  WidgetTester tester,
  Map<String, Map<String, Object?>> responses,
) async {
  // The chips' Semantics labels are part of the contract (an unlabeled
  // chip is the npub-wall tell); the semantics tree must be on for the
  // widget-property assertions to see them. The caller disposes the
  // handle at its body's end — the harness's teardown ordering races
  // the binding's own handle check.
  final SemanticsHandle semantics = tester.ensureSemantics();
  SharedPreferences.setMockInitialValues(<String, Object>{});
  await tester.binding.setSurfaceSize(const Size(400, 1400));
  addTearDown(() => tester.binding.setSurfaceSize(null));
  await pumpLocalizedApp(tester, const FeedScreen(), responses: responses);
  // Bounded pumps: the feed holds live providers (a spinner among
  // them), so pumpAndSettle would hang.
  for (int i = 0; i < 10; i++) {
    await tester.pump(const Duration(milliseconds: 100));
  }
  return semantics;
}

void main() {
  testWidgets('the strip lists subscribed tags busiest first with counts', (
    WidgetTester tester,
  ) async {
    final SemanticsHandle semantics = await _pump(
      tester,
      _responses(
        tags: const <(String, int)>[('rust', 2), ('go', 1), ('compilers', 0)],
      ),
    );

    // The block names itself (a chip wall without a label reads as
    // content, not wayfinding).
    expect(find.text('YOUR TAGS'), findsOneWidget);
    // Busiest first: rust (2 held posts in this seeding) leads, go (1)
    // next, compilers (0) last.
    final Rect rust = tester.getRect(find.text('#rust'));
    final Rect go = tester.getRect(find.text('#go'));
    final Rect compilers = tester.getRect(find.text('#compilers'));
    expect(rust.left, lessThan(go.left), reason: 'busiest tag leads the row');
    expect(go.left, lessThan(compilers.left));
    // The counts ride the chips, 0–99 (the cap is asserted in the
    // widget's own unit: value > 99 -> '99+').
    expect(find.text('2'), findsOneWidget);
    expect(find.text('1'), findsOneWidget);
    expect(find.text('0'), findsOneWidget);
    // Every chip is a tap target (wayfinding, not decoration): the
    // chip's Semantics names the tag and its count for a screen
    // reader. Widget-level: the framework merges nodes under the
    // strip, so the tree-level label finder misses here.
    Finder labeled(String needle) => find.byWidgetPredicate(
      (Widget w) =>
          w is Semantics && (w.properties.label ?? '').contains(needle),
    );
    expect(labeled('#rust (2 posts)'), findsOneWidget);
    expect(labeled('#go (1 posts)'), findsOneWidget);
    semantics.dispose();
  });

  testWidgets('the strip caps at eight chips and names the rest', (
    WidgetTester tester,
  ) async {
    final SemanticsHandle semantics = await _pump(
      tester,
      _responses(
        tags: <(String, int)>[for (int i = 0; i < 11; i++) ('tag$i', 11 - i)],
      ),
    );

    for (int i = 0; i < SubscribedTagsStrip.maxShown; i++) {
      expect(find.text('#tag$i'), findsOneWidget);
    }
    expect(find.text('#tag8'), findsNothing);
    expect(find.text('+3 more'), findsOneWidget);
    semantics.dispose();
  });

  testWidgets('an empty subscribed set renders the config door line', (
    WidgetTester tester,
  ) async {
    final SemanticsHandle semantics = await _pump(
      tester,
      _responses(tags: const <(String, int)>[]),
    );

    expect(
      find.text('Subscribe to tags and they surface here, busiest first.'),
      findsOneWidget,
    );
    expect(find.byType(SubscribedTagsStrip), findsOneWidget);
    semantics.dispose();
  });
}
