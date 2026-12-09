// An open tag slice must say which tag it is.
//
// The screenshot pass photographed the tag slice and found a page of
// posts with NOTHING selected in the rail and no tag named anywhere in
// the chrome. The rail lists the fixed slices only (its `pinnedTags`
// field feeds the Subscriptions chip's tally, not any label), so
// opening a tag from a post card switched the feed underneath a rail
// that still looked like the feed the reader came from: no way to tell
// which tag they were reading, nor even that they were in a slice.
// This pins the identity chip, its label, and the way out.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/modules/feed/feed_screen.dart';
import 'package:frontend/modules/feed/widgets/post_card.dart';

import 'localized_app_harness.dart';

const String _authorPubkey =
    'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';

Map<String, Object?> _postRow(String id, List<String> tags) =>
    <String, Object?>{
      'note': <String, Object?>{
        'ID': id,
        'Content': 'first oyster pins on the coffee-ground block',
        'Tags': tags,
        'lang': 'en',
        'Author': <String, Object?>{
          'Node': <String, Object?>{
            'Pubkey': _authorPubkey,
            'Name': 'Tag Slice Author',
          },
        },
        'Timestamp': '2026-01-01T00:00:00Z',
      },
      'repostCount': 0,
      'repostedBySelf': false,
      'numRaters': 0,
      'avgQuality': 0.5,
      'avgAgreement': 0.5,
    };

/// The rail while [tag] is the slice it reports. Read off the state the
/// rail carries rather than off a widget count: the rail is a private
/// widget, and "is this slice open" is a fact about its inputs.
Finder _railShowingTag(String tag) => find.byWidgetPredicate(
  (Widget w) =>
      w.runtimeType.toString() == '_TagRail' &&
      // ignore: avoid_dynamic_calls
      (w as dynamic).activeTag == tag,
);

/// Bounded pumps, never pumpAndSettle: the feed holds live providers,
/// and a guard that hangs waiting for a live surface to settle is not a
/// guard.
Future<void> _settle(WidgetTester tester) async {
  await tester.pump(const Duration(milliseconds: 400));
  await tester.pump(const Duration(seconds: 1));
}

void main() {
  testWidgets('a tag opened from a post names itself in the rail, and its X '
      'returns to Home', (WidgetTester tester) async {
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'en',
    });
    await tester.binding.setSurfaceSize(const Size(390, 1600));
    await pumpLocalizedApp(
      tester,
      const FeedScreen(),
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'success': true,
          'pubkey': 'localkey',
          'npub': 'npub1localidentity0000000000000000000000',
        },
        'follow.list': <String, Object?>{
          'success': true,
          // Home is the default slice since 76dc79cb: with no follows
          // and no subscriptions its provider fires NO feed request —
          // the cold-start gathering state is the designed empty, and
          // the post cards this test needs to tap would never build.
          // The author is followed so the home authors branch fires
          // post.feed and the seeded rows render.
          'pubkeys': <String>[_authorPubkey],
        },
        'post.feed': <String, Object?>{
          'posts': <Object>[
            _postRow('a', <String>['cultivation']),
            _postRow('b', <String>['identification']),
          ],
        },
        'post.tagCounts': <String, Object?>{
          'counts': <Object>[
            <String, Object?>{'tag': 'cultivation', 'count': 2},
          ],
        },
      },
    );
    await _settle(tester);

    // The rail reports no tag while the reader is in a plain slice, and
    // the title is the app's, not a tag's.
    expect(_railShowingTag('cultivation'), findsNothing);
    expect(find.text('Reading tag'), findsNothing);

    final Finder chip = find.descendant(
      of: find.ancestor(
        of: find.text('#cultivation'),
        matching: find.byType(PostCard),
      ),
      matching: find.text('#cultivation'),
    );
    await tester.tap(chip);
    await _settle(tester);

    expect(
      _railShowingTag('cultivation'),
      findsOneWidget,
      reason: 'the rail must know which slice is open',
    );
    // And the reader must be able to READ it: the chip's label is
    // visible copy in that rail, not just a field behind it.
    expect(
      find.descendant(
        of: _railShowingTag('cultivation'),
        matching: find.text('#cultivation'),
      ),
      findsOneWidget,
      reason: 'the open slice must name its tag on screen',
    );
    // A chip among chips is not an answer to "which tag am I reading" -
    // the pinned app bar carries the same fact at title size, with an
    // overline naming the kind of view.
    expect(
      find.descendant(
        of: find.byType(SliverAppBar),
        matching: find.text('#cultivation'),
      ),
      findsOneWidget,
      reason: 'the chrome that cannot scroll away must name the tag',
    );
    expect(
      find.text('Reading tag'),
      findsOneWidget,
      reason: 'the title must say what kind of view this is',
    );

    // The chip carries its own exit, so "where am I" and "how do I
    // leave" are answerable from the same place.
    await tester.tap(
      find.descendant(
        of: _railShowingTag('cultivation'),
        matching: find.byIcon(Icons.close),
      ),
    );
    await _settle(tester);

    expect(
      _railShowingTag('cultivation'),
      findsNothing,
      reason: 'the chip X must leave the slice, not just look tappable',
    );
    expect(
      find.byType(PostCard),
      findsWidgets,
      reason: 'leaving the slice lands on a feed, not a blank page',
    );
    expect(
      find.descendant(
        of: find.byType(SliverAppBar),
        matching: find.text('hyfae'),
      ),
      findsOneWidget,
      reason: 'leaving the slice must give the title back, not keep the tag',
    );
  });
}
