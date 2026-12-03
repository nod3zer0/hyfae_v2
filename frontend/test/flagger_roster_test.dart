import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/profile/profile_screen.dart';
import 'package:frontend/modules/settings/flagger_detail_screen.dart';
import 'package:frontend/modules/settings/flagger_roster_screen.dart';
import 'package:frontend/shared/theme/hyfae_tokens.dart';
import 'package:frontend/shared/providers/standing_roles_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

const String _labeler =
    'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';

Map<String, Object?> _rosterItem({
  List<String> excludedTags = const <String>[],
}) {
  return <String, Object?>{
    'labelerPubkey': _labeler,
    'overallTrust': 0.8,
    'flagTrust': 0.6,
    'postFlags': <String, Object?>{'held': 2, 'trusted': 1},
    'personFlags': <String, Object?>{'held': 1, 'trusted': 0},
    'mediaFlags': <String, Object?>{'held': 0, 'trusted': 0},
    'actingPostFlags': 1,
    'excludedTags': excludedTags,
  };
}

Map<String, Object?> _detail({List<String> excludedTags = const <String>[]}) {
  return <String, Object?>{
    'labelerPubkey': _labeler,
    'overallTrust': 0.8,
    'flagTrust': 0.6,
    'excludedTags': excludedTags,
    'actingIncomplete': true,
    'flags': <Object>[
      <String, Object?>{
        'kind': 'post',
        'targetId': 'post-1',
        'namespace': 'ugc',
        'value': 'misleading',
        'reason': 'The source does not support this claim.',
        'createdAt': 200,
        'viewerVote': true,
        'acting': true,
        'effect': 'hide',
        'weight': 0.4,
      },
      <String, Object?>{
        'kind': 'person',
        'targetId': 'person-1',
        'namespace': 'ugc',
        'value': 'harassment',
        'reason': '',
        'createdAt': 100,
        'viewerVote': false,
        'acting': false,
        'effect': 'excluded',
        'weight': 0,
      },
      <String, Object?>{
        'kind': 'media',
        'targetId': 'media-1',
        'namespace': 'ugc',
        'value': 'graphic',
        'reason': '',
        'createdAt': 50,
        'acting': false,
        'effect': '',
        'weight': 0,
      },
    ],
  };
}

