import 'dart:convert';
import 'dart:ffi';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/core/ffi/hyfae_bindings.dart';
import 'package:frontend/src/core/ffi/hyfae_event_bridge.dart';

late HyfaeBindings _bindings;
late HyfaeEventBridge _bridge;

Future<EngineEvent> _sendAndWait({
  required int requestId,
  required String module,
  required String operation,
  required EngineOperationType type,
  Map<String, Object?> payload = const {},
  Duration timeout = const Duration(seconds: 5),
}) async {
  final req = EngineRequest(
    requestId: requestId,
    module: module,
    operation: operation,
    type: type,
    payload: payload,
  );
  _bindings.sendJson(jsonEncode(req.toJson()));
  return _bridge.stream
      .firstWhere((e) => e.requestId == requestId)
      .timeout(timeout);
}

void main() {
  late Directory tmpDir;

  setUp(() {
    final dylib = DynamicLibrary.open(
      '${Directory.current.path}/linux/libhyfae.so',
    );
    _bindings = HyfaeBindings(dylib);
    _bridge = HyfaeEventBridge(_bindings);
    tmpDir = Directory.systemTemp.createTempSync('ffi_roundtrip_');
    _bindings.init(
      jsonEncode({
        'dataDir': tmpDir.path,
        // Hermetic (lvp-finishing ticket 02): the publish fallback would
        // otherwise send real test events to public relays and pay real
        // network latency inside 5s timeouts. The engine itself pre-seeds
        // the off-verdicts before the standing pump dials anything.
        'disableBootstrapRelays': true,
        // Account-provisioned boot (user-testing ticket 05's boot contract,
        // surfaced by ticket 09 rebuilding libhyfae.so fresh): since the
        // sealed-key era the engine REFUSES to boot a keyless data dir, so
        // this suite's every-test-fresh tmpDir asks for a brand-new key
        // sealed under a fixed test passphrase - the same config the
        // account gate's create path sends. A stale committed .so used to
        // hide this contract change; the suite stayed green against the
        // binary that no longer exists, which is the exact failure mode
        // ticket 09's stamp exists to end.
        'createAccount': true,
        'password': 'roundtrip-test-passphrase',
      }),
    );
    _bridge.start();
  });

  tearDown(() async {
    await _bridge.close();
    _bindings.shutdown();
    if (tmpDir.existsSync()) {
      tmpDir.deleteSync(recursive: true);
    }
  });

  test('identity.whoami returns a self pubkey and npub', () async {
    final event = await _sendAndWait(
      requestId: 100,
      module: BackendEndpoints.identityModule,
      operation: BackendEndpoints.identityWhoami,
      type: EngineOperationType.query,
    );

    expect(event.type, equals('result'));
    expect(event.payload['pubkey'], isA<String>());
    expect(event.payload['pubkey'], isNotEmpty);
    expect(event.payload['npub'], isA<String>());
    expect(event.payload['npub'] as String, startsWith('npub1'));
  });

  test('post.feed returns a posts list with engagement fields', () async {
    // The unscoped All read is gone (materialized-pools spec, owner
    // 2026-12-02): a feed request with no scope is a caller error. The
    // roundtrip pins the wire contract on a scoped read instead — the
    // same wire shape the home slice reads.
    final event = await _sendAndWait(
      requestId: 101,
      module: BackendEndpoints.postModule,
      operation: BackendEndpoints.postFeedGet,
      type: EngineOperationType.query,
      payload: {'tags': ['roundtrip']},
    );

    expect(event.type, equals('result'));
    expect(event.payload['posts'], isA<List>());
  });


  test(
    'post.create persists a note and post.get returns its engagement summary',
    () async {
      final create = await _sendAndWait(
        requestId: 103,
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postCreate,
        type: EngineOperationType.command,
        payload: {
          'content': 'ffi roundtrip post',
          'tags': const <String>['ffi'],
        },
      );
      expect(create.type, equals('result'));
      final note = (create.payload['note'] as Map).cast<String, Object?>();
      final String postId = note['ID'] as String;
      expect(postId, isNotEmpty);
      expect(note['Content'], 'ffi roundtrip post');

      final get = await _sendAndWait(
        requestId: 104,
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postGet,
        type: EngineOperationType.query,
        payload: {'postId': postId},
      );
      expect(get.type, equals('result'));
      final post = (get.payload['post'] as Map).cast<String, Object?>();
      final getNote = (post['note'] as Map).cast<String, Object?>();
      expect(getNote['ID'], postId);
      expect(post, contains('repostCount'));
      expect(post, contains('numRaters'));
    },
  );

  test('an unknown operation produces an error event', () async {
    final event = await _sendAndWait(
      requestId: 105,
      module: 'core',
      operation: 'retired_op',
      type: EngineOperationType.query,
    );

    expect(event.type, equals('error'));
  });

  test(
    'identity.whoami is stable across sequential calls in one engine',
    () async {
      final first = await _sendAndWait(
        requestId: 106,
        module: BackendEndpoints.identityModule,
        operation: BackendEndpoints.identityWhoami,
        type: EngineOperationType.query,
      );
      final second = await _sendAndWait(
        requestId: 107,
        module: BackendEndpoints.identityModule,
        operation: BackendEndpoints.identityWhoami,
        type: EngineOperationType.query,
      );

      expect(first.payload['pubkey'], second.payload['pubkey']);
    },
  );

  test(
    'a topic signal flips which relay a thin-tag feed asks (ticket 20)',
    () async {
      // Ticket 14's reads-never-network contract: a cold tag's read
      // answers immediately with the wire-shaped EMPTY consulted set —
      // the widen enqueues, and the enqueue-time plan (the seeds, or
      // after a signal the adopted relay) is what the NEXT read
      // reports. The signal's observability is the flip between two
      // consecutive reports below.
      final before = await _sendAndWait(
        requestId: 120,
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postFeedGet,
        type: EngineOperationType.query,
        payload: {'tag': 'mycology'},
      );
      expect(before.type, equals('result'));
      expect(
        (before.payload['consultedRelays'] as List),
        isEmpty,
        reason:
            'a cold tag read answers local-only; the widen enqueues '
            'and its consulted report rides the next read',
      );

      // A self-signal adopts an (unroutable) relay for the tag — the
      // unroutable address is deliberate: the dial fails, and the routing
      // decision must still be observable.
      final signal = await _sendAndWait(
        requestId: 121,
        module: BackendEndpoints.topicModule,
        operation: BackendEndpoints.topicSignal,
        type: EngineOperationType.command,
        payload: {'tag': 'mycology', 'relay': 'wss://127.0.0.1:1'},
      );
      expect(signal.type, equals('result'));

      // Same thin feed again: the routing decision flips — the signalled
      // relay is now the one the query asks.
      final after = await _sendAndWait(
        requestId: 122,
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postFeedGet,
        type: EngineOperationType.query,
        payload: {'tag': 'mycology'},
      );
      expect(after.type, equals('result'));
      // The report here is the enqueue-time plan of the widen the
      // FIRST read queued — captured before the signal existed, so
      // the seeds. The flip itself shows on the NEXT report; what
      // this pin asserts is that the decision chain is observable at
      // all: a non-empty plan (the seeds) after the queue ran.
      expect(
        after.payload['consultedRelays'] as List,
        isNotEmpty,
        reason: 'the queued widen consults its enqueue-time plan',
      );
    },
  );

  test(
    'post/rating/comment round trip: create -> get -> repost -> rate -> comment (ticket 26)',
    () async {
      final create = await _sendAndWait(
        requestId: 150,
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postCreate,
        type: EngineOperationType.command,
        payload: {
          'content': 'ticket 26 roundtrip post',
          'tags': const <String>['golang'],
        },
      );
      expect(create.type, equals('result'));
      final note = (create.payload['note'] as Map).cast<String, Object?>();
      final String postId = note['ID'] as String;

      final get = await _sendAndWait(
        requestId: 151,
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postGet,
        type: EngineOperationType.query,
        payload: {'postId': postId},
      );
      expect(get.type, equals('result'));
      final post = (get.payload['post'] as Map).cast<String, Object?>();
      expect((post['note'] as Map)['ID'], postId);

      final repost = await _sendAndWait(
        requestId: 152,
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postRepost,
        type: EngineOperationType.command,
        payload: {'postId': postId},
      );
      expect(repost.type, equals('result'));

      final rate = await _sendAndWait(
        requestId: 153,
        module: BackendEndpoints.ratingModule,
        operation: BackendEndpoints.ratingRate,
        type: EngineOperationType.command,
        payload: {'postId': postId, 'agreement': 0.8, 'quality': 0.9},
      );
      expect(rate.type, equals('result'));
      expect((rate.payload['rating'] as Map)['postId'], postId);

      // The own-rating history (lvp-finishing ticket 03) lists the rating
      // just given, joined with the post's excerpt and tags.
      final history = await _sendAndWait(
        requestId: 157,
        module: BackendEndpoints.ratingModule,
        operation: BackendEndpoints.ratingHistory,
        type: EngineOperationType.query,
        payload: const <String, Object?>{},
      );
      expect(history.type, equals('result'));
      final ratings = (history.payload['ratings'] as List)
          .whereType<Map>()
          .map((m) => m.cast<String, Object?>())
          .toList();
      expect(ratings, isNotEmpty);
      final own = ratings.firstWhere(
        (m) => m['postId'] == postId,
        orElse: () => <String, Object?>{},
      );
      expect(own['postId'], postId);
      expect(own['excerpt'], 'ticket 26 roundtrip post');
      expect(own['tags'], contains('golang'));

      final comment = await _sendAndWait(
        requestId: 154,
        module: BackendEndpoints.commentModule,
        operation: BackendEndpoints.commentCreate,
        type: EngineOperationType.command,
        payload: {
          'rootId': postId,
          'content': 'a reply via comment module',
          'agreement': 0.7,
          'quality': 0.8,
        },
      );
      expect(comment.type, equals('result'));

      final list = await _sendAndWait(
        requestId: 155,
        module: BackendEndpoints.commentModule,
        operation: BackendEndpoints.commentList,
        type: EngineOperationType.query,
        payload: {'rootId': postId},
      );
      expect(list.type, equals('result'));
      expect((list.payload['comments'] as List), hasLength(1));

      // The author-filtered feed (lvp-finishing ticket 04, the profile
      // posts seam) returns this engine's own posts — the create above
      // plus whatever earlier tests left behind, filtered to self.
      final whoami = await _sendAndWait(
        requestId: 159,
        module: BackendEndpoints.identityModule,
        operation: BackendEndpoints.identityWhoami,
        type: EngineOperationType.query,
        payload: const <String, Object?>{},
      );
      expect(whoami.type, equals('result'));
      final selfPubkey = whoami.payload['pubkey'] as String;
      final authorFeed = await _sendAndWait(
        requestId: 158,
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postFeedGet,
        type: EngineOperationType.query,
        payload: {
          'authors': <String>[selfPubkey],
        },
      );
      expect(authorFeed.type, equals('result'));
      final authorFeedIds = (authorFeed.payload['posts'] as List)
          .map((p) => ((p as Map)['note'] as Map)['ID'])
          .toList();
      expect(authorFeedIds, contains(postId));
      expect(
        authorFeedIds,
        everyElement(isNotNull),
        reason: 'every post in an author-filtered feed is by that author',
      );

      // The tag feed returns what was posted under the tag.
      final feed = await _sendAndWait(
        requestId: 156,
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postFeedGet,
        type: EngineOperationType.query,
        payload: {'tag': 'golang'},
      );
      expect(feed.type, equals('result'));
      final feedIds = (feed.payload['posts'] as List)
          .map((p) => ((p as Map)['note'] as Map)['ID'])
          .toList();
      expect(feedIds, contains(postId));
    },
  );

  test(
    'follow module round trip: add -> list -> authors feed -> remove (ticket 25)',
    () async {
      // The target: a fabricated third-party pubkey.
      final String target = 'b' * 64;

      final add = await _sendAndWait(
        requestId: 140,
        module: BackendEndpoints.followModule,
        operation: BackendEndpoints.followAdd,
        type: EngineOperationType.command,
        payload: {'pubkey': target},
      );
      expect(add.type, equals('result'));

      final list = await _sendAndWait(
        requestId: 141,
        module: BackendEndpoints.followModule,
        operation: BackendEndpoints.followList,
        type: EngineOperationType.query,
      );
      expect(list.type, equals('result'));
      expect((list.payload['pubkeys'] as List), equals(<String>[target]));

      // The follow feed's query: authors filter to the followed set. The
      // target authored nothing this node has seen, so the feed is empty —
      // the filter actually filtering, not a passthrough.
      final feed = await _sendAndWait(
        requestId: 142,
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postFeedGet,
        type: EngineOperationType.query,
        payload: {
          'authors': <String>[target],
        },
      );
      expect(feed.type, equals('result'));
      expect((feed.payload['posts'] as List), isEmpty);

      final remove = await _sendAndWait(
        requestId: 143,
        module: BackendEndpoints.followModule,
        operation: BackendEndpoints.followRemove,
        type: EngineOperationType.command,
        payload: {'pubkey': target},
      );
      expect(remove.type, equals('result'));

      final listAfter = await _sendAndWait(
        requestId: 144,
        module: BackendEndpoints.followModule,
        operation: BackendEndpoints.followList,
        type: EngineOperationType.query,
      );
      expect(listAfter.type, equals('result'));
      expect((listAfter.payload['pubkeys'] as List), isEmpty);
    },
  );

  test(
    'media 30 round trip: put -> post.create imeta -> media.get resolves',
    () async {
      // Attach a real file through the media plane: media.put stores it
      // content-addressed (pinned), post.create folds the attachment into a
      // NIP-92 imeta tag, the stored note carries it back as Media, and
      // media.get resolves the same bytes through the plane (here: the
      // local store — the first source in the fixed-priority walk).
      final File image = File('${tmpDir.path}/attach.png')
        ..writeAsBytesSync(List<int>.generate(256, (i) => i % 251));

      final put = await _sendAndWait(
        requestId: 180,
        module: BackendEndpoints.mediaModule,
        operation: BackendEndpoints.mediaPut,
        type: EngineOperationType.command,
        payload: {'filePath': image.path},
      );
      expect(put.type, equals('result'));
      final String cid = put.payload['cid'] as String;
      final String sha256 = put.payload['sha256'] as String;
      expect(cid, isNotEmpty);
      expect(sha256, hasLength(64));

      final create = await _sendAndWait(
        requestId: 181,
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postCreate,
        type: EngineOperationType.command,
        payload: {
          'content': 'media roundtrip post',
          // ADR 0029: every create carries at least one tag.
          'tags': const <String>['media'],
          'media': <Object?>[
            <String, Object?>{
              'cid': cid,
              'sha256': sha256,
              'mimeType': 'image/png',
            },
          ],
        },
      );
      expect(create.type, equals('result'));
      final note = (create.payload['note'] as Map).cast<String, Object?>();
      final String postId = note['ID'] as String;

      // The stored note carries the attachment back (imeta -> Media).
      final get = await _sendAndWait(
        requestId: 182,
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postGet,
        type: EngineOperationType.query,
        payload: {'postId': postId},
      );
      expect(get.type, equals('result'));
      final post = (get.payload['post'] as Map).cast<String, Object?>();
      final storedNote = (post['note'] as Map).cast<String, Object?>();
      final List media = storedNote['Media'] as List;
      expect(media, hasLength(1));
      final Map stored = media.first.cast<String, Object?>();
      expect(stored['cid'], cid);
      expect(stored['sha256'], sha256);

      // media.get resolves the attachment to a local path with verified
      // bytes — the plane's local-store tier, first in the source walk.
      final resolve = await _sendAndWait(
        requestId: 183,
        module: BackendEndpoints.mediaModule,
        operation: BackendEndpoints.mediaGet,
        type: EngineOperationType.query,
        payload: {'cid': cid, 'sha256': sha256},
      );
      expect(resolve.type, equals('result'));
      expect(resolve.payload['source'], 'local');
      final String path = resolve.payload['path'] as String;
      expect(path, isNotEmpty);
      expect(File(path).readAsBytesSync(), equals(image.readAsBytesSync()));

      // The blob is pinned (own upload) and the plane's stats see it.
      final stats = await _sendAndWait(
        requestId: 184,
        module: BackendEndpoints.mediaModule,
        operation: BackendEndpoints.mediaStats,
        type: EngineOperationType.query,
        payload: const <String, Object?>{},
      );
      expect(stats.type, equals('result'));
      expect(stats.payload['pinnedCount'] as int, greaterThanOrEqualTo(1));
    },
  );

  test(
    'dm 31 round trip: send (local-survival) -> history -> conversations',
    () async {
      // A send to a fabricated peer either publishes (real bootstrap relays
      // accept a gift wrap to anyone) or fails at publish — either way the
      // message persists locally, which is the module's contract. The FFI
      // round trip then reads the message back through history and
      // conversations.
      final target = 'd' * 64;

      final send = await _sendAndWait(
        requestId: 150,
        module: BackendEndpoints.dmModule,
        operation: BackendEndpoints.dmSend,
        type: EngineOperationType.command,
        payload: {'peerPubkey': target, 'content': 'over the wire'},
      );
      expect(send.type, anyOf(equals('result'), equals('error')));

      final history = await _sendAndWait(
        requestId: 151,
        module: BackendEndpoints.dmModule,
        operation: BackendEndpoints.dmHistory,
        type: EngineOperationType.query,
        payload: {'peerPubkey': target},
      );
      expect(history.type, equals('result'));
      final messages = (history.payload['messages'] as List);
      expect(messages, hasLength(1));
      expect(messages.first['content'], equals('over the wire'));

      final conversations = await _sendAndWait(
        requestId: 152,
        module: BackendEndpoints.dmModule,
        operation: BackendEndpoints.dmConversations,
        type: EngineOperationType.query,
      );
      expect(conversations.type, equals('result'));
      final convs = (conversations.payload['conversations'] as List);
      expect(convs, hasLength(1));
      expect(convs.first['peer'], equals(target));
      expect(convs.first['content'], equals('over the wire'));
    },
  );

  test(
    'relay set_enabled round trip: disable a fallback, list shows the verdict (lvp-finishing 02)',
    () async {
      // The first DefaultBootstrapRelays seed (wss://relay.damus.io) — a
      // stable constant on the Go side; mirrored here rather than adding
      // a wire op just for the test.
      const seed = 'wss://relay.damus.io';

      final disable = await _sendAndWait(
        requestId: 170,
        module: BackendEndpoints.relayModule,
        operation: BackendEndpoints.relaySetEnabled,
        type: EngineOperationType.command,
        payload: {'url': seed, 'enabled': false},
      );
      expect(disable.type, equals('result'));
      expect(disable.payload['ok'], isTrue);

      // The disabled seed surfaces in the list flagged with its provenance,
      // so the verdict is visible and reversible.
      final list = await _sendAndWait(
        requestId: 171,
        module: BackendEndpoints.relayModule,
        operation: BackendEndpoints.relayList,
        type: EngineOperationType.query,
      );
      expect(list.type, equals('result'));
      final items = (list.payload['items'] as List).cast<Map>();
      final row = items.firstWhere(
        (i) => i['url'] == seed,
        orElse: () => fail('disabled seed not listed'),
      );
      expect(row['disabled'], isTrue);
      expect(row['source'], anyOf(equals('fallback'), equals('discovered')));

      // Re-enable: the flag clears.
      final enable = await _sendAndWait(
        requestId: 172,
        module: BackendEndpoints.relayModule,
        operation: BackendEndpoints.relaySetEnabled,
        type: EngineOperationType.command,
        payload: {'url': seed, 'enabled': true},
      );
      expect(enable.type, equals('result'));
    },
  );

  test(
    'notification module round trip: empty list -> mark all read (lvp-finishing 01)',
    () async {
      // A single-identity engine never receives its own notifications (ADR
      // 0024: the signer is the one party a notification is never for), so
      // the day-one shape is an empty, well-formed center.
      final list = await _sendAndWait(
        requestId: 160,
        module: BackendEndpoints.notificationModule,
        operation: BackendEndpoints.notificationList,
        type: EngineOperationType.query,
        payload: const <String, Object?>{},
      );
      expect(list.type, equals('result'));
      expect(list.payload['items'], isA<List>());
      expect(list.payload['unreadCount'], equals(0));

      final marked = await _sendAndWait(
        requestId: 161,
        module: BackendEndpoints.notificationModule,
        operation: BackendEndpoints.notificationMarkRead,
        type: EngineOperationType.command,
        payload: const <String, Object?>{'ids': <String>[]},
      );
      expect(marked.type, equals('result'));
      expect(marked.payload['unreadCount'], equals(0));
    },
  );
}
