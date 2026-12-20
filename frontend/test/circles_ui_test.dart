import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:frontend/modules/circles/circle_models.dart';
import 'package:frontend/modules/circles/circle_detail_screen.dart';
import 'package:frontend/modules/circles/circle_share_sheet.dart';
import 'package:frontend/modules/circles/circles_screen.dart';
import 'package:frontend/modules/feed/compose_screen.dart';
import 'package:frontend/modules/circles/local_group_editor_screen.dart';
import 'package:frontend/modules/circles/local_group_lens_view.dart';
import 'package:frontend/modules/circles/widgets/private_media.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/widgets/tag_selection_field.dart';
import 'package:frontend/l10n/generated/app_localizations.dart' as l10n;
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

import 'image_attachment_test_utils.dart';
import 'localized_app_harness.dart';

const String selfKey =
    'a4311d4f4a2f1c9e8b7d6c5a4e3f2d1c0b9a8f7e6d5c4b3a2918f7e6d5c4b3a2';
const String peerKey =
    'bb522e5f5b3f2d0a9c8e7d6b5f4e3d2c1a0b9a8f7e6d5c4b3baaaaaaaaaaaaaa';

Map<String, Object?> _groupRecord(
  String recordId,
  String name,
  List<String> members, {
  int revision = 1,
  bool deleted = false,
}) => <String, Object?>{
  'stream': 'local-groups',
  'recordId': recordId,
  'deviceId': 'device-1',
  'revision': revision,
  'deleted': deleted,
  'payload': <String, Object?>{'name': name, 'members': members},
  'createdAt': 1700000000,
};

Map<String, Object?> _circleInfo() => <String, Object?>{
  'circleId': 'circle-1',
  'name': 'Testers',
  'publicMailbox': false,
  'founder': selfKey,
  'members': [
    {'pubkey': selfKey, 'role': 'manager', 'addedSeq': 1},
    {'pubkey': peerKey, 'role': 'writer', 'addedSeq': 2},
  ],
  'membershipEpoch': 2,
  'keyEpoch': 1,
};

Map<String, Object?> _circlePost() => <String, Object?>{
  'id': 'post-1',
  'groupId': 'circle-1',
  'author': peerKey,
  'body': 'hello from the circle',
  'tags': <String>['testing'],
  'media': <Object>[],
  'createdAt': 1700000100,
  'eventId': 'evt-1',
  'keyEpoch': 1,
};

Future<MockHyfaeEngine> _pump(
  WidgetTester tester,
  Widget home, {
  required Map<String, Map<String, Object?>> responses,
  Map<String, Map<String, Object?>>? failures,
  void Function(EngineRequest request)? onSend,
}) async {
  final engine = MockHyfaeEngine(
    responses: responses,
    failures: failures,
    onSend: onSend,
  );
  await engine.initialize();
  addTearDown(engine.shutdown);
  await tester.pumpWidget(
    ProviderScope(
      overrides: [engineProvider.overrideWithValue(engine)],
      child: Consumer(
        builder: (context, ref, _) => MaterialApp(
          locale: const Locale('en'),
          supportedLocales: l10n.AppLocalizations.supportedLocales,
          localizationsDelegates: l10n.AppLocalizations.localizationsDelegates,
          home: home,
        ),
      ),
    ),
  );
  await tester.pumpAndSettle();
  return engine;
}

