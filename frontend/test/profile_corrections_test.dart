import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/profile/profile_screen.dart';

import 'localized_app_harness.dart';

/// The Corrections tab (live-testing audit): it used to render two
/// hard-coded sample corrections on every profile — invented data with
/// a TODO admitting no backend hook. The own profile now lists this
/// node's real disagreements (rating.history rows with agreement < 0);
/// another author's profile shows the honest empty state, because
/// rating history is first-person only.
void main() {
  const String authorPubkey =
      'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';

  Map<String, Map<String, Object?>> responses(
          {required bool withDisagreement}) =>
      <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'success': true,
          'pubkey': 'localkey',
          'npub': 'npub1localidentity0000000000000000000000',
        },
        'follow.list': <String, Object?>{
          'success': true,
          'pubkeys': <String>[],
        },
        'profile.get': <String, Object?>{
          'success': true,
          'name': '',
          'avatarUrl': '',
        },
        'rating.history': <String, Object?>{
          'ratings': <Object?>[
            <String, Object?>{
              'postId': 'p1',
              'authorPubkey': 'author-key',
              'agreement': -0.7,
              'quality': 0.3,
              'createdAt': 100,
              'excerpt': 'a post this node disagrees with',
              'tags': <String>['myco'],
              'source': 'compass',
            },
            if (withDisagreement)
              <String, Object?>{
                'postId': 'p2',
                'authorPubkey': 'author-key',
                'agreement': 0.8,
                'quality': 0.9,
                'createdAt': 200,
                'excerpt': 'a post this node agrees with',
                'tags': <String>['myco'],
                'source': 'compass',
              },
          ],
        },
      };

  testWidgets(
      'the own profile lists real disagreements from rating.history',
      (WidgetTester tester) async {
    await pumpLocalizedApp(
      tester,
      const ProfileScreen(),
      responses: responses(withDisagreement: true),
    );
    await tester.pumpAndSettle(const Duration(seconds: 1));

    // Open the Corrections tab.
    await tester.tap(find.text('Corrections'));
    await tester.pumpAndSettle();

    // The disagreement renders (excerpt + its tags); the agreed-with
    // post does not.
    expect(find.text('a post this node disagrees with'), findsOneWidget);
    expect(find.text('a post this node agrees with'), findsNothing);
    // '#myco', with the sigil — the row used to print the bare word while the
    // chip above it, the rail and the rating row all wrote `#cultivation`, so
    // the same object appeared on one screen family under two spellings. This
    // assertion was pinned to the old spelling and is the reason it is being
    // updated here rather than the product: what the row renders is now what
    // the rest of the app renders.
    expect(find.text('#myco'), findsOneWidget);
  });

  testWidgets(
      'another author profile shows the honest empty state, no samples',
      (WidgetTester tester) async {
    await pumpLocalizedApp(
      tester,
      ProfileScreen(authorPubkey: authorPubkey),
      responses: responses(withDisagreement: true),
    );
    await tester.pumpAndSettle(const Duration(seconds: 1));

    await tester.tap(find.text('Corrections'));
    await tester.pumpAndSettle();

    // No invented rows and no engine query — the honest empty copy.
    expect(find.text('No corrections shared yet.'), findsOneWidget);
    expect(
        find.text('Breaking: Scientists confirm that chocolate cures all'
            ' diseases.'),
        findsNothing);
  });
}
