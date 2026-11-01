// relays-as-trackers ticket 10's UI half: the author-row mark on the post
// card. The pins here are the three shapes the claim can take, because a
// mark that means "this author's posts can come from them directly" must be
// load-bearing in both directions:
//
//   - announced + in the book: the mark renders next to the nickname, and
//     the visible copy (the tooltip) says what the glyph repeats - on the
//     doctrine's rule that meaning never rides on a small accent dot alone;
//   - not in the book: exactly nothing changes, pixel claim included - there
//     is no negative form of this mark;
//   - the engine never answered: same nothing (the positive-only rule,
//     pinned at the provider in peer_book_provider_test and re-pinned here
//     at the tile, because the tile is what a card actually shows).
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/twitter/widgets/twitter_post_card.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';

import 'localized_app_harness.dart';

const String _markCopy =
    'This author runs hyfae; their posts can be fetched from them directly.';

Post _post() {
  return Post(
    id: 'post1',
    author: const Profile(pubkey: 'authorpk', nickname: 'author'),
    content: 'a post from an author who may or may not run hyfae',
    timestamp: DateTime.now(),
  );
}

Future<void> _pumpCard(
  WidgetTester tester, {
  Map<String, Map<String, Object?>>? responses,
}) async {
  await pumpLocalizedApp(
    tester,
    Scaffold(
      body: ListView(children: <Widget>[TwitterPostCard(post: _post())]),
    ),
    responses: responses,
  );
}

void main() {
  testWidgets('an author in the peer book wears the mark, and the mark says '
      'what it means', (WidgetTester tester) async {
    await _pumpCard(
      tester,
      responses: <String, Map<String, Object?>>{
        'net.peers': <String, Object?>{
          'peers': <Object?>[
            {'peer': 'authorpk', 'transport': 'webrtc', 'addr': 'wss://hub'},
          ],
        },
      },
    );
    await tester.pumpAndSettle();

    expect(
      find.byIcon(Icons.hub_outlined),
      findsOneWidget,
      reason: 'a positive claim renders once, next to the nickname',
    );
    // The meaning sits on words, not on the small accent dot (the
    // doctrine's subscriptions-dot rule): the tooltip is the copy channel.
    expect(find.byTooltip(_markCopy), findsOneWidget);
  });

  testWidgets('an author absent from the book renders no mark', (
    WidgetTester tester,
  ) async {
    await _pumpCard(
      tester,
      responses: <String, Map<String, Object?>>{
        'net.peers': <String, Object?>{'peers': <Object?>[]},
      },
    );
    await tester.pumpAndSettle();

    expect(find.byIcon(Icons.hub_outlined), findsNothing);
    // The nickname itself still renders - absence of the mark must not
    // restructure the row.
    expect(find.text('author'), findsOneWidget);
  });

  testWidgets('an engine that never answers renders no mark either', (
    WidgetTester tester,
  ) async {
    // No fixture: the mock acks, the provider errors, the card must not
    // turn "could not check" into either a claim or an error state.
    await _pumpCard(tester);
    await tester.pumpAndSettle();

    expect(find.byIcon(Icons.hub_outlined), findsNothing);
    expect(find.text('author'), findsOneWidget);
  });
}
