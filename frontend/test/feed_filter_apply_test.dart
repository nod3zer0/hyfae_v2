import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/twitter/feed_filter_provider.dart';
import 'package:frontend/modules/twitter/widgets/feed_filter_sheet.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';

/// Regression for the user's live report "filter window also does
/// nothing": proves the two halves that must hold for the dials to have
/// a visible effect — Apply pushes the draft into the provider state,
/// and a non-neutral filter measurably changes the order the feed
/// screen would render.
void main() {
  testWidgets('dragging a dial live-applies to the provider the screen watches',
      (tester) async {
    final ProviderContainer container = ProviderContainer();
    addTearDown(container.dispose);

    await tester.pumpWidget(
      UncontrolledProviderScope(
        container: container,
        child: const MaterialApp(home: Scaffold(body: FeedFilterSheet())),
      ),
    );

    expect(container.read(feedFilterProvider).filter.isNeutral, isTrue);

    // Drag the Quality dial up: with live-apply the provider updates as
    // the dial moves — no separate Apply tap exists anymore (the user's
    // report: a two-step apply read as "filter window does nothing").
    final Finder slider = find.byType(Slider).first;
    await tester.drag(slider, const Offset(200, 0));
    await tester.pumpAndSettle();

    final FeedFilter applied = container.read(feedFilterProvider).filter;
    expect(applied.isNeutral, isFalse,
        reason: 'the dial must write straight through to the provider');
    expect(applied.quality, greaterThan(0.5));

    // Reset live-applies too.
    await tester.tap(find.text('Reset'));
    await tester.pumpAndSettle();
    expect(container.read(feedFilterProvider).filter.isNeutral, isTrue,
        reason: 'Reset must also write through, back to neutral');
  });

  test('a quality-up filter reorders unrated vs rated posts', () {
    final Post rated = Post(
      id: 'rated',
      author: const Profile(pubkey: 'a'),
      content: 'rated post',
      timestamp: DateTime.now(),
      wotScore: 5,
    );
    final Post unrated = Post(
      id: 'unrated',
      author: const Profile(pubkey: 'b'),
      content: 'unrated post',
      timestamp: DateTime.now(),
      wotScore: null,
    );

    // Quality dial all the way up: rated posts float above unrated.
    const FeedFilter up = FeedFilter(quality: 1.0);
    expect(up.score(rated, DateTime.now()),
        greaterThan(up.score(unrated, DateTime.now())));

    // Recency dial all the way down with a week between the posts: the
    // fresher one sinks below the older one.
    final Post fresh = Post(
      id: 'fresh',
      author: const Profile(pubkey: 'a'),
      content: 'fresh',
      timestamp: DateTime.now(),
    );
    final Post old = Post(
      id: 'old',
      author: const Profile(pubkey: 'b'),
      content: 'old',
      timestamp: DateTime.now().subtract(const Duration(days: 6)),
    );
    const FeedFilter recencyDown = FeedFilter(recency: 0.0);
    expect(recencyDown.score(old, DateTime.now()),
        greaterThan(recencyDown.score(fresh, DateTime.now())),
        reason: 'recency at 0 demotes fresh posts below stale ones');
  });
}
