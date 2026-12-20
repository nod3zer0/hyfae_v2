import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/circles/circle_create_screen.dart';
import 'package:frontend/modules/circles/circle_detail_screen.dart';
import 'package:frontend/modules/circles/widgets/circle_membership_panel.dart';
import 'package:frontend/modules/feed/compose_screen.dart';
import 'package:frontend/shared/widgets/feed_card_surface.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/shared/widgets/feed_card_header.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:frontend/modules/circles/circle_providers.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'localized_app_harness.dart';

const selfKey =
    'a4311d4f4a2f1c9e8b7d6c5a4e3f2d1c0b9a8f7e6d5c4b3a2918f7e6d5c4b3a2';
const peerKey =
    'bb522e5f5b3f2d0a9c8e7d6b5f4e3d2c1a0b9a8f7e6d5c4b3baaaaaaaaaaaaaa';

Map<String, Object?> accessCircle({
  String visibility = 'private',
  String? selfRole = 'writer',
  bool founderIsSelf = true,
}) => {
  'circleId': 'circle-1',
  'name': 'Access circle',
  'visibility': visibility,
  'publicMailbox': true,
  'outboundSharing': 'public',
  'founder': founderIsSelf ? selfKey : peerKey,
  'members': [
    {
      'pubkey': founderIsSelf ? selfKey : peerKey,
      'role': 'manager',
      'addedSeq': 1,
    },
    if (selfRole != null && !founderIsSelf)
      {'pubkey': selfKey, 'role': selfRole, 'addedSeq': 2},
  ],
  'membershipEpoch': selfRole == null || founderIsSelf ? 1 : 2,
  'keyEpoch': selfRole == null || founderIsSelf ? 1 : 2,
};

Map<String, Object?> accessPost() => {
  'id': 'post-1',
  'groupId': 'circle-1',
  'author': peerKey,
  'body': 'Readable circle post',
  'createdAt': 1700000000,
  'eventId': 'event-1',
  'keyEpoch': 1,
  'tags': ['gardening'],
  'media': <Object>[],
};

Map<String, Map<String, Object?>> accessResponses({
  String visibility = 'private',
  String? selfRole = 'writer',
  bool founderIsSelf = true,
}) => {
  'circle.list': {
    'circles': [
      accessCircle(
        visibility: visibility,
        selfRole: selfRole,
        founderIsSelf: founderIsSelf,
      ),
    ],
  },
  'circle.feed': {
    'posts': [accessPost()],
  },
  'circle.membershipState': {'invitations': <Object>[], 'requests': <Object>[]},
  'identity.whoami': {'pubkey': selfKey, 'npub': 'npub1self'},
  'sync.list': {'records': <Object>[], 'conflicts': <Object>[]},
  'post.suggestTags': {'suggestions': <Object>[]},
};

