import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/profile/profile_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

/// The profile's person-report surface (block-and-report ticket 02):
/// viewing another user's profile offers Report, which opens the
/// person variant of the report sheet (no tag-block section, no
/// off-topic value) and submits through moderation.flagPerson with the
/// subject pubkey; the trusted person-label badges read through
/// moderation.personFlags.
void main() {
  const String authorPubkey =
      'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';

  Map<String, Map<String, Object?>> baseResponses({
    List<Map<String, Object?>> trusted = const <Map<String, Object?>>[],
    List<Map<String, Object?>> untrusted = const <Map<String, Object?>>[],
  }) {
    final networkReports = <Map<String, Object?>>[
      for (final row in trusted)
        <String, Object?>{
          'label': <String, Object?>{
            'subjectPubkey': row['SubjectPubkey'],
            'labelerPubkey': row['LabelerPubkey'],
            'namespace': row['Namespace'],
            'value': row['Value'],
            'reason': row['Reason'],
            'eventId': 'report-${row['Value']}',
          },
          'trusted': true,
          'agreeVoters': <Object?>[],
          'disagreeVoters': <Object?>[],
        },
      for (final row in untrusted)
        <String, Object?>{
          'label': <String, Object?>{
            'subjectPubkey': row['SubjectPubkey'],
            'labelerPubkey': row['LabelerPubkey'],
            'namespace': row['Namespace'],
            'value': row['Value'],
            'reason': row['Reason'],
            'eventId': 'report-${row['Value']}',
          },
          'trusted': false,
          'agreeVoters': <Object?>[],
          'disagreeVoters': <Object?>[],
        },
    ];
    return <String, Map<String, Object?>>{
      'identity.whoami': <String, Object?>{
        'success': true,
        'pubkey': 'localkey',
        'npub': 'npub1localidentity0000000000000000000000',
      },
      'follow.list': <String, Object?>{'success': true, 'pubkeys': <String>[]},
      'moderation.mutes': <String, Object?>{
        'success': true,
        'pubkeys': <String>[],
      },
      'moderation.personFlags': <String, Object?>{
        'success': true,
        'trusted': trusted,
        'untrusted': untrusted,
      },
      'moderation.networkContext': <String, Object?>{
        'pubkey': authorPubkey,
        'firstSeen': 0,
        'followers': <Object?>[],
        'vouchers': <Object?>[],
        'observedAttestationCount': 0,
        'trustedAttestationCount': 0,
        'trustedAttesters': <Object?>[],
        'reports': networkReports,
        'listCitations': <Object?>[],
        'listException': false,
      },
      'profile.get': <String, Object?>{
        'success': true,
        'name': '',
        'avatarUrl': '',
      },
    };
  }

  Future<List<EngineRequest>> pumpProfile(
    WidgetTester tester, {
    required Map<String, Map<String, Object?>> responses,
  }) async {
    final List<EngineRequest> sent = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      ProfileScreen(authorPubkey: authorPubkey),
      responses: responses,
      onSend: sent.add,
    );
    await tester.pumpAndSettle(const Duration(seconds: 1));
    return sent;
  }

  testWidgets(
    'viewing another user shows Report that opens the person sheet and submits flagPerson',
    (WidgetTester tester) async {
      final List<EngineRequest> sent = await pumpProfile(
        tester,
        responses: baseResponses(),
      );

      // Report lives behind the AppBar kebab now (the body's first
      // rows are the identity warning and follow action), so the kebab opens first —
      // finding the row inside the sheet is what proves the entry
      // still exists.
      expect(find.text('Report'), findsNothing);
      await tester.tap(find.byTooltip('Author actions'));
      await tester.pumpAndSettle(const Duration(seconds: 1));
      expect(find.text('Report'), findsOneWidget);

      await tester.tap(find.text('Report'));
      await tester.pumpAndSettle(const Duration(seconds: 1));

      // The person sheet's title, not the post sheet's.
      expect(find.text('Report person'), findsOneWidget);
      // No tag-block section and no off-topic value in the person
      // vocabulary.
      expect(find.textContaining('Block a tag'), findsNothing);
      expect(find.text('Off-topic'), findsNothing);

      // Pick a reason, write the (now required) prose, submit. The
      // reason is the sheet's LAST text field (the custom value input
      // is the first).
      await tester.tap(find.text('Spam'));
      await tester.pumpAndSettle(const Duration(milliseconds: 300));
      await tester.enterText(find.byType(TextField).last, 'they spam my feed');
      await tester.pumpAndSettle(const Duration(milliseconds: 300));
      await tester.ensureVisible(find.text('Submit report'));
      await tester.tap(find.text('Submit report'));
      await tester.pumpAndSettle(const Duration(seconds: 1));

      final EngineRequest? flag = sent
          .where(
            (EngineRequest r) =>
                r.module == 'moderation' && r.operation == 'flagPerson',
          )
          .lastOrNull;
      expect(flag, isNotNull, reason: 'the submission sent flagPerson');
      expect(flag!.payload['pubkey'], authorPubkey);
      expect(flag.payload['namespace'], 'ugc');
      expect(flag.payload['value'], 'spam');
    },
  );

  testWidgets('the local user\'s own profile shows no report row', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      const ProfileScreen(),
      responses: baseResponses(),
    );
    await tester.pumpAndSettle(const Duration(seconds: 1));

    expect(find.byTooltip('Author actions'), findsNothing);
    expect(find.text('Report'), findsNothing);
  });

  testWidgets(
    'network context summarizes and opens only trusted direct reports',
    (WidgetTester tester) async {
      await pumpProfile(
        tester,
        responses: baseResponses(
          trusted: <Map<String, Object?>>[
            <String, Object?>{
              'SubjectPubkey': authorPubkey,
              'LabelerPubkey': 'trustedfriend',
              'Namespace': 'ugc',
              'Value': 'harassment',
              'Reason': '',
              'flaggerTrust': 0.8,
            },
          ],
          untrusted: <Map<String, Object?>>[
            <String, Object?>{
              'SubjectPubkey': authorPubkey,
              'LabelerPubkey': 'stranger',
              'Namespace': 'ugc',
              'Value': 'spam',
              'Reason': '',
              'flaggerTrust': 0,
            },
          ],
        ),
      );

      expect(find.text('1 direct trusted report'), findsOneWidget);
      expect(
        find.text('spam'),
        findsNothing,
        reason: 'a stranger\'s report about a person never surfaces',
      );
      await tester.tap(find.text('Network context'));
      await tester.pumpAndSettle(const Duration(seconds: 1));
      expect(find.text('harassment'), findsOneWidget);
      expect(find.text('spam'), findsNothing);
    },
  );
}
