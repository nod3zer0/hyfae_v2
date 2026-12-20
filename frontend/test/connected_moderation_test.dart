import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/feed/widgets/moderation_sheet.dart';
import 'package:frontend/modules/moderation/connected_providers.dart';
import 'package:frontend/modules/moderation/curated_list_detail_screen.dart';
import 'package:frontend/modules/moderation/curated_list_editor_sheet.dart';
import 'package:frontend/modules/moderation/label_definition_editor_sheet.dart';
import 'package:frontend/modules/moderation/label_response_sheet.dart';
import 'package:frontend/modules/moderation/network_context_screen.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

const subject =
    'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';
const reporter =
    'b4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';
const selfKey =
    '11c8b3a6f42e5d0a9b7c3e1f5d8a204c6e9b7a3f1d5c8e0b2a4f6d8c0e1a3b57';
const listId = 'list-one';

Map<String, Object?> identityResponse() => {
  'success': true,
  'pubkey': selfKey,
  'npub': 'npub1x8z0pfx0f9uagwh8cn0rd7r9qgs0qal7h29u7rx9qg4x9y0s',
};

Map<String, Object?> reportLabel([String value = 'vatnik']) => {
  'subjectPubkey': subject,
  'labelerPubkey': reporter,
  'namespace': 'ugc',
  'value': value,
  'reason': 'documented coordination',
  'createdAt': 100,
  'eventId': 'report-one',
};

Map<String, Object?> listEntry() => {
  'author': selfKey,
  'listId': listId,
  'reportEventId': 'report-one',
  'subjectPubkey': subject,
  'value': 'vatnik',
  'proposalEventId': 'proposal-one',
  'note': 'reviewed',
  'addedAt': 100,
  'reviewAt': 0,
};

Map<String, Object?> curatedList() => {
  'author': selfKey,
  'listId': listId,
  'name': 'Coordinated manipulation',
  'scope': 'Behavioral coordination, not nationality',
  'policy': 'Require examples',
  'forkedFrom': '',
  'revisionEventId': 'revision-two',
  'updatedAt': 200,
  'entries': [listEntry()],
  'subscription': 'evidence',
};

