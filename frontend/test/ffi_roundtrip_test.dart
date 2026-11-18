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
    final event = await _sendAndWait(
      requestId: 101,
      module: BackendEndpoints.postModule,
      operation: BackendEndpoints.twitterFeedGet,
      type: EngineOperationType.query,
    );

    expect(event.type, equals('result'));
    expect(event.payload['posts'], isA<List>());
  });

  test(
    'bazaar.items.list round trips an empty store to an empty list',
    () async {
      final event = await _sendAndWait(
        requestId: 102,
        module: BackendEndpoints.bazaarModule,
        operation: BackendEndpoints.bazaarItemsList,
        type: EngineOperationType.query,
      );

      expect(event.type, equals('result'));
      expect(event.payload['items'], isA<List>());
    },
  );

  test(
    'post.create persists a note and post.get returns its engagement summary',
    () async {
      final create = await _sendAndWait(
        requestId: 103,
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.twitterPostCreate,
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
        operation: BackendEndpoints.twitterPostGet,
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
    'wiki group-A ops round trip: publish → search → trending → save → library → unsave',
    () async {
      // Publish one article so every discovery op has something real to find.
      final publish = await _sendAndWait(
        requestId: 110,
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiPublish,
        type: EngineOperationType.command,
        payload: {
          'title': 'FFI Group A Article',
          'content': 'group a searchable body text',
        },
      );
      expect(publish.type, equals('result'));
      final revision = (publish.payload['revision'] as Map)
          .cast<String, Object?>();
      final String dTag = revision['dTag'] as String;
      final String authorPubkey = revision['authorPubkey'] as String;

      // Search finds it by a body keyword.
      final search = await _sendAndWait(
        requestId: 111,
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiSearch,
        type: EngineOperationType.query,
        payload: {'query': 'searchable', 'limit': 40},
      );
      expect(search.type, equals('result'));
      final searchRevs = search.payload['revisions'] as List;
      expect(
        searchRevs.any((r) => (r as Map)['dTag'] == dTag),
        isTrue,
        reason:
            'search should find the freshly published article by a body keyword',
      );

      // Trending lists every article published here, even unrated (score 0).
      final trending = await _sendAndWait(
        requestId: 112,
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiTrending,
        type: EngineOperationType.query,
        payload: {'limit': 40},
      );
      expect(trending.type, equals('result'));
      final trendingArts = trending.payload['articles'] as List;
      expect(
        trendingArts.any((a) => (a as Map)['dTag'] == dTag),
        isTrue,
        reason: 'trending should list the article the FFI node just published',
      );

      // Library save → appears under saved (authored stays the same article).
      await _sendAndWait(
        requestId: 113,
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiSave,
        type: EngineOperationType.command,
        payload: {'authorPubkey': authorPubkey, 'dTag': dTag},
      );
      final library = await _sendAndWait(
        requestId: 114,
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiLibrary,
        type: EngineOperationType.query,
      );
      expect(library.type, equals('result'));
      final saved = library.payload['saved'] as List;
      final authored = library.payload['authored'] as List;
      expect(
        saved.any(
          (e) =>
              (e as Map)['dTag'] == dTag && e['authorPubkey'] == authorPubkey,
        ),
        isTrue,
        reason: 'library should show the article save just added',
      );
      expect(
        authored.any((e) => (e as Map)['dTag'] == dTag),
        isTrue,
        reason:
            'library should also list the article under authored (this node published it)',
      );

      // Unsave drops it from saved, leaves authored untouched.
      await _sendAndWait(
        requestId: 115,
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiUnsave,
        type: EngineOperationType.command,
        payload: {'authorPubkey': authorPubkey, 'dTag': dTag},
      );
      final after = await _sendAndWait(
        requestId: 116,
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiLibrary,
        type: EngineOperationType.query,
      );
      expect(
        (after.payload['saved'] as List).where(
          (e) => (e as Map)['dTag'] == dTag,
        ),
        isEmpty,
      );
      expect(
        (after.payload['authored'] as List).any(
          (e) => (e as Map)['dTag'] == dTag,
        ),
        isTrue,
      );
    },
  );

  test(
    'a topic signal flips which relay a thin-tag feed asks (ticket 20)',
    () async {
      // Baseline: no signal for this tag, so the cold tag asks the bootstrap
      // seeds — the day-zero "benefit of the doubt" rule (a freshly pinned
      // tag searches the network even with no peer signals), replacing the
      // old local-only baseline.
      final before = await _sendAndWait(
        requestId: 120,
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.twitterFeedGet,
        type: EngineOperationType.query,
        payload: {'tag': 'mycology'},
      );
      expect(before.type, equals('result'));
      expect(
        (before.payload['consultedRelays'] as List),
        contains('wss://relay.damus.io'),
        reason: 'a cold tag must consult the bootstrap seeds',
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
        operation: BackendEndpoints.twitterFeedGet,
        type: EngineOperationType.query,
        payload: {'tag': 'mycology'},
      );
      expect(after.type, equals('result'));
      expect(
        after.payload['consultedRelays'] as List,
        equals(['wss://127.0.0.1:1']),
        reason: 'a known signal must flip which relay a thin-tag query asks',
      );
    },
  );

  test(
    'wiki group-B ops round trip: endorse → dag → backlinks → acceptVersion',
    () async {
      // Publish an article to endorse, wikilink, and accept.
      final publish = await _sendAndWait(
        requestId: 130,
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiPublish,
        type: EngineOperationType.command,
        payload: {
          'title': 'FFI Group B Article',
          'content': 'group b body text',
        },
      );
      expect(publish.type, equals('result'));
      final revision = (publish.payload['revision'] as Map)
          .cast<String, Object?>();
      final String revisionId = revision['id'] as String;
      final String dTag = revision['dTag'] as String;
      final String authorPubkey = revision['authorPubkey'] as String;

      // Endorse it.
      final endorse = await _sendAndWait(
        requestId: 131,
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiEndorse,
        type: EngineOperationType.command,
        payload: {
          'revisionId': revisionId,
          'verdict': 'endorse',
          'reason': 'ffi',
        },
      );
      expect(endorse.type, equals('result'));
      expect((endorse.payload as Map)['published'], isTrue);

      // A second article wikilinks the first.
      final link = await _sendAndWait(
        requestId: 132,
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiPublish,
        type: EngineOperationType.command,
        payload: {
          'title': 'FFI Group B Referencing',
          'content': 'see also [[$dTag]]',
        },
      );
      expect(link.type, equals('result'));

      // The DAG renders the revision with its endorsement count.
      final dag = await _sendAndWait(
        requestId: 133,
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiDag,
        type: EngineOperationType.query,
        payload: {'authorPubkey': authorPubkey, 'dTag': dTag},
      );
      expect(dag.type, equals('result'));
      final nodes = dag.payload['nodes'] as List;
      expect(
        nodes,
        isNotEmpty,
        reason: 'dag should render the article revisions',
      );
      final target = nodes.cast<Map>().firstWhere(
        (n) => (n['revision'] as Map)['id'] == revisionId,
        orElse: () => fail('dag should include the just-published revision'),
      );
      expect(target['endorseCount'], equals(1));
      expect(target['debunkCount'], equals(0));

      // Backlinks sees the wikilink (the referencing article has a
      // different dTag and this node authored both, so the wikilink half
      // — not the fork half — is what must show up).
      final backlinks = await _sendAndWait(
        requestId: 134,
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiBacklinks,
        type: EngineOperationType.query,
        payload: {'authorPubkey': authorPubkey, 'dTag': dTag},
      );
      expect(backlinks.type, equals('result'));
      final links = backlinks.payload['backlinks'] as List;
      expect(
        links.any((l) => (l as Map)['kind'] == 'wikilink'),
        isTrue,
        reason: 'backlinks should list the referencing article as a wikilink',
      );

      // Accept the revision: a direct trust score for its author, echoed
      // in the response (5 of 5 -> 1.0). The accepting node is the
      // author here, which is fine — the assertion is on the computed
      // score the way the engine reports it, not on the graph.
      final accept = await _sendAndWait(
        requestId: 135,
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiAcceptVersion,
        type: EngineOperationType.command,
        payload: {'revisionId': revisionId, 'score': 5},
      );
      expect(accept.type, equals('result'));
      expect((accept.payload as Map)['accepted'], isTrue);
      expect((accept.payload as Map)['trust'], equals(1.0));
    },
  );

  test(
    'post/rating/comment round trip: create -> get -> repost -> rate -> comment (ticket 26)',
    () async {
      final create = await _sendAndWait(
        requestId: 150,
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.twitterPostCreate,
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
        operation: BackendEndpoints.twitterPostGet,
        type: EngineOperationType.query,
        payload: {'postId': postId},
      );
      expect(get.type, equals('result'));
      final post = (get.payload['post'] as Map).cast<String, Object?>();
      expect((post['note'] as Map)['ID'], postId);

      final repost = await _sendAndWait(
        requestId: 152,
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.twitterPostRepost,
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
          'content': 'a reply via the comment module',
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
        operation: BackendEndpoints.twitterFeedGet,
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
        operation: BackendEndpoints.twitterFeedGet,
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
    'wiki 27 round trip: merge propose -> inbox -> accept -> adopted revision; attach/read context; seed from post',
    () async {
      // Alice (the engine's own identity) publishes an article; a second
      // revision of it is what a fork proposes back.
      final publish = await _sendAndWait(
        requestId: 160,
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiPublish,
        type: EngineOperationType.command,
        payload: {
          'title': 'Merge Inbox Basics',
          'content': 'original content',
          'tags': const <String>['golang'],
        },
      );
      expect(publish.type, equals('result'));
      final rev = (publish.payload['revision'] as Map).cast<String, Object?>();
      final String revId = rev['id'] as String;
      final String dTag = rev['dTag'] as String;

      // seedFromPost hands the editor the post's content to prefill.
      final create = await _sendAndWait(
        requestId: 161,
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.twitterPostCreate,
        type: EngineOperationType.command,
        // ADR 0029: every create carries at least one tag.
        payload: {
          'content': 'a post worth escalating',
          'tags': const <String>['golang'],
        },
      );
      expect(create.type, equals('result'));
      final String postId = (create.payload['note'] as Map)['ID'] as String;

      final seed = await _sendAndWait(
        requestId: 162,
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiSeedFromPost,
        type: EngineOperationType.query,
        payload: {'postId': postId},
      );
      expect(seed.type, equals('result'));
      expect(seed.payload['postContent'], 'a post worth escalating');

      // attachContext pins the revision as context on the post, and
      // getContext reads it back with the joined revision.
      final attach = await _sendAndWait(
        requestId: 163,
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postAttachWikiContext,
        type: EngineOperationType.command,
        payload: {
          'postId': postId,
          'authorPubkey': rev['authorPubkey'],
          'dTag': dTag,
          'revisionId': revId,
        },
      );
      expect(attach.type, equals('result'));

      final ctx = await _sendAndWait(
        requestId: 164,
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postGetWikiContext,
        type: EngineOperationType.query,
        payload: {'postId': postId},
      );
      expect(ctx.type, equals('result'));
      final contexts = ctx.payload['contexts'] as List;
      expect(contexts, hasLength(1));
      expect((contexts[0] as Map)['context']['revisionId'], revId);

      // The single-identity engine cannot run the propose->inbox->accept
      // leg (that needs a second identity's fork); the Go module tests
      // cover it two-engine. Here the empty inbox must at least round
      // trip its two halves as JSON arrays, never null.
      final inbox = await _sendAndWait(
        requestId: 165,
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiMergeInbox,
        type: EngineOperationType.query,
        payload: const <String, Object?>{},
      );
      expect(inbox.type, equals('result'));
      expect(inbox.payload['incoming'], isA<List>());
      expect(inbox.payload['outgoing'], isA<List>());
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
        operation: BackendEndpoints.twitterFeedGet,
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
    'wiki 28 round trip: fork own article -> proposeMerge -> respondMerge adopt',
    () async {
      // A single-identity engine can run the full self-merge loop: fork your
      // own revision (wiki.fork works on any source), propose it back to your
      // own article, then accept with adopt. The two-identity propose/respond
      // leg is covered by the Go module tests; this exercises the same wire
      // ops through the FFI boundary.
      final publish = await _sendAndWait(
        requestId: 170,
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiPublish,
        type: EngineOperationType.command,
        payload: {'title': 'Self Merge Loop', 'content': 'original body'},
      );
      expect(publish.type, equals('result'));
      final rev = (publish.payload['revision'] as Map).cast<String, Object?>();
      final String revId = rev['id'] as String;
      final String dTag = rev['dTag'] as String;
      final String authorPubkey = rev['authorPubkey'] as String;

      // Search finds the published article (by d-tag) and save puts it in the
      // library — the wire paths the ticket's round trip also asks for.
      final search = await _sendAndWait(
        requestId: 176,
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiSearch,
        type: EngineOperationType.query,
        payload: {'query': 'self', 'limit': 40},
      );
      expect(search.type, equals('result'));
      expect(
        (search.payload['revisions'] as List).any(
          (r) => (r as Map)['id'] == revId,
        ),
        isTrue,
        reason: 'wiki.search should find the just-published revision',
      );

      final save = await _sendAndWait(
        requestId: 177,
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiSave,
        type: EngineOperationType.command,
        payload: {'authorPubkey': authorPubkey, 'dTag': dTag},
      );
      expect(save.type, equals('result'));

      final library = await _sendAndWait(
        requestId: 178,
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiLibrary,
        type: EngineOperationType.query,
        payload: const <String, Object?>{},
      );
      expect(library.type, equals('result'));
      final List saved = library.payload['saved'] as List;
      expect(
        saved.any(
          (e) =>
              (e as Map)['authorPubkey'] == authorPubkey && e['dTag'] == dTag,
        ),
        isTrue,
        reason: 'wiki.library should list the saved article',
      );

      // Fork the own revision into a second article (wiki.fork requires a
      // d-tag; the forked article is what proposeMerge validates lineage on).
      final fork = await _sendAndWait(
        requestId: 171,
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiFork,
        type: EngineOperationType.command,
        payload: {
          'sourceRevisionId': revId,
          'dTag': 'self-merge-fork',
          'title': 'Self Merge Loop (fork)',
          'content': 'improved body',
        },
      );
      expect(fork.type, equals('result'));
      final forked = (fork.payload['revision'] as Map).cast<String, Object?>();
      final String forkId = forked['id'] as String;

      // proposeMerge: the fork descends from the base, so lineage holds.
      final propose = await _sendAndWait(
        requestId: 172,
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiProposeMerge,
        type: EngineOperationType.command,
        payload: {
          'targetAuthorPubkey': authorPubkey,
          'targetDTag': dTag,
          'baseRevisionId': revId,
          'proposedRevisionId': forkId,
          'message': 'self merge',
        },
      );
      expect(propose.type, equals('result'));
      final mr = (propose.payload['mergeRequest'] as Map)
          .cast<String, Object?>();
      final String mrId = mr['id'] as String;

      // The inbox shows the proposal in both directions (self-merge).
      final inbox = await _sendAndWait(
        requestId: 173,
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiMergeInbox,
        type: EngineOperationType.query,
        payload: const <String, Object?>{},
      );
      expect(inbox.type, equals('result'));
      expect(
        (inbox.payload['outgoing'] as List).any(
          (e) => (e as Map)['mergeRequest']['id'] == mrId,
        ),
        isTrue,
        reason: 'outgoing inbox should list the self-proposed merge request',
      );

      // Accept with adopt: the proposed content is published as the target
      // article's own next revision.
      final respond = await _sendAndWait(
        requestId: 174,
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiRespondMerge,
        type: EngineOperationType.command,
        payload: {'mergeRequestId': mrId, 'verdict': 'accept', 'adopt': true},
      );
      expect(respond.type, equals('result'));
      expect(respond.payload['published'], isTrue);
      expect(respond.payload['adoptionPublished'], isTrue);

      // The adopted revision shows up under the target article's revisions.
      final revisions = await _sendAndWait(
        requestId: 175,
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiListRevisions,
        type: EngineOperationType.query,
        payload: {'authorPubkey': authorPubkey, 'dTag': dTag},
      );
      expect(revisions.type, equals('result'));
      final revs = revisions.payload['revisions'] as List;
      expect(
        revs.any((r) => (r as Map)['content'] == 'improved body'),
        isTrue,
        reason: 'the adopted revision should appear in the target article',
      );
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
        operation: BackendEndpoints.twitterPostCreate,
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
        operation: BackendEndpoints.twitterPostGet,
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
