// The demo account's real-engine walk: seed the scripted world through
// the app's own FFI seam, boot it, and drive the core interactions the
// owner's live test touches — gate → home feed → post → reply+compass →
// CW → vouch/block. Every call rides the engine the app drives (the
// same wire the screens use); the UI widgets are deliberately NOT in
// this pass (the screenshot harness renders those) — this is the
// behavior leg: the seed's data is visible through the app's ops, a
// write lands, a read reflects it, and the moderation verdicts bite.
//
// Runs like the screenshot harness: `flutter test integration_test
// -d linux` on the desktop embed with the built libhyfae.so.
import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:integration_test/integration_test.dart';

import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/account_store_none.dart';
import 'package:frontend/src/core/ffi/engine_factory_io.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/core/ffi/account_store_seam.dart'
    show kDemoPassphrase;

void main() {
  final binding = IntegrationTestWidgetsFlutterBinding.ensureInitialized();
  binding.deferFirstFrame();

  late HyfaeEngine engine;
  final pending = <int, Completer<Map<String, Object?>>>{};
  var nextId = 1;
  final failures = <String>[];

  void check(bool condition, String label) {
    if (condition) return;
    failures.add(label);
    // ignore: avoid_print
    print('FAIL $label');
  }

  setUpAll(() async {
    // Seed through the app's own seam (hy_demo_seed over the documents
    // dir), then boot the seeded slot through the app's own factory —
    // the same boot the gate's demo row drives.
    final outcome = await seedDemoAccount();
    if (outcome == null || outcome.pubkey == null || outcome.pubkey!.isEmpty) {
      fail('demo seed failed: ${outcome?.error ?? 'no outcome'}');
    }
    engine = await createEngine(
      account: BootRequest(
        passphrase: kDemoPassphrase,
        accountPubkey: outcome.pubkey!,
        disableBootstrapRelays: true,
        keepSignedIn: true,
      ),
    );
    engine.events.listen((event) {
      final id = event.requestId;
      if (id != null && pending.containsKey(id)) {
        final c = pending.remove(id)!;
        if (event.type == 'error') {
          c.completeError(Exception(event.payload['message'] ?? 'error'));
        } else {
          c.complete(event.payload);
        }
      }
    });
  });

  tearDownAll(() {
    engine.shutdown();
    // Report rather than abort mid-walk: every leg's verdict lands here.
    if (failures.isNotEmpty) fail('${failures.length} failed: $failures');
  });

  Future<Map<String, Object?>> call(
    String module,
    String op,
    Map<String, Object?> payload, [
    int timeoutSeconds = 30,
  ]) {
    final id = nextId++;
    final c = Completer<Map<String, Object?>>();
    pending[id] = c;
    engine.send(
      EngineRequest(
        requestId: id,
        module: module,
        operation: op,
        type: EngineOperationType.command,
        payload: payload,
      ),
    );
    return c.future.timeout(Duration(seconds: timeoutSeconds));
  }

  testWidgets('the walk: whoami, feed, post, reply+compass, cw, vouch/block', (
    tester,
  ) async {
    // ── whoami: the boot names the seeded identity ──
    final who = await call(
      BackendEndpoints.identityModule,
      BackendEndpoints.identityWhoami,
      {},
    );
    check(
      who['pubkey'] == await seedPubkey(),
      'whoami names the seeded demo key',
    );

    // ── home: the seeded world is visible through the app's own op ──
    final feed = await call(
      BackendEndpoints.postModule,
      BackendEndpoints.postFeedGet,
      {'tags': ['cooking'], 'limit': 20},
    );
    final posts = (feed['posts'] as List?) ?? const [];
    check(posts.isNotEmpty, 'seeded cooking feed is not empty');

    // ── post: a write lands and reads back ──
    final created = await call(
      BackendEndpoints.postModule,
      BackendEndpoints.postCreate,
      {'content': 'walk-test note', 'tags': ['cooking']},
    );
    final note = created['note'] as Map?;
    final postId = note?['ID'] as String?;
    check(postId != null && postId.isNotEmpty, 'post.create returns an id');

    final fetched = await call(
      BackendEndpoints.postModule,
      BackendEndpoints.postGet,
      {'postId': postId},
    );
    final held = fetched['post'] as Map?;
    check(
      (held?['note'] as Map?)?['Content'] == 'walk-test note',
      'post.get reads the created note back',
    );

    // ── reply + compass: a comment with a stance lands on the thread ──
    final reply = await call(
      BackendEndpoints.commentModule,
      BackendEndpoints.commentCreate,
      {
        'rootId': postId,
        'parentId': postId,
        'content': 'walk-test reply',
        'agreement': 0.5,
        'quality': 0.75,
      },
    );
    final replyNote = reply['comment'] as Map?;
    check(replyNote?['ID'] != null, 'comment.create returns an id');

    final comments = await call(
      BackendEndpoints.commentModule,
      BackendEndpoints.commentList,
      {'rootId': postId},
    );
    final listed = (comments['comments'] as List?) ?? const [];
    check(
      listed.any(
        (c) => c is Map && (c['Content'] as String?) == 'walk-test reply',
      ),
      'comment.list shows the reply',
    );

    // Compass: rate the root post; the updated-trust echo names the tags.
    final rated = await call(
      BackendEndpoints.ratingModule,
      BackendEndpoints.ratingRate,
      {'postId': postId, 'agreement': 0.6, 'quality': 0.8},
    );
    check(rated['updatedTrust'] is Map, 'rating.rate returns updatedTrust');

    // ── CW: flag the post with a cw- warning; the read says blurred ──
    await call(
      BackendEndpoints.moderationModule,
      BackendEndpoints.moderationFlag,
      {
        'postId': postId,
        'namespace': 'ugc',
        'value': 'cw-spoilers',
        'reason': 'walk-test',
      },
    );
    final labels = await call(
      BackendEndpoints.moderationModule,
      BackendEndpoints.moderationPostLabels,
      {'postId': postId},
    );
    // The wire answer splits labels by the viewer's trust in each
    // labeler (trusted/untrusted) and pre-computes the applied tier.
    final labelList = ((labels['trusted'] as List?) ?? const []) +
        ((labels['untrusted'] as List?) ?? const []);
    final applied = ((labels['applied'] as List?) ?? const [])
        .whereType<Map>()
        .map((a) => a['value'])
        .toSet();
    check(
      labelList.any(
        (l) => l is Map && (l['value'] as String?) == 'cw-spoilers',
      ),
      'moderation.postLabels carries the cw- warning',
    );
    check(
      applied.contains('cw-spoilers'),
      'the cw- warning reaches the applied tier',
    );

    // ── vouch: the published judgment lands and reads back ──
    final who2 = await call(
      BackendEndpoints.identityModule,
      BackendEndpoints.identityWhoami,
      {},
    );
    final self = who2['pubkey'] as String;
    final peer = posts
        .map((p) => p is Map ? p['note'] : null)
        .whereType<Map>()
        .map((n) => (n['Author'] as Map?)?['Node'])
        .whereType<Map>()
        .map((n) => n['Pubkey'])
        .whereType<String>()
        .where((k) => k != self)
        .toList();
    check(peer.isNotEmpty, 'seeded feed yields a peer pubkey');
    await call(
      BackendEndpoints.moderationModule,
      BackendEndpoints.moderationSetVouches,
      {'pubkeys': [peer.first]},
    );
    final vouches = await call(
      BackendEndpoints.moderationModule,
      BackendEndpoints.moderationVouchesGet,
      {},
    );
    final vouchedList =
        ((vouches['pubkeys'] as List?) ?? const [])
            .whereType<String>()
            .toSet();
    check(
      vouchedList.contains(peer.first),
      'vouches.get names the vouched peer',
    );

    // ── block (mute): the verdict is local and immediate ──
    await call(
      BackendEndpoints.moderationModule,
      BackendEndpoints.moderationMute,
      {'pubkey': peer.first},
    );
    final mutes = await call(
      BackendEndpoints.moderationModule,
      BackendEndpoints.moderationMutes,
      {},
    );
    final mutedList = ((mutes['pubkeys'] as List?) ?? const [])
        .whereType<String>()
        .toSet();
    check(
      mutedList.contains(peer.first),
      'mutes lists the muted peer',
    );
    // The whole-set vouch replace: muting must not have disturbed the
    // vouch (they are different verdicts — block deletes, mute hides).
    final vouches2 = await call(
      BackendEndpoints.moderationModule,
      BackendEndpoints.moderationVouchesGet,
      {},
    );
    final stillVouched =
        ((vouches2['pubkeys'] as List?) ?? const [])
            .whereType<String>()
            .toSet();
    check(
      stillVouched.contains(peer.first),
      'mute leaves the vouch intact',
    );

    // The mute's bite: the muted author's posts leave the scoped feed.
    final feedAfter = await call(
      BackendEndpoints.postModule,
      BackendEndpoints.postFeedGet,
      {'tags': ['cooking'], 'limit': 50},
    );
    final afterAuthors = ((feedAfter['posts'] as List?) ?? const [])
        .map((p) => p is Map ? p['note'] : null)
        .whereType<Map>()
        .map((n) => ((n['Author'] as Map?)?['Node'] as Map?)?['Pubkey'])
        .whereType<String>()
        .toSet();
    check(
      !afterAuthors.contains(peer.first),
      'the muted author leaves the scoped feed',
    );

    // Undo the mute (the walk must not leave the slot gate shut for the
    // next run: the seed re-seeds anyway, but keep this run honest).
    await call(
      BackendEndpoints.moderationModule,
      BackendEndpoints.moderationUnmute,
      {'pubkey': peer.first},
    );
  });
}

/// The demo slot's seeded pubkey, read from the slot the seam seeded —
/// the same key the gate's demo row shows. Reads the slot listing the
/// store seam exposes instead of trusting the boot echo.
Future<String> seedPubkey() async {
  final slots = await listAccountSlots();
  for (final slot in slots) {
    if (slot.mode == 'demo') return slot.pubkey;
  }
  throw StateError('no demo slot after seed');
}
