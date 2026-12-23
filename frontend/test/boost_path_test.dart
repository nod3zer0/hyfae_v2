import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/widgets/post_card.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';
import 'package:frontend/shared/theme/app_theme.dart';
import 'package:frontend/shared/widgets/compass_grid.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

// The boost path (feed-integrity ticket 06 + the owner's forced-compass
// call): the quote sheet's Boost button must reach the post.repost op
// and the sheet must close — and the sheet's compass is the required
// act: Boost and Quote stay disabled until the marker is placed, so an
// opinion always rides the submit (the "auto-rates with no opinion"
// report fixed at the source; Boost itself is never removed).
void main() {
  testWidgets('boost with a placed marker reaches post.repost and rates', (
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
        'rating.rate': <String, Object?>{'updatedTrust': <String, Object?>{}},
        'post.repost': <String, Object?>{
          'repost': <String, Object?>{'repostEventId': 'boost-1'},
          'published': true,
        },
      },
      onSend: (EngineRequest request) {
        requests.add(request);
      },
    );
    await tester.pumpAndSettle();

    await tester.tap(find.byIcon(Icons.repeat));
    await tester.pumpAndSettle();

    // The sheet is open: Boost visible but DISABLED — the compass has
    // no placed marker yet. The disabled label renders through the
    // disabled-color blend (onSurface at 38% opacity), not the text
    // tier: the color is the assertion.
    expect(find.text('Boost'), findsOneWidget);
    final RichText disabledText = tester.widget<RichText>(
      find
          .descendant(of: find.text('Boost'), matching: find.byType(RichText))
          .first,
    );
    expect(
      disabledText.text.style?.color,
      isNot(HyfaeColors.text),
      reason: 'Boost must render disabled before the marker is placed',
    );

    // Place the marker: a tap on the grid, not a drag — the sheet is a
    // vertical scrollable and a drag gets claimed by the scroll; the
    // compass's own onTapDown takes the position and moves the marker
    // just the same (the composer's test learned this first).
    final Offset center = tester.getCenter(find.byType(CompassGrid));
    await tester.tapAt(center + const Offset(30, -30));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Boost'), warnIfMissed: false);
    await tester.pumpAndSettle();

    final reposts = requests
        .where(
          (EngineRequest r) => r.module == 'post' && r.operation == 'repost',
        )
        .toList();
    expect(reposts, hasLength(1), reason: 'Boost must reach post.repost');
    expect(_payload(reposts.single)['postId'], 'post-1');
    // The sheet closed after submit (Navigator.pop before the call), and
    // the target card now carries the confirmed delivery state.
    expect(find.text('Boost'), findsNothing);
    expect(find.text('Sent'), findsOneWidget);
    // The placed marker IS the opinion: one implicit rating, agreeing
    // and above-neutral quality — never the (0, 0) resting coordinate.
    final rates = requests
        .where((EngineRequest r) => r.module == 'rating')
        .toList();
    expect(
      rates,
      hasLength(1),
      reason: 'the forced compass must rate on submit',
    );
    final Map<String, dynamic> ratePayload = _payload(rates.single);
    expect((ratePayload['agreement'] as num).toDouble(), greaterThan(0));
    expect((ratePayload['quality'] as num).toDouble(), greaterThan(0.5));
  });

  testWidgets(
    'a placed compass rates; an unplaced one keeps the buttons dead',
    (WidgetTester tester) async {
      final List<EngineRequest> requests = <EngineRequest>[];
      await pumpLocalizedApp(
        tester,
        Scaffold(
          body: PostCard(
            post: Post(
              id: 'post-touch',
              author: const Profile(
                pubkey: 'author-pubkey',
                nickname: 'Author',
              ),
              content: 'A post worth boosting',
              timestamp: DateTime.utc(2026),
              tags: const <String>['author-tag'],
            ),
          ),
        ),
        responses: <String, Map<String, Object?>>{
          'profile.get': <String, Object?>{'name': 'Author'},
          'moderation.getEffects': <String, Object?>{'enabled': true},
          'rating.rate': <String, Object?>{'updatedTrust': <String, Object?>{}},
        },
        onSend: requests.add,
      );
      await tester.pumpAndSettle();

      await tester.tap(find.byIcon(Icons.repeat));
      await tester.pumpAndSettle();

      // No marker placed: tapping the disabled Boost must reach nothing —
      // no repost, no rating. The disabled control refuses the tap (this
      // is the regression that let the old open-toggle path store
      // agreement 0 / quality 0.5 as a non-opinion). The card's ambient
      // post reads (getContext, label batches) fire regardless and are
      // not the subject; the repost op is.
      await tester.tap(find.text('Boost'), warnIfMissed: false);
      await tester.pumpAndSettle();
      expect(
        requests.where(
          (EngineRequest r) => r.module == 'post' && r.operation == 'repost',
        ),
        isEmpty,
        reason: 'a disabled Boost must not reach the wire',
      );
      expect(
        requests.where((EngineRequest r) => r.module == 'rating'),
        isEmpty,
        reason: 'a non-opinion must never be stored',
      );
    },
  );
}

Map<String, dynamic> _payload(EngineRequest request) {
  final Object payload = request.payload;
  return payload is String
      ? (const JsonDecoder().convert(payload) as Map).cast<String, dynamic>()
      : (payload as Map).cast<String, dynamic>();
}
