import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/widgets/post_card.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';
import 'package:frontend/shared/widgets/compass_grid.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

// The boost path (moderation-standing successor, owner report "boost
// without quoting is not working"): the quote sheet's Boost button must
// reach the post.repost op and the sheet must close; the op's success is
// what the backend tests pin (TestPost_RepostPublishesWrappedKind6...),
// this pins the frontend half — the button wired at all.
void main() {
  testWidgets('boost button reaches post.repost and closes the sheet', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: PostCard(
          post: Post(
            id: 'post-1',
            author: const Profile(pubkey: 'author-pubkey', nickname: 'Author'),
            content: 'A post worth boosting',
            timestamp: DateTime.utc(2026),
            tags: const <String>['author-tag'],
          ),
        ),
      ),
      responses: <String, Map<String, Object?>>{
        'profile.get': <String, Object?>{'name': 'Author'},
        'moderation.getEffects': <String, Object?>{'enabled': true},
      },
      onSend: (EngineRequest request) {
        requests.add(request);
        if ('${request.module}.${request.operation}' == 'post.repost') {
          // The op answers the stored row shape; the sheet reads
          // payload['published'] for the user-facing outcome.
        }
      },
    );
    await tester.pumpAndSettle();

    await tester.tap(find.byIcon(Icons.repeat));
    await tester.pumpAndSettle();

    // The sheet is open: Boost and Quote-commentary affordances visible.
    expect(find.text('Boost'), findsOneWidget);
    await tester.tap(find.text('Boost'));
    await tester.pumpAndSettle();

    final reposts = requests
        .where(
          (EngineRequest r) =>
              r.module == 'post' && r.operation == 'repost',
        )
        .toList();
    expect(reposts, hasLength(1), reason: 'Boost must reach post.repost');
    expect(_payload(reposts.single)['postId'], 'post-1');
    // The sheet closed after submit (Navigator.pop before the call).
    expect(find.text('Boost'), findsNothing);

    // The untouched compass must NOT have rated: opening the "Rate this
    // post" toggle puts the grid at (0, 0), a coordinate, not an
    // opinion — the auto-rate report. Plain boost below rated nothing.
    final ratings = requests
        .where((EngineRequest r) => r.operation == 'rate')
        .toList();
    expect(ratings, isEmpty,
        reason: 'an untouched compass is not an opinion to store');
  });

  testWidgets(
      'a touched compass rates; an opened-but-untouched one does not', (
    WidgetTester tester,
  ) async {
    // Two runs over the same sheet: toggle open + Boost without
    // touching the grid rates nothing; toggle open + one drag + Boost
    // rates once, with the dragged coordinates.
    Future<List<EngineRequest>> run({required bool touch}) async {
      final List<EngineRequest> requests = <EngineRequest>[];
      await pumpLocalizedApp(
        tester,
        Scaffold(
          body: PostCard(
            post: Post(
              id: 'post-touch',
              author:
                  const Profile(pubkey: 'author-pubkey', nickname: 'Author'),
              content: 'A post worth boosting',
              timestamp: DateTime.utc(2026),
              tags: const <String>['author-tag'],
            ),
          ),
        ),
        responses: <String, Map<String, Object?>>{
          'profile.get': <String, Object?>{'name': 'Author'},
          'moderation.getEffects': <String, Object?>{'enabled': true},
          'rating.rate': <String, Object?>{
            'updatedTrust': <String, Object?>{},
          },
        },
        onSend: requests.add,
      );
      await tester.pumpAndSettle();

      await tester.tap(find.byIcon(Icons.repeat));
      await tester.pumpAndSettle();
      // Open the compass: the grid mounts at (0, 0) and has NOT rated.
      await tester.tap(find.text('Rate this post'));
      await tester.pumpAndSettle();
      if (touch) {
        // A tap on the grid: the marker's first press fires
        // onFirstTouch, the gate's whole subject. A tap, not a drag —
        // the sheet is a vertical scrollable and a drag gets claimed
        // by the scroll; the compass's own onTapDown takes the
        // position and moves the marker just the same (the composer's
        // test learned this first).
        final Offset center = tester.getCenter(find.byType(CompassGrid));
        await tester.tapAt(center + const Offset(30, -30));
        await tester.pumpAndSettle();
      }
      await tester.tap(find.text('Boost'));
      await tester.pumpAndSettle();
      return requests
          .where((EngineRequest r) => r.operation == 'rate')
          .toList();
    }

    final untouched = await run(touch: false);
    expect(untouched, isEmpty,
        reason: 'opening the compass is not rating it');

    final touched = await run(touch: true);
    expect(touched, hasLength(1),
        reason: 'a drag IS the opinion; the implicit rating fires once');
    final payload = _payload(touched.single);
    expect(payload['postId'], 'post-touch');
    final double agreement = (payload['agreement'] as num).toDouble();
    final double quality = (payload['quality'] as num).toDouble();
    // A tap at center+(30,-30) lands in the agree/high-quality
    // quadrant: both axes strictly positive, nothing fabricated at 0.
    expect(agreement, greaterThan(0));
    expect(quality, greaterThan(0.5));
  });
}

Map<String, dynamic> _payload(EngineRequest request) {
  final Object payload = request.payload;
  return payload is String
      ? (const JsonDecoder().convert(payload) as Map).cast<String, dynamic>()
      : (payload as Map).cast<String, dynamic>();
}
