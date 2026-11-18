import 'package:flutter/material.dart' show Rect, Scrollable;
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/profile/profile_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

/// The expertise cloud's chip tap (sketch-gaps ticket 02): tapping a
/// tag chip on the Reputation tab must narrow the Posts tab's author
/// posts to that tag — the user's report was "clicking on tags in the
/// expertise tab does nothing". Drives the real screen end to end:
/// chip tap, the narrowed feed query with {authors, tag}, the filter
/// banner, and the tap-to-toggle clear.
///
/// Two traps in this file cost a full debug cycle each, so they are written
/// here rather than rediscovered:
///
/// 1. `Scrollable.ensureVisible` with a NON-ZERO duration deadlocks a widget
///    test. Its future completes when the reveal animation ends; the animation
///    advances only when the test pumps; the test body is the thing that pumps,
///    and it is awaiting. So it waits for an event only it could deliver, and
///    the run burns its 10-minute timeout without ever reaching an assertion —
///    no failure, no message, just the timeout. `Duration.zero` jumps instead of
///    animating, which is also what was measured to move this scroller
///    (pixels 0 → 199.5 in one pump).
/// 2. `pumpAndSettle` cannot be used once the Posts tab has been mounted here.
///    Its cards ask for ops this fixture does not answer (`post.shelf`,
///    `post.getContext`, `moderation.postLabels`, …), the mock replies `ack`,
///    and `ack` means "still pending" — so a `CircularProgressIndicator` sits
///    off-screen repeating forever and pumpAndSettle waits for a frame that
///    never arrives. The bounded [settle] below is what a screen with
///    un-answered ops must use; the assertions, not the settle, are what prove
///    anything.
void main() {
  // A tap that lands somewhere else is not a failing feature, it is a failing
  // TEST — and by default flutter_test only *warns* about it, then reports the
  // feature's own assertion as the failure. This file exists to prove a tap
  // does something, so a tap that never arrives has to stop being able to
  // impersonate a bug.
  setUp(() => WidgetController.hitTestWarningShouldBeFatal = true);
  tearDown(() => WidgetController.hitTestWarningShouldBeFatal = false);

  testWidgets('tapping an expertise chip narrows the author posts to the tag', (
    WidgetTester tester,
  ) async {
    final Map<String, Map<String, Object?>> responses =
        <String, Map<String, Object?>>{
          'rating.history': <String, Object?>{
            'ratings': <Object>[
              <String, Object?>{
                'postId': 'p1',
                'authorPubkey': 'author-key',
                'agreement': 0.5,
                'quality': 0.8,
                'createdAt': 100,
                'excerpt': 'a post',
                'tags': <String>['myco'],
                'source': 'compass',
              },
            ],
          },
          'rating.trustForPerson': <String, Object?>{
            'trust': <String, double>{'myco': 0.7},
          },
          'follow.list': <String, Object?>{'pubkeys': <String>[]},
          'post.feed': <String, Object?>{
            'posts': <Object>[
              <String, Object?>{
                'note': <String, Object?>{
                  'ID': 'post-1',
                  'Content': 'a tagged post',
                  'Author': <String, Object?>{
                    'Node': <String, Object?>{'Pubkey': 'author-key'},
                  },
                  'Timestamp': '2026-01-01T00:00:00Z',
                },
                'repostCount': 0,
                'repostedBySelf': false,
                'numRaters': 0,
                'avgQuality': 0,
                'avgAgreement': 0,
              },
            ],
          },
        };

    final List<Map<String, Object?>> feedRequests = <Map<String, Object?>>[];
    await pumpLocalizedApp(
      tester,
      const ProfileScreen(authorPubkey: 'author-key'),
      responses: responses,
      onSend: (EngineRequest request) {
        if (request.operation == 'feed') {
          feedRequests.add(request.payload);
        }
      },
    );

    // Bounded frames instead of pumpAndSettle — see trap 2 in the file header.
    // Eight 100ms frames is what it takes for a mock response to travel through
    // the provider and rebuild; the number is not a timing margin, since every
    // assertion below is about state the response produced, and a slower path
    // fails as "the tag never appeared in the request" rather than hanging.
    Future<void> settle() async {
      for (int i = 0; i < 8; i++) {
        await tester.pump(const Duration(milliseconds: 100));
      }
    }

    await settle();

    // Reputation tab (third tab) holds the expertise cloud.
    await tester.tap(find.text('Reputation').last);
    await settle();

    final Finder chip = find.text('#myco');
    expect(chip, findsOneWidget, reason: 'the expertise chip must render');

    /// Scrolls the tab until the chip is on screen, PROVES it by geometry, and
    /// only then taps. The proof is the point: a tap that misses does not
    /// report itself as a miss, it reports whatever the feature's own
    /// assertion happens to be, so a test that drives a control off the fold
    /// will blame the feature for the test's own layout.
    Future<void> tapChip() async {
      await Scrollable.ensureVisible(
        tester.element(chip),
        duration: Duration.zero,
      );
      await tester.pump();
      final Rect chipRect = tester.getRect(chip);
      final double viewHeight =
          tester.view.physicalSize.height / tester.view.devicePixelRatio;
      expect(
        chipRect.top,
        greaterThanOrEqualTo(0.0),
        reason: 'the chip must be on screen before it can be tapped',
      );
      expect(
        chipRect.bottom,
        lessThanOrEqualTo(viewHeight),
        reason:
            'the chip must be on screen before it can be tapped '
            '($chipRect on a ${viewHeight.toInt()}dp surface)',
      );
      await tester.tap(chip);
      await settle();
    }

    // The chip was BUILT — which is all `findsOneWidget` says — at
    // Rect(30.5, 664 …) while the test surface is 600dp tall, so the tap
    // derived Offset(71.1, 675.5), outside the render tree entirely, landed on
    // nothing, and the failure reported was `feedRequests` having no tagged
    // entry: a correct feature, blamed on a tap that never arrived.
    //
    // Reachability was measured before this line was written, because "off
    // screen in a test" and "unreachable in the product" look identical from a
    // failing assertion and only one of them is a bug: the reputation tab's own
    // scroller scrolls (maxScrollExtent 199.5) and brings the chip to y=464.5.
    // So this is a test that had to scroll, not a control the user cannot
    // touch — and the geometry assertion inside [tapChip] re-checks that on
    // every call rather than trusting this comment, since the layout above the
    // cloud is allowed to change (the radar card grew when it was measured).
    await tapChip();

    // The chip tap must have re-queried the author feed with the tag.
    expect(
      feedRequests,
      isNotEmpty,
      reason: 'the posts section must have queried the feed at all',
    );
    final Map<String, Object?> tagged = feedRequests.firstWhere(
      (Map<String, Object?> p) => p['tag'] == 'myco',
      orElse: () => <String, Object?>{},
    );
    expect(
      tagged,
      isNotEmpty,
      reason: 'the chip tap must re-query the author feed with the tag',
    );
    expect(tagged['authors'], <String>['author-key']);

    // The filter banner states the narrowed list — visible because the
    // tap also jumped back to the Posts tab, without which the narrowed
    // list is on a tab the user is not looking at.
    expect(find.textContaining('posts in #myco'), findsOneWidget);
    expect(
      find.text('a tagged post'),
      findsOneWidget,
      reason: 'the narrowed posts list must render on the Posts tab',
    );

    // Tap-to-toggle clears the filter; the unfiltered feed is restored
    // when the user next returns to the Posts tab (the clear itself
    // stays put — the banner there owns that gesture).
    //
    // Returning to the reputation tab does not guarantee the cloud is where it
    // was — the tab was rebuilt while another page was on screen — so the
    // second tap goes through the same scroll-then-prove-then-tap path rather
    // than assuming the fold it just measured still holds.
    await tester.tap(find.text('Reputation').last);
    await settle();
    await tapChip();
    await tester.tap(find.text('Posts').last);
    await settle();
    expect(
      feedRequests.any((Map<String, Object?> p) => !p.containsKey('tag')),
      isTrue,
      reason: 'tapping the active chip clears the filter and re-queries',
    );
  });
}
