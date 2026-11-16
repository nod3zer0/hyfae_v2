// User-visible avatar parity: a profile upload without an HTTP mirror
// must be visible on own profile, posts and comments, not only the
// editor. Follows the complete cached-author -> media plane -> image
// path, including a URL-less seed rather than a mock AvatarWidget.
import 'dart:convert';
import 'dart:typed_data';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/profile/profile_screen.dart';
import 'package:frontend/modules/twitter/widgets/twitter_post_card.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';
import 'package:frontend/shared/providers/media_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

const String _owner =
    'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
const String _cid = 'bafy-avatar-test';
const String _sha = 'avatar-sha256-test';

final Uint8List _avatarPng = base64Decode(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQIHWNgYGD4'
  'DwABBAEAW+1C1wAAAABJRU5ErkJggg==',
);

final List<EngineRequest> _requests = <EngineRequest>[];

Future<void> _pump(WidgetTester tester, Widget child) async {
  await pumpLocalizedApp(
    tester,
    child,
    responses: <String, Map<String, Object?>>{
      'follow.list': <String, Object?>{'pubkeys': <Object?>[]},
      'identity.whoami': <String, Object?>{
        'pubkey': _owner,
        'npub': 'npub1avatarowner',
        'nickname': 'avatar owner',
      },
      'profile.get': <String, Object?>{
        'pubkey': _owner,
        'name': 'avatar owner',
        'avatarUrl': '',
        'avatarCid': _cid,
        'avatarSha256': _sha,
      },
      'profile.fetch': <String, Object?>{
        'profile': <String, Object?>{
          'pubkey': _owner,
          'name': 'avatar owner',
          'avatarCid': _cid,
          'avatarSha256': _sha,
        },
      },
      'media.get': <String, Object?>{'path': 'own-avatar.png'},
    },
    onSend: _requests.add,
  );
  await tester.pumpAndSettle();
}

void main() {
  setUp(() {
    final previous = MediaPlane.readMedia;
    MediaPlane.readMedia = (_) async => _avatarPng;
    addTearDown(() => MediaPlane.readMedia = previous);
    _requests.clear();
  });

  testWidgets('own profile renders an upload with no mirror URL', (
    WidgetTester tester,
  ) async {
    await _pump(tester, const ProfileScreen());
    expect(find.byType(Image), findsWidgets);
    expect(
      _requests.any(
        (EngineRequest req) => req.operation == 'get' && req.module == 'media',
      ),
      isTrue,
    );
    expect(find.text('avatar owner'), findsWidgets);
  });

  testWidgets('post and comment share the backfilled media-plane avatar', (
    WidgetTester tester,
  ) async {
    await _pump(
      tester,
      Scaffold(
        body: ListView(
          children: <Widget>[
            TwitterPostCard(
              post: Post(
                id: 'own-post',
                author: Profile(pubkey: _owner, nickname: 'avatar owner'),
                content: 'text',
                timestamp: DateTime.now(),
              ),
            ),
            TwitterPostCard(
              post: Post(
                id: 'own-comment',
                parentId: 'own-post',
                author: Profile(pubkey: _owner, nickname: 'avatar owner'),
                content: 'a reply',
                timestamp: DateTime.now(),
              ),
            ),
          ],
        ),
      ),
    );
    expect(
      find.byType(Image),
      findsNWidgets(2),
      reason: 'both post and comment must decode the real avatar bytes',
    );
    final profileGets = _requests.where(
      (EngineRequest req) => req.module == 'profile' && req.operation == 'get',
    );
    expect(
      profileGets,
      hasLength(1),
      reason:
          'a locally held kind-0 answers the avatar backfill without '
          'a network profile.fetch; the read is one-shot, not polling',
    );
    final mediaReads = _requests.where(
      (EngineRequest req) => req.module == 'media' && req.operation == 'get',
    );
    expect(
      mediaReads,
      hasLength(1),
      reason: 'the same content-addressed avatar is shared by the two views',
    );
    expect(mediaReads.single.payload, <String, Object?>{
      'cid': _cid,
      'sha256': _sha,
    });
  });
}
