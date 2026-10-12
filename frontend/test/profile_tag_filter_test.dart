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
void main() {
  testWidgets(
      'tapping an expertise chip narrows the author posts to the tag',
      (WidgetTester tester) async {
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
    await tester.pumpAndSettle();

    // Reputation tab (third tab) holds the expertise cloud.
    await tester.tap(find.text('Reputation').last);
    await tester.pumpAndSettle();

    final Finder chip = find.text('#myco');
    expect(chip, findsOneWidget, reason: 'the expertise chip must render');

    await tester.tap(chip);
    await tester.pumpAndSettle();

    // The chip tap must have re-queried the author feed with the tag.
    expect(feedRequests, isNotEmpty,
        reason: 'the posts section must have queried the feed at all');
    final Map<String, Object?> tagged = feedRequests.firstWhere(
      (Map<String, Object?> p) => p['tag'] == 'myco',
      orElse: () => <String, Object?>{},
    );
    expect(tagged, isNotEmpty,
        reason: 'the chip tap must re-query the author feed with the tag');
    expect(tagged['authors'], <String>['author-key']);

    // The filter banner states the narrowed list — visible because the
    // tap also jumped back to the Posts tab, without which the narrowed
    // list is on a tab the user is not looking at.
    expect(find.textContaining('posts in #myco'), findsOneWidget);
    expect(find.text('a tagged post'), findsOneWidget,
        reason: 'the narrowed posts list must render on the Posts tab');

    // Tap-to-toggle clears the filter; the unfiltered feed is restored
    // when the user next returns to the Posts tab (the clear itself
    // stays put — the banner there owns that gesture).
    await tester.tap(find.text('Reputation').last);
    await tester.pumpAndSettle();
    await tester.tap(find.text('#myco'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Posts').last);
    await tester.pumpAndSettle();
    expect(
        feedRequests.any((Map<String, Object?> p) => !p.containsKey('tag')),
        isTrue,
        reason: 'tapping the active chip clears the filter and re-queries');
  });
}
