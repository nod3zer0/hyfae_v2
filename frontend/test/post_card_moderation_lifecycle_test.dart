import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/twitter/widgets/twitter_post_card.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

Post _post() {
  return Post(
    id: 'post1',
    author: const Profile(pubkey: 'authorpk', nickname: 'author'),
    content: 'a contested post',
    timestamp: DateTime.now(),
  );
}

Map<String, Object?> _labels({required bool agree, required double tally}) {
  return <String, Object?>{
    'trusted': <Object>[
      <String, Object?>{
        'PostID': 'post1',
        'LabelerPubkey': 'flaggerpk',
        'Namespace': 'ugc',
        'Value': 'misinformation',
        'Reason': '',
        'CreatedAt': 1,
        'flaggerTrust': 0.6,
        'weight': agree ? 0.6 : 0.5,
        'voteEligible': true,
        'viewerVote': agree,
      },
      // Agreeing also writes the viewer's own kind:1985 label. It remains
      // after dissent; it is not a second verdict the viewer can vote on.
      <String, Object?>{
        'PostID': 'post1',
        'LabelerPubkey': 'viewerpk',
        'Namespace': 'ugc',
        'Value': 'misinformation',
        'Reason': 'applied by agree vote',
        'CreatedAt': 2,
        'flaggerTrust': 1,
        'weight': 1,
        'voteEligible': false,
      },
    ],
    'untrusted': <Object>[],
    'applied': <Object>[
      <String, Object?>{
        'namespace': 'ugc',
        'value': 'misinformation',
        'tally': tally,
        'flagCount': 2,
        'selfLabel': false,
      },
    ],
    'prompt': <Object>[],
    'effectsEnabled': true,
  };
}

void main() {
  testWidgets(
    'an applied agreed flag exposes persisted disagree and agree reversals',
    (WidgetTester tester) async {
      // The card tier reads labels through the page batch (the sweep's
      // ticket 11): one postLabelsBatch answer feeds every card; the
      // sheet's vote refreshes keep going through the per-post op below.
      final Map<String, Map<String, Object?>> responses =
          <String, Map<String, Object?>>{
            'moderation.postLabels': _labels(agree: true, tally: 0.7),
            'moderation.postLabelsBatch': <String, Object?>{
              'posts': <Object>[
                <String, Object?>{
                  'postId': 'post1',
                  'applied': _labels(agree: true, tally: 0.7)['applied'],
                  'prompt': _labels(agree: true, tally: 0.7)['prompt'],
                },
              ],
              'effectsEnabled': true,
            },
          };
      final List<EngineRequest> votes = <EngineRequest>[];
      int labelReads = 0;

      await pumpLocalizedApp(
        tester,
        Scaffold(
          body: ListView(children: <Widget>[TwitterPostCard(post: _post())]),
        ),
        responses: responses,
        onSend: (EngineRequest request) {
          if (request.module == 'moderation' &&
              request.operation == 'postLabels') {
            labelReads++;
          }
          if (request.module != 'moderation' || request.operation != 'vote') {
            return;
          }
          votes.add(request);
          final bool agree = request.payload['agree']! as bool;
          // Model the engine committing and delivering the signed verdict
          // before the provider's invalidation performs its next read.
          responses['moderation.postLabels'] = _labels(
            agree: agree,
            tally: agree ? 0.7 : 0.62,
          );
        },
      );
      await tester.pumpAndSettle();

      SegmentedButton<bool> voteButtons() => tester
          .widget<SegmentedButton<bool>>(find.byType(SegmentedButton<bool>));

      expect(find.text('Agree'), findsNothing);
      await tester.tap(find.text('misinformation'));
      await tester.pumpAndSettle();

      expect(find.text('misinformation flag'), findsOneWidget);
      expect(voteButtons().selected, <bool>{true});
      expect(voteButtons().onSelectionChanged, isNotNull);
      expect(find.text('Current label tally 0.70'), findsOneWidget);

      await tester.tap(find.text('Disagree'));
      await tester.pumpAndSettle();

      expect(voteButtons().selected, <bool>{false});
      expect(find.text('Current label tally 0.62'), findsOneWidget);

      await tester.tap(find.text('Agree'));
      await tester.pumpAndSettle();

      expect(voteButtons().selected, <bool>{true});
      expect(find.text('Current label tally 0.70'), findsOneWidget);
      expect(labelReads, greaterThanOrEqualTo(3));

      await tester.tap(find.byTooltip('Close'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('misinformation'));
      await tester.pumpAndSettle();

      expect(
        voteButtons().selected,
        <bool>{true},
        reason:
            'reopening must reread delivered state, not reset a local toggle',
      );
      expect(votes, hasLength(2));
      expect(votes[0].payload, <String, Object?>{
        'postId': 'post1',
        'labeler': 'flaggerpk',
        'namespace': 'ugc',
        'value': 'misinformation',
        'agree': false,
      });
      expect(votes[1].payload, <String, Object?>{
        'postId': 'post1',
        'labeler': 'flaggerpk',
        'namespace': 'ugc',
        'value': 'misinformation',
        'agree': true,
      });
    },
  );
}
