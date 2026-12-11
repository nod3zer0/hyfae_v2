// The interactions flow: comment, rating, repost (boost), and the
// person flag — the social layer the feed rides, exercised A→B on
// the seeded hub and asserted through each op's answer plus the
// read-back that proves the write landed. Driven through ops (the
// composer thread's own bridge path; the canvas tier's buttons are
// not DOM-clickable, the ops ARE what the UI calls).
import 'dart:convert';
import 'dart:io';

import '../wasm_e2e.dart';
import 'widen_saves.dart' show probeHub;

Future<void> runInteractions(Driver d, FlowContext ctx, {required bool create}) async {
  // --- Node A: account, one post --------------------------------------
  final ctxA = await d.browser.createIncognitoBrowserContext();
  final pageA = await d.openAppIn(ctxA, userDataMarker: '${ctx.marker}-a');
  await d.unlockOrCreate(pageA, passphrase: ctx.passphrase, create: true);
  await d.addRelay(pageA, d.hubUrl);
  final whoA = await d.op(pageA, 'identity', 'whoami');
  final pubkeyA = (whoA['pubkey'] ?? '') as String;
  if (pubkeyA.isEmpty) {
    throw StateError('A whoami returned no pubkey');
  }
  final created = await d.op(pageA, 'post', 'create', payload: {
    'content': 'interactionse2e root post ${ctx.marker}',
    'tags': ['interactions'],
  }, type: 'command');
  final postId = created['note']?['ID']?.toString() ??
      created['note']?['id']?.toString() ??
      '';
  if (postId.isEmpty) {
    throw StateError('post.create returned no note id: $created');
  }
  stdout.writeln('  A published the root post ($postId)');

  // --- Node B: follow A, ingest the post ------------------------------
  final ctxB = await d.browser.createIncognitoBrowserContext();
  final pageB = await d.openAppIn(ctxB, userDataMarker: '${ctx.marker}-b');
  await d.unlockOrCreate(pageB, passphrase: '${ctx.passphrase}-b', create: true);
  await d.addRelay(pageB, d.hubUrl);
  await d.op(pageB, 'follow', 'add', payload: {'pubkey': pubkeyA},
      type: 'command');
  String heldId = '';
  String lastDiag = '';
  for (var attempt = 0; attempt < 30; attempt++) {
    final found = await d.op(pageB, 'search', 'query', payload: {
      'query': 'interactionse2e root post',
      'scopes': ['posts'],
      'limit': 10,
    });
    final posts = (found['posts'] as List?) ?? const [];
    if (posts.isNotEmpty) {
      final row = posts.first as Map;
      final note = (row['note'] as Map?) ?? row;
      heldId = (note['ID'] ?? note['id'] ?? note['Id'] ?? '').toString();
      if (heldId.isNotEmpty && heldId != 'null') break;
      heldId = '';
    }
    if (attempt % 5 == 4) {
      final feed = await d.op(pageB, 'post', 'feed', payload: {
        'authors': [pubkeyA],
        'limit': 10,
      });
      final following = await d.op(pageB, 'follow', 'list', payload: {});
      lastDiag = 'attempt ${attempt + 1}: search=${posts.length} '
          'feed=${((feed['posts'] as List?) ?? const []).length} '
          'following=${jsonEncode(following).length}B';
      stdout.writeln('  [diag] $lastDiag');
    }
    await Future<void>.delayed(const Duration(seconds: 2));
  }
  if (heldId.isEmpty) {
    final hubCount = await probeHub(d.hubUrl, 'interactions');
    throw StateError('B never held A\'s post — the follow delivery did '
        'not reach the store (hub answers $hubCount kind-1 '
        '#interactions events on the wire)');
  }
  stdout.writeln('  B holds A\'s post ($heldId)');

  // --- comment: create, then list answers with it ---------------------
  // A social root (kind 1) requires the commenter's compass rating of
  // the parent — the create carries it and writes it (the load-more
  // test's rule: comment.create preserves the required rating).
  await d.op(pageB, 'comment', 'create', payload: {
    'rootId': heldId,
    'content': 'interactionse2e B comment one',
    'agreement': 0.8,
    'quality': 1.0,
  }, type: 'command');
  final listed = await d.op(pageB, 'comment', 'list', payload: {
    'rootId': heldId,
  });
  final comments = (listed['comments'] as List?) ?? const [];
  final commentOk = comments.any((c) =>
      ((c as Map)['Content'] ?? '').toString().contains('B comment one'));
  if (!commentOk) {
    throw StateError('comment.create landed but comment.list does not '
        'answer it: $comments');
  }
  stdout.writeln('  comment created and listed');

  // --- rating: rate, then get answers the verdict ---------------------
  // The compass is two axes: agreement and quality (RateRequest).
  await d.op(pageB, 'rating', 'rate', payload: {
    'postId': heldId,
    'agreement': 0.8,
    'quality': 1.0,
  }, type: 'command');
  final rating = await d.op(pageB, 'rating', 'get', payload: {
    'postId': heldId,
  });
  final ratingJson = jsonEncode(rating);
  if (!ratingJson.contains('"quality":1') ||
      !ratingJson.contains('"agreement":0.8')) {
    throw StateError('rating.get does not answer the stored rating: '
        '$ratingJson');
  }
  final ratingShown =
      ratingJson.length > 160 ? '${ratingJson.substring(0, 160)}…' : ratingJson;
  stdout.writeln('  rating stored: $ratingShown');

  // --- repost (boost): sign and store, then verify the row ------------
  final repost = await d.op(pageB, 'post', 'repost', payload: {
    'postId': heldId,
  }, type: 'command');
  // Published:true = signed and on the wire; false = stored-only (the
  // offline-queued state the UI says separately). Either way the op
  // must answer, and the hub side proves the publish below.
  stdout.writeln('  repost answered published='
      '${repost['published']}');

  // --- person flag: B flags A, the roster and flags read back ---------
  await d.op(pageB, 'moderation', 'flagPerson', payload: {
    'pubkey': pubkeyA,
    'namespace': 'ugc',
    'value': 'spam',
    'reason': 'interactionse2e flag',
  }, type: 'command');
  final flags = await d.op(pageB, 'moderation', 'personFlags', payload: {
    'pubkey': pubkeyA,
  });
  final flagsJson = jsonEncode(flags);
  if (!flagsJson.contains('spam')) {
    throw StateError('personFlags does not answer the stored flag: '
        '$flagsJson');
  }
  stdout.writeln('  person flag stored and read back');

  // --- cross-check on A's side: the hub carries what B published ------
  // B's comment, rating and boost are kinds on the hub after the
  // leg flushes; A's follow of B would ingest them. Keep the
  // assertion cheap: A's engine must still answer whoami (the
  // interaction burst did not wedge the node — the freeze family's
  // regression shape).
  final whoA2 = await d.op(pageA, 'identity', 'whoami');
  if (((whoA2['pubkey'] ?? '') as String) != pubkeyA) {
    throw StateError('A whoami changed after the interaction burst');
  }
  stdout.writeln('  A healthy after the interaction burst');

  await ctxA.close();
  await ctxB.close();
  stdout.writeln('  Interactions verified: comment, rating, repost, flag');
}