void main() {
  setUp(() => SharedPreferences.setMockInitialValues(<String, Object>{}));

  test('parseMemberKeys validates, dedupes and lowercases', () {
    final parsed = parseMemberKeys(
      '$peerKey\n${peerKey.toUpperCase()}\nnot-a-key\n$selfKey',
    );
    expect(parsed.invalid, 'not-a-key');
    expect(parsed.members, [peerKey.toLowerCase(), selfKey]);
    expect(isValidPubkey(selfKey), isTrue);
    expect(isValidPubkey('abc'), isFalse);
  });

  testWidgets(
    'local group list renders from sync.list and creates through sync.upsert',
    (tester) async {
      tester.view.physicalSize = const Size(1200, 2400);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      final requests = <EngineRequest>[];
      await _pump(
        tester,
        const CirclesScreen(),
        responses: {
          'sync.list': {
            'records': [
              _groupRecord('friends', 'Friends', [peerKey]),
            ],
            'conflicts': <Object>[],
          },
          'circle.list': {'circles': <Object>[]},
        },
        onSend: requests.add,
      );

      expect(find.text('Local groups'), findsOneWidget);
      expect(find.text('Friends'), findsOneWidget);
      expect(find.text('1 member'), findsOneWidget);
      expect(find.text('Shared circles'), findsOneWidget);
      final listCall = requests.firstWhere(
        (r) => r.module == 'sync' && r.operation == 'list',
      );
      expect(listCall.payload['stream'], 'local-groups');
    },
  );

  testWidgets('editing a group upserts the validated roster', (tester) async {
    tester.view.physicalSize = const Size(1200, 2400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final requests = <EngineRequest>[];
    await _pump(
      tester,
      LocalGroupEditorScreen(
        group: LocalGroup.fromRecord(
          _groupRecord('friends', 'Friends', [peerKey]),
        ),
      ),
      responses: {
        'sync.upsert': {
          'record': _groupRecord('friends', 'Close friends', [
            peerKey,
            selfKey,
          ]),
          'merged': true,
        },
        'search.query': {
          'people': [
            {'pubkey': selfKey, 'name': 'Self', 'avatarUrl': ''},
          ],
        },
      },
      onSend: requests.add,
    );

    final nameField = find.widgetWithText(TextField, 'Name');
    await tester.enterText(nameField, 'Close friends');
    await tester.tap(find.text('Add person'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField).last, 'self');
    await tester.pump(const Duration(milliseconds: 400));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Self').last);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Save'));
    await tester.pumpAndSettle();

    final upsert = requests.firstWhere(
      (r) => r.module == 'sync' && r.operation == 'upsert',
    );
    expect(upsert.payload['stream'], 'local-groups');
    expect(upsert.payload['recordId'], 'friends');
    final payload = upsert.payload['payload'] as Map;
    expect(payload['name'], 'Close friends');
    // Deduped, both keys carried, never the duplicate.
    expect(payload['members'], [peerKey, selfKey]);
    // Local groups carry no outbound-sharing policy.
    expect(payload.containsKey('outboundSharing'), isFalse);
  });

  testWidgets('smart group saves multi-tag trust criteria', (tester) async {
    tester.view.physicalSize = const Size(1200, 2400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final requests = <EngineRequest>[];
    await _pump(
      tester,
      const LocalGroupEditorScreen(),
      responses: {
        'sync.upsert': {
          'record': _groupRecord('gardeners', 'Gardeners', []),
          'merged': true,
        },
      },
      onSend: requests.add,
    );

    await tester.enterText(find.widgetWithText(TextField, 'Name'), 'Gardeners');
    // First pass opens the picker from its add affordance; after a tag
    // lands the picker's search field stays open for the next entry.
    var opened = false;
    for (final tag in ['gardening', 'bees']) {
      if (!opened) {
        await tester.tap(
          find.text('Also include people I trust in these tags'),
        );
        await tester.pump();
        opened = true;
      }
      await tester.enterText(
        find.descendant(
          of: find.byType(TagSelectionField),
          matching: find.byType(TextField),
        ),
        tag,
      );
      await tester.testTextInput.receiveAction(TextInputAction.done);
      await tester.pump();
    }
    await tester.tap(find.text('Save'));
    await tester.pumpAndSettle();

    final upsert = requests.firstWhere(
      (r) => r.module == 'sync' && r.operation == 'upsert',
    );
    final payload = upsert.payload['payload'] as Map;
    expect(payload['trustTags'], ['gardening', 'bees']);
    expect(payload['minimumTrust'], 0.5);
    expect(payload['members'], isEmpty);
    // Local groups are private lenses: no outbound-sharing policy exists.
    expect(payload.containsKey('outboundSharing'), isFalse);
  });

  testWidgets(
    'local-group lens shares public posts without any group policy gate',
    (tester) async {
      tester.view.physicalSize = const Size(1200, 2400);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      final requests = <EngineRequest>[];
      await _pump(
        tester,
        const Scaffold(
          body: LocalGroupLensView(members: [peerKey], shrinkWrap: true),
        ),
        responses: {
          'post.feed': {
            'posts': <Object>[
              <String, Object?>{
                'note': <String, Object?>{
                  'ID': 'public-1',
                  'Content': 'a public post worth sharing',
                  'Author': {
                    'Node': {'Pubkey': peerKey, 'Name': 'Peer'},
                  },
                  'Timestamp': '2026-01-01T00:00:00Z',
                  'Tags': <Object>['gardening'],
                },
                'repostCount': 0,
                'repostedBySelf': false,
                'numRaters': 0,
                'avgQuality': 0,
                'avgAgreement': 0,
              },
            ],
          },
          'circle.list': {
            'circles': <Object>[_circleInfo()],
          },
          'circle.share': {'published': true, 'publicPostId': 'pp-1'},
        },
        onSend: requests.add,
      );

      // The lens renders the public post with its share affordance;
      // no local-group outbound policy exists to gate it.
      expect(find.text('a public post worth sharing'), findsOneWidget);
      await tester.tap(find.byIcon(Icons.share_outlined));
      await tester.pumpAndSettle();

      // The sheet's default behavior applies: circle destinations are
      // offered (the default outbound is 'circles'), and sharing goes
      // straight through circle.share.
      expect(find.byType(CircleShareSheet), findsOneWidget);
      await tester.tap(find.text('Testers'));
      await tester.pumpAndSettle();
      final share = requests.firstWhere(
        (r) => r.module == 'circle' && r.operation == 'share',
      );
      expect(share.payload['postId'], 'public-1');
      expect(share.payload['destinationCircleId'], 'circle-1');
    },
  );

  testWidgets('deleting a group writes a sync tombstone', (tester) async {
    tester.view.physicalSize = const Size(1200, 2400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final requests = <EngineRequest>[];
    await _pump(
      tester,
      LocalGroupEditorScreen(
        group: LocalGroup.fromRecord(
          _groupRecord('friends', 'Friends', [peerKey]),
        ),
      ),
      responses: {
        'sync.upsert': {
          'record': _groupRecord('friends', 'Friends', [], deleted: true),
          'merged': true,
        },
      },
      onSend: requests.add,
    );

    await tester.tap(find.text('Delete group'));
    await tester.pumpAndSettle();
    // Confirm dialog.
    await tester.tap(find.text('Delete group').last);
    await tester.pumpAndSettle();

    final tombstone = requests.firstWhere(
      (r) => r.module == 'sync' && r.operation == 'upsert',
    );
    expect(tombstone.payload['recordId'], 'friends');
    expect(tombstone.payload['deleted'], true);
  });

  testWidgets('shared circle feed renders decrypted posts', (tester) async {
    tester.view.physicalSize = const Size(1200, 2400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final requests = <EngineRequest>[];
    await _pump(
      tester,
      const CircleDetailScreen(circleId: 'circle-1'),
      responses: {
        'circle.list': {
          'circles': [_circleInfo()],
        },
        'circle.feed': {
          'posts': [_circlePost()],
        },
        'identity.whoami': {'pubkey': selfKey, 'npub': 'npub1self'},
      },
      onSend: requests.add,
    );

    expect(find.text('hello from the circle'), findsOneWidget);
    expect(find.text('#testing'), findsOneWidget);
    final feedCall = requests.firstWhere(
      (r) => r.module == 'circle' && r.operation == 'feed',
    );
    expect(feedCall.payload['circleId'], 'circle-1');
    // The roster line shows both epochs as the backend reports them.
    expect(find.textContaining('Membership epoch 2'), findsOneWidget);
    expect(find.textContaining('key epoch 1'), findsOneWidget);
    expect(find.text('Membership manager'), findsOneWidget);
    expect(find.text('Writer'), findsWidgets);
    expect(find.textContaining('slower offline catch-up'), findsOneWidget);
    expect(find.textContaining('membership may be inferred'), findsOneWidget);
  });

  testWidgets(
    'shared composer uploads media through circle.putMedia and posts descriptors',
    (tester) async {
      tester.view.physicalSize = const Size(1200, 2400);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      final requests = <EngineRequest>[];
      await _pump(
        tester,
        ComposeScreen(
          initialCircleId: 'circle-1',
          initialCircleName: 'Testers',
          pickerOverride: FakeImagePicker([testPickedPng()]),
        ),
        responses: {
          'circle.putMedia': {
            'descriptor': {
              'cid': 'bafy-cipher',
              'sha256': 'cipherhash',
              'nonce': 'bm9uY2U=',
              'size': 99,
              'mimeType': 'image/png',
              'decryptedSha256': 'plainhash',
            },
          },
          'circle.post': {'post': _circlePost()},
        },
        onSend: requests.add,
      );

      await tester.tap(find.text('Gallery'));
      await tester.pumpAndSettle();
      await tester.enterText(find.byType(TextField).first, 'first shared post');
      await tester.pumpAndSettle();
      await composerAddTag(tester, 'testing');
      await tester.tap(find.text('add translation'));
      await tester.pumpAndSettle();
      await tester.enterText(find.byType(TextField).first, 'první příspěvek');
      await tester.ensureVisible(find.text('Sprout'));
      await tester.tap(find.text('Sprout'));
      await tester.pump(const Duration(seconds: 1));
      await tester.pump();

      final put = requests.firstWhere(
        (r) => r.module == 'circle' && r.operation == 'putMedia',
      );
      expect(put.payload['circleId'], 'circle-1');
      expect(put.payload['dataBase64'], base64Encode(testPngBytes));
      expect(put.payload.containsKey('filePath'), isFalse);
      final post = requests.firstWhere(
        (r) => r.module == 'circle' && r.operation == 'post',
      );
      expect(post.payload['circleId'], 'circle-1');
      expect(post.payload['content'], 'first shared post');
      final media = post.payload['media'] as List;
      expect((media.single as Map)['cid'], 'bafy-cipher');
      expect((media.single as Map)['decryptedSha256'], 'plainhash');
      final translations = post.payload['translations'] as List;
      expect((translations.single as Map)['content'], 'první příspěvek');
    },
  );

  testWidgets('private media renders decrypted bytes from circle.media', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1200, 2400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final requests = <EngineRequest>[];
    await _pump(
      tester,
      const CirclePrivateMedia(
        circleId: 'circle-1',
        descriptor: CircleMediaDescriptor(
          sha256: 'cipherhash',
          nonce: 'bm9uY2U=',
          mimeType: 'image/png',
        ),
      ),
      responses: {
        'circle.media': {
          'dataBase64': base64Encode(testPngBytes),
          'mimeType': 'image/png',
        },
      },
      onSend: requests.add,
    );

    final mediaCall = requests.firstWhere(
      (r) => r.module == 'circle' && r.operation == 'media',
    );
    expect(mediaCall.payload['circleId'], 'circle-1');
    expect(mediaCall.payload['sha256'], 'cipherhash');
    expect(
      find.byWidgetPredicate(
        (widget) => widget is Image && widget.image is MemoryImage,
      ),
      findsOneWidget,
    );
  });

  testWidgets(
    'private media failure shows the honest error state, never ciphertext as an image',
    (tester) async {
      tester.view.physicalSize = const Size(1200, 2400);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      await _pump(
        tester,
        const CirclePrivateMedia(
          circleId: 'circle-1',
          descriptor: CircleMediaDescriptor(
            sha256: 'cipherhash',
            nonce: 'bm9uY2U=',
          ),
        ),
        responses: const {},
        // The engine refuses: the caller is not on the circle's roster,
        // so circle.media answers an error instead of bytes — the exact
        // authorization failure the widget must own, never masked.
        failures: const {
          'circle.media': {'message': 'circle: not a member of circle-1'},
        },
      );
      await tester.pumpAndSettle();
      await tester.pump();

      expect(find.byType(Image), findsNothing);
      expect(find.textContaining('Cannot decrypt'), findsOneWidget);
      // The refusal reason rides the honest failure card too.
      expect(find.textContaining('not a member'), findsOneWidget);
    },
  );

  testWidgets('circle cards comment boost and rate through typed operations', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1200, 2400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final requests = <EngineRequest>[];
    await pumpLocalizedApp(
      tester,
      const CircleDetailScreen(circleId: 'circle-1'),
      responses: {
        'circle.list': {
          'circles': [_circleInfo()],
        },
        'circle.feed': {
          'posts': [_circlePost()],
        },
        'circle.comment': {'post': _circlePost()},
        'circle.boost': {'post': _circlePost()},
        'circle.rate': {'numRaters': 1, 'avgQuality': 0.5, 'avgAgreement': 0},
        'identity.whoami': {'pubkey': selfKey, 'npub': 'npub1self'},
      },
      onSend: requests.add,
    );
    await tester.pumpAndSettle();

    await tester.tap(find.text('Reply'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField).first, 'private reply');
    await tester.pumpAndSettle();
    await composerAddTag(tester, 'testing');
    await tester.ensureVisible(find.text('Sprout'));
    await tester.tap(find.text('Sprout'));
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();
    final comment = requests.firstWhere(
      (r) => r.module == 'circle' && r.operation == 'comment',
    );
    expect(comment.payload['parentId'], 'post-1');
    expect(comment.payload['content'], 'private reply');
    await tester.pump(const Duration(milliseconds: 500));

    await tester.tap(find.text('Boost'));
    await tester.pumpAndSettle();
    final boost = requests.firstWhere(
      (r) => r.module == 'circle' && r.operation == 'boost',
    );
    expect(boost.payload['postId'], 'post-1');
    expect(boost.payload['content'], '');

    await tester.tap(find.text('Rate privately').first);
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, 'Rate privately'));
    await tester.pumpAndSettle();
    final rating = requests.firstWhere(
      (r) => r.module == 'circle' && r.operation == 'rate',
    );
    expect(rating.payload['postId'], 'post-1');
    expect(rating.payload['quality'], 0.5);
    expect(rating.payload['agreement'], 0);
  });
}