void main() {
  testWidgets(
    'network context separates direct reports and curator endorsements',
    (tester) async {
      final sent = <EngineRequest>[];
      await pumpLocalizedApp(
        tester,
        const NetworkContextScreen(pubkey: subject),
        responses: {
          'identity.whoami': identityResponse(),
          'moderation.networkContext': {
            'pubkey': subject,
            'firstSeen': 100,
            'followers': [
              {'pubkey': reporter, 'distance': 1},
            ],
            'vouchers': [
              {'pubkey': reporter, 'distance': 1},
            ],
            'observedAttestationCount': 2,
            'trustedAttestationCount': 1,
            'trustedAttesters': [
              {'pubkey': reporter, 'distance': 1},
            ],
            'reports': [
              {
                'label': reportLabel(),
                'trusted': true,
                'agreeVoters': <Object?>[],
                'disagreeVoters': [
                  {'pubkey': subject, 'distance': 0},
                ],
              },
            ],
            'listCitations': [
              {
                'author': selfKey,
                'listId': listId,
                'listName': 'Coordinated manipulation',
                'reportEventId': 'report-one',
                'value': 'vatnik',
                'trustedCurator': true,
                'subscribed': true,
              },
            ],
            'listException': false,
          },
        },
        onSend: sent.add,
      );
      await tester.pumpAndSettle();
      expect(find.text('Direct reports'), findsOneWidget);
      expect(find.text('Curator endorsements'), findsOneWidget);
      expect(
        find.text('List inclusion is curation, not another independent report'),
        findsOneWidget,
      );
      expect(find.text('vatnik'), findsOneWidget);
      expect(find.text('Real-person attestation: 1 trusted / 2 observed'), findsOneWidget);
      expect(find.text('0 agree · 1 disagree'), findsOneWidget);

      await tester.dragUntilVisible(
        find.text('Exclude this account from list effects'),
        find.byType(ListView),
        const Offset(0, -400),
      );
      await tester.tap(find.text('Exclude this account from list effects'));
      await tester.pumpAndSettle();
      final request = sent
          .where(
            (row) =>
                row.module == 'moderation' &&
                row.operation == 'curatedList.exception',
          )
          .lastOrNull;
      expect(request, isNotNull);
      expect(request!.payload['pubkey'], subject);
      expect(request.payload['except'], isTrue);
    },
  );

  testWidgets('curator accepts a proposal and chooses a local list policy', (
    tester,
  ) async {
    final sent = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const CuratedListDetailScreen(
        listRef: CuratedListRef(author: selfKey, listId: listId),
      ),
      responses: {
        'identity.whoami': identityResponse(),
        'moderation.curatedList.get': {
          'list': curatedList(),
          'revisions': [
            {
              'eventId': 'revision-one',
              'parentRevision': '',
              'createdAt': 100,
              'entries': <Object?>[],
            },
            {
              'eventId': 'revision-two',
              'parentRevision': 'revision-one',
              'createdAt': 200,
              'entries': [listEntry()],
            },
          ],
          'proposals': [
            {
              'proposal': {
                'eventId': 'proposal-two',
                'author': reporter,
                'listAuthor': selfKey,
                'listId': listId,
                'reportEventId': 'report-two',
                'subjectPubkey': subject,
                'action': 'add',
                'reason': 'new evidence',
                'createdAt': 300,
              },
            },
          ],
        },
      },
      onSend: sent.add,
    );
    await tester.pumpAndSettle();
    expect(find.text('Coordinated manipulation'), findsOneWidget);
    expect(find.text('1 pending proposal'), findsOneWidget);
    await tester.dragUntilVisible(
      find.text('Accept'),
      find.byType(ListView),
      const Offset(0, -400),
    );
    await tester.drag(find.byType(ListView), const Offset(0, -200));
    await tester.pump();
    await tester.tap(find.text('Accept'));
    await tester.pumpAndSettle();
    final decision = sent
        .where(
          (row) =>
              row.module == 'moderation' &&
              row.operation == 'curatedList.decide',
        )
        .lastOrNull;
    expect(decision, isNotNull);
    expect(decision!.payload['proposalEventId'], 'proposal-two');
    expect(decision.payload['accept'], isTrue);

    await tester.dragUntilVisible(
      find.byType(DropdownButtonFormField<String>),
      find.byType(ListView),
      const Offset(0, 400),
    );
    await tester.tap(find.byType(DropdownButtonFormField<String>));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Collapse').last);
    await tester.pumpAndSettle();
    final subscription = sent
        .where(
          (row) =>
              row.module == 'moderation' &&
              row.operation == 'curatedList.subscribe',
        )
        .lastOrNull;
    expect(subscription, isNotNull);
    expect(subscription!.payload['policy'], 'collapse');
  });

  testWidgets(
    'account report publishes first and proposes the returned report id',
    (tester) async {
      final sent = <EngineRequest>[];
      await pumpLocalizedApp(
        tester,
        const Scaffold(
          body: ModerationSheet(
            subjectPubkey: subject,
            authorNickname: 'Marta',
            proposalList: CuratedListRef(author: selfKey, listId: listId),
          ),
        ),
        responses: {
          'identity.whoami': identityResponse(),
          'moderation.curatedList.index': {
            'items': [curatedList()],
          },
          'moderation.flagPerson': {'label': reportLabel(), 'published': true},
        },
        onSend: sent.add,
      );
      await tester.pumpAndSettle();
      expect(find.text('Propose to 1 list after reporting'), findsOneWidget);
      await tester.tap(find.text('Spam'));
      await tester.pump();
      await tester.enterText(find.byType(TextField).last, 'evidence prose');
      await tester.pump();
      await tester.ensureVisible(find.text('Submit report'));
      await tester.tap(find.text('Submit report'));
      await tester.pumpAndSettle();
      final proposal = sent
          .where(
            (row) =>
                row.module == 'moderation' &&
                row.operation == 'curatedList.propose',
          )
          .lastOrNull;
      expect(proposal, isNotNull);
      expect(proposal!.payload['reportEventId'], 'report-one');
      expect(proposal.payload['listId'], listId);
      expect(proposal.payload['action'], 'add');
    },
  );

  testWidgets(
    'custom label requires tags for tag-scoped effects and saves a definition',
    (tester) async {
      final sent = <EngineRequest>[];
      await pumpLocalizedApp(
        tester,
        const Scaffold(
          body: LabelDefinitionEditorSheet(initialValue: 'vatnik'),
        ),
        responses: {
          'moderation.labelDefinition.save': {
            'definition': {
              'author': selfKey,
              'value': 'vatnik',
              'displayName': 'Coordinated manipulation',
              'description': 'Behavioral coordination',
              'targets': ['person'],
              'evidenceGuidance': 'Show coordination',
              'effect': 'hide_author_tag',
              'tagScopes': ['politics'],
              'revisionEventId': 'definition-one',
              'updatedAt': 100,
            },
            'published': true,
          },
        },
        onSend: sent.add,
      );
      await tester.pumpAndSettle();
      final fields = find.byType(TextField);
      await tester.enterText(fields.at(1), 'Coordinated manipulation');
      await tester.enterText(fields.at(2), 'Behavioral coordination');
      await tester.enterText(fields.at(3), 'Show coordination');
      await tester.ensureVisible(find.byType(DropdownButtonFormField<String>));
      await tester.tap(find.byType(DropdownButtonFormField<String>));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Hide author in selected tags').last);
      await tester.pumpAndSettle();
      final save = find.widgetWithText(FilledButton, 'Save');
      expect(tester.widget<FilledButton>(save).onPressed, isNull);
      await tester.enterText(fields.at(4), 'politics');
      await tester.pump();
      await tester.ensureVisible(save);
      await tester.tap(save);
      await tester.pumpAndSettle();
      final request = sent
          .where(
            (row) =>
                row.module == 'moderation' &&
                row.operation == 'labelDefinition.save',
          )
          .lastOrNull;
      expect(request, isNotNull);
      expect(request!.payload['effect'], 'hide_author_tag');
      expect(request.payload['tagScopes'], ['politics']);
    },
  );

  testWidgets(
    'label response preserves other preferences and writes a scoped override',
    (tester) async {
      final sent = <EngineRequest>[];
      await pumpLocalizedApp(
        tester,
        const Scaffold(
          body: LabelResponseSheet(value: 'vatnik', target: 'person'),
        ),
        responses: {
          'identity.whoami': identityResponse(),
          'moderation.labelDefinition.list': {'items': <Object?>[]},
          'moderation.effectPrefs.get': {
            'prefs': {'spam': 'hide'},
            'scopes': {
              'spam': ['news'],
            },
          },
        },
        onSend: sent.add,
      );
      await tester.pumpAndSettle();
      await tester.ensureVisible(find.byType(DropdownButtonFormField<String>));
      await tester.tap(find.byType(DropdownButtonFormField<String>));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Collapse').last);
      await tester.pumpAndSettle();
      await tester.enterText(find.byType(TextField), 'politics');
      await tester.tap(find.text('Save'));
      await tester.pumpAndSettle();
      final request = sent
          .where(
            (row) =>
                row.module == 'moderation' &&
                row.operation == 'effectPrefs.set',
          )
          .lastOrNull;
      expect(request, isNotNull);
      expect(request!.payload['prefs'], {'spam': 'hide', 'vatnik': 'collapse'});
      expect(request.payload['scopes'], {
        'spam': ['news'],
        'vatnik': ['politics'],
      });
    },
  );

  testWidgets('curated list editor enables save after a valid name', (
    tester,
  ) async {
    final sent = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const Scaffold(body: CuratedListEditorSheet()),
      responses: {
        'moderation.curatedList.save': {
          'list': curatedList(),
          'published': true,
        },
      },
      onSend: sent.add,
    );
    await tester.pumpAndSettle();
    final save = find.widgetWithText(FilledButton, 'Save');
    expect(tester.widget<FilledButton>(save).onPressed, isNull);
    final fields = find.byType(TextField);
    await tester.enterText(fields.at(0), 'Reviewed manipulation');
    await tester.enterText(fields.at(1), 'Behavioral coordination');
    await tester.enterText(fields.at(2), 'Require examples');
    await tester.pump();
    expect(tester.widget<FilledButton>(save).onPressed, isNotNull);
    await tester.tap(save);
    await tester.pumpAndSettle();
    final request = sent
        .where(
          (row) =>
              row.module == 'moderation' && row.operation == 'curatedList.save',
        )
        .lastOrNull;
    expect(request, isNotNull);
    expect(request!.payload['name'], 'Reviewed manipulation');
    expect(request.payload['scope'], 'Behavioral coordination');
    expect(request.payload['policy'], 'Require examples');
  });
}