void main() {
  setUp(() => SharedPreferences.setMockInitialValues(<String, Object>{}));

  test('trusted candidate provider unions multiple tags', () async {
    final engine = MockHyfaeEngine(
      responses: {
        'rendezvous.people.activeInTag': {
          'people': [
            {
              'pubkey': peerKey,
              'name': 'Bob',
              'avatarUrl': '',
              'score': 0.8,
              'serves': true,
              'lastSeen': 1,
            },
          ],
        },
        'rating.trustForPerson': {
          'trust': {'gardening': 0.2, 'bees': 0.8},
        },
      },
    );
    await engine.initialize();
    addTearDown(engine.shutdown);
    final container = ProviderContainer(
      overrides: [engineProvider.overrideWithValue(engine)],
    );
    addTearDown(container.dispose);
    final result = await container.read(
      trustedCandidatesProvider(
        TrustedPeopleQuery(tags: ['gardening', 'bees'], minimumTrust: 0.5),
      ).future,
    );
    expect(result, hasLength(1));
    expect(result.single.person.pubkey, peerKey);
    expect(result.single.trust, 0.8);
  });

  testWidgets('public creation sends visibility and consensual invites', (
    tester,
  ) async {
    final requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const CircleCreateScreen(),
      responses: {
        ...accessResponses(),
        'circle.create': {'circle': accessCircle(visibility: 'public')},
        'search.query': {
          'people': [
            {'pubkey': peerKey, 'name': 'Bob', 'avatarUrl': ''},
          ],
        },
      },
      onSend: requests.add,
    );
    await tester.enterText(find.byType(TextField).first, 'Public readers');
    await tester.tap(find.text('Members only'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Everyone (public)'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Add person'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField).last, 'bob');
    await tester.pump(const Duration(milliseconds: 400));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Bob').last);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Create circle'));
    await tester.pumpAndSettle();

    final create = requests.singleWhere(
      (request) => request.module == 'circle' && request.operation == 'create',
    );
    expect(create.payload['visibility'], 'public');
    expect(create.payload['invites'], [
      {'pubkey': peerKey, 'role': 'writer'},
    ]);
  });

  testWidgets('membership panel accepts invitations and approves requests', (
    tester,
  ) async {
    final requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const CircleMembershipPanel(),
      responses: {
        ...accessResponses(),
        'circle.membershipState': {
          'invitations': [
            {
              'inviteId': 'invite-1',
              'circleId': 'circle-1',
              'circleName': 'Access circle',
              'visibility': 'private',
              'inviter': peerKey,
              'invitee': selfKey,
              'role': 'writer',
              'status': 'pending',
              'createdAt': 1,
              'updatedAt': 1,
            },
          ],
          'requests': [
            {
              'requestId': 'request-1',
              'circleId': 'circle-1',
              'circleName': 'Access circle',
              'requester': peerKey,
              'role': 'writer',
              'message': '',
              'status': 'pending',
              'createdAt': 1,
              'updatedAt': 1,
            },
          ],
        },
        'circle.respondInvitation': {
          'inviteId': 'invite-1',
          'status': 'accepted',
        },
        'circle.reviewMembershipRequest': {
          'requestId': 'request-1',
          'status': 'completed',
        },
      },
      onSend: requests.add,
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('Accept'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Approve'));
    await tester.pumpAndSettle();

    final accept = requests.singleWhere(
      (request) => request.operation == 'respondInvitation',
    );
    expect(accept.payload['accept'], isTrue);
    final approve = requests.singleWhere(
      (request) => request.operation == 'reviewMembershipRequest',
    );
    expect(approve.payload['accept'], isTrue);
    expect(approve.payload['role'], 'writer');
  });

  testWidgets(
    'public nonmember reads and requests participation without composer',
    (tester) async {
      final requests = <EngineRequest>[];
      await pumpLocalizedApp(
        tester,
        const CircleDetailScreen(circleId: 'circle-1'),
        responses: accessResponses(
          visibility: 'public',
          selfRole: null,
          founderIsSelf: false,
        ),
        onSend: requests.add,
      );
      await tester.pumpAndSettle();
      expect(find.text('Readable circle post'), findsOneWidget);
      expect(find.text('Request to participate'), findsOneWidget);
      expect(find.text('Post to circle'), findsNothing);
      expect(find.text('Reply'), findsNothing);

      await tester.tap(find.text('Request to participate'));
      await tester.pumpAndSettle();
      final request = requests.singleWhere(
        (row) => row.operation == 'requestMembership',
      );
      expect(request.payload['role'], 'writer');
    },
  );

  testWidgets('private reader cannot open composer or reply', (tester) async {
    await pumpLocalizedApp(
      tester,
      const CircleDetailScreen(circleId: 'circle-1'),
      responses: accessResponses(selfRole: 'reader', founderIsSelf: false),
    );
    await tester.pumpAndSettle();
    expect(find.text('Post to circle'), findsNothing);
    expect(find.byType(FeedCardSurface), findsOneWidget);
    expect(find.byType(FeedCardHeader), findsOneWidget);
    expect(find.text('Reply'), findsNothing);
    expect(find.text('Boost'), findsNothing);
    expect(find.text('Rate privately'), findsNothing);
    expect(find.byType(ComposeScreen), findsNothing);
  });

  testWidgets('multi-tag trust candidate becomes an invite only', (
    tester,
  ) async {
    final requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const CircleCreateScreen(),
      responses: {
        ...accessResponses(),
        'circle.create': {'circle': accessCircle()},
        'rendezvous.people.activeInTag': {
          'people': [
            {
              'pubkey': peerKey,
              'name': 'Bob',
              'avatarUrl': '',
              'score': 0.8,
              'serves': true,
              'lastSeen': 1,
            },
          ],
        },
        'rating.trustForPerson': {
          'trust': {'gardening': 0.2, 'bees': 0.8},
        },
      },
      onSend: requests.add,
    );
    await tester.enterText(find.byType(TextField).first, 'Trusted circle');
    await composerAddTag(tester, 'gardening');
    await tester.tap(find.byIcon(Icons.close).last);
    await tester.pump();
    await composerAddTag(tester, 'bees');
    await tester.pump(const Duration(seconds: 2));
    await tester.pump();
    await tester.ensureVisible(find.text('Bob'));
    expect(find.text('Bob'), findsOneWidget);
    expect(find.text('80% trust'), findsOneWidget);
    await tester.ensureVisible(find.byTooltip('Add person').last);
    await tester.tap(find.byTooltip('Add person').last);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Create circle'));
    await tester.pumpAndSettle();

    final create = requests.singleWhere(
      (request) => request.module == 'circle' && request.operation == 'create',
    );
    expect(create.payload['invites'], [
      {'pubkey': peerKey, 'role': 'writer'},
    ]);
    final trustRead = requests.lastWhere(
      (request) => request.operation == 'trustForPerson',
    );
    expect(trustRead.payload['tags'], ['gardening', 'bees']);
  });
}