void main() {
  testWidgets('roster renders standing, impact, and role picker state', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const FlaggerRosterScreen(),
      appTheme: true,
      responses: <String, Map<String, Object?>>{
        'moderation.flaggerRoster': <String, Object?>{
          'items': <Object>[_rosterItem()],
          'actingIncomplete': false,
        },
      },
    );
    await tester.pumpAndSettle();

    expect(find.text('Flagging influence'), findsOneWidget);
    expect(find.text('overall trust 0.80'), findsOneWidget);
    expect(find.text('flagging standing 0.60'), findsOneWidget);
    expect(find.text('Acting on your view'), findsOneWidget);
    // The tri-state role picker (moderation-standing ticket 06): a
    // standard flagger — no vouch, no exclusion — selects the middle
    // segment, and the row names the role in words beside the picker.
    final SegmentedButton<FlaggerRole> picker = tester.widget(
      find.byKey(const ValueKey<String>('flagger-role-$_labeler')),
    );
    expect(picker.selected, <FlaggerRole>{FlaggerRole.standard});
    // The word appears twice on a standard row: the selected segment's
    // label and the role line under the trust summary.
    expect(find.text('Standard'), findsNWidgets(2));
  });

  testWidgets('role picker sends vouch and exclusion writes', (
    WidgetTester tester,
  ) async {
    final requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const FlaggerRosterScreen(),
      appTheme: true,
      responses: <String, Map<String, Object?>>{
        'moderation.flaggerRoster': <String, Object?>{
          'items': <Object>[_rosterItem()],
          'actingIncomplete': false,
        },
        'moderation.flaggerPolicy.get': <String, Object?>{
          'excluded': <String>[],
        },
        'moderation.setVouches': <String, Object?>{
          'pubkeys': <String>[_labeler],
          'published': true,
        },
        'moderation.flaggerPolicy.set': <String, Object?>{
          'excluded': <String>[_labeler],
        },
      },
      onSend: requests.add,
    );
    await tester.pumpAndSettle();

    // Vouch: the published judgment, one write.
    await tester.tap(find.text('Vouched'));
    await tester.pumpAndSettle();
    final vouch = requests.singleWhere(
      (request) => request.operation == 'setVouches',
    );
    expect(vouch.payload, <String, Object?>{
      'pubkeys': <String>[_labeler],
    });
    expect(find.text('Vouched'), findsWidgets);

    // Exclude: the private switch, two writes — retract the vouch
    // first (whole-set replace with the key removed), then set the
    // policy.
    await tester.tap(find.text('Excluded').last);
    await tester.pumpAndSettle();
    final retract = requests.where(
      (request) => request.operation == 'setVouches',
    );
    expect(retract.last.payload, <String, Object?>{'pubkeys': <String>[]});
    final policy = requests.singleWhere(
      (request) => request.operation == 'flaggerPolicy.set',
    );
    expect(policy.payload, <String, Object?>{
      'excluded': <String>[_labeler],
    });
    expect(find.text('Excluded'), findsWidgets);
  });

  testWidgets('expansion exposes only known scopes and tag writes reconcile', (
    WidgetTester tester,
  ) async {
    final requests = <EngineRequest>[];
    final roster = <String, Object?>{
      'items': <Object>[
        _rosterItem(excludedTags: <String>['mycology']),
      ],
      'actingIncomplete': false,
    };
    await pumpLocalizedApp(
      tester,
      const FlaggerRosterScreen(),
      appTheme: true,
      responses: <String, Map<String, Object?>>{
        'moderation.flaggerRoster': roster,
        'moderation.setFlaggerExclusion': <String, Object?>{
          'tags': <String>['taxonomy'],
        },
      },
      onSend: (request) {
        requests.add(request);
        if (request.operation == 'setFlaggerExclusion') {
          roster['items'] = <Object>[
            _rosterItem(excludedTags: <String>['taxonomy']),
          ];
        }
      },
    );
    await tester.pumpAndSettle();

    await tester.tap(find.byIcon(Icons.expand_more).first);
    await tester.pumpAndSettle();

    expect(find.text('Influence in #mycology'), findsOneWidget);
    expect(find.text('Influence in #taxonomy'), findsNothing);
    await tester.tap(
      find.byKey(const ValueKey<String>('flagger-scope-$_labeler-mycology')),
    );
    await tester.pumpAndSettle();

    final write = requests.singleWhere(
      (request) => request.operation == 'setFlaggerExclusion',
    );
    expect(write.payload, <String, Object?>{
      'labeler': _labeler,
      'tag': 'mycology',
      'excluded': false,
    });
    expect(find.text('Influence in #mycology'), findsNothing);
    expect(find.text('Influence in #taxonomy'), findsOneWidget);
  });

  testWidgets('detail renders every effect, vote, and honest incomplete note', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const FlaggerDetailScreen(labeler: _labeler),
      appTheme: true,
      responses: <String, Map<String, Object?>>{
        'moderation.flaggerDetail': _detail(),
        'moderation.flaggerRoster': <String, Object?>{
          'items': <Object>[],
          'actingIncomplete': false,
        },
      },
    );
    await tester.pumpAndSettle();

    expect(find.text('Flagger details'), findsOneWidget);
    expect(find.text('Hidden'), findsOneWidget);
    expect(find.text('Excluded by your settings'), findsOneWidget);
    expect(find.text('No effect'), findsOneWidget);
    expect(find.text('Your vote: agree'), findsOneWidget);
    expect(find.text('Your vote: disagree'), findsOneWidget);
    expect(find.text('Your vote: none'), findsOneWidget);
    expect(find.textContaining('may be incomplete'), findsOneWidget);
    final Text reason = tester.widget(
      find.text('The source does not support this claim.'),
    );
    expect(reason.maxLines, 2);
    expect(reason.style?.color, HyfaeTokens.textSecondary);
  });

  testWidgets('profile Moderation tab embeds the shared detail body', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const ProfileScreen(authorPubkey: _labeler),
      appTheme: true,
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'success': true,
          'pubkey': 'local-user',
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
        'moderation.flaggerDetail': _detail(),
        'moderation.flaggerRoster': <String, Object?>{
          'items': <Object>[],
          'actingIncomplete': false,
        },
      },
    );
    await tester.pumpAndSettle(const Duration(seconds: 1));

    expect(find.text('Moderation'), findsOneWidget);
    await tester.tap(find.text('Moderation'));
    await tester.pumpAndSettle();
    expect(find.text('Hidden'), findsOneWidget);
    // The Moderation tab embeds the shared detail body; the role
    // picker itself is the roster screen's (pinned by the tests
    // above).
    expect(
      find.byKey(const ValueKey<String>('flagger-role-$_labeler')),
      findsNothing,
    );
  });
}
