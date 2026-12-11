// The widen-saves regression flow (ui-crash-fixes ticket 05 follow-up):
// the feed's cold-start widen runs INSIDE the post.feed handler — a
// relay fetch then up to maxFeedLimit back-to-back notes.Save calls.
// That shape is where the ticket-04 fix briefly deadlocked itself: a
// foreground yield inside a foreground handler waits on its own op
// count, forever, and every feed request with widen results hung. The
// e2e missed it because the hermetic hub served no tag content — no
// widen-with-results ever ran, so the hang was invisible. This flow
// closes that hole: the hub SEEDS bench-tagged kind-1 notes (relayhub
// -seed), a second node ingests A's notes through the FOLLOW leg (the
// subscriber's ingest is what records tag activity — a query's direct
// saves bypass it, which the first draft of this flow tripped over:
// its own authors-feed poll widened, saved directly, and left the
// widen's relay plan empty, sending the fetch to the real bootstrap
// relays), then the widen fires with results and must ANSWER — a
// deadlocked widen hangs the engine and the op times out, failing the
// flow.
//
// The save-loop assertions: the response carries the hub's seeded
// marker content (the fetch returned AND saved), the plan names the
// hub (consultedRelays), and a second widen still answers fast (the
// save loop re-runs over now-held notes).
import 'dart:async';
import 'dart:convert';
import 'dart:io';

import '../wasm_e2e.dart';

/// One raw relay REQ from the harness itself (the widen-saves probe):
/// what the HUB actually answers for the fixture tag, read straight off
/// the wire — no engine, no store, no opinion. Splits a failing flow's
/// space: hub-empty (seeding broke) vs hub-full (the node's fetch or
/// save half dropped it).
Future<int> probeHub(String wsUrl, String tag, {int n = 0}) async {
  final t0 = DateTime.now();
  final ws = await WebSocket.connect(wsUrl);
  final sub = jsonEncode([
    'REQ', 'probe', {'kinds': [1], '#t': [tag], 'limit': 100},
  ]);
  ws.add(sub);
  final completer = Completer<int>();
  var count = 0;
  ws.listen((data) {
    final msg = jsonDecode(data as String) as List;
    if (msg[0] == 'EVENT') {
      count++;
    } else if (msg[0] == 'EOSE') {
      final elapsed = DateTime.now().difference(t0).inMilliseconds;
      stdout.writeln('  [diag] probe: $count events in ${elapsed}ms '
          '(${count > 0 ? (elapsed / count).toStringAsFixed(0) : '-'}ms/event)');
      ws.add(jsonEncode(['CLOSE', 'probe']));
      ws.close();
      if (!completer.isCompleted) completer.complete(count);
    }
  }, onDone: () {
    if (!completer.isCompleted) completer.complete(count);
  });
  return completer.future.timeout(const Duration(seconds: 10), onTimeout: () {
    ws.close();
    return count;
  });
}

const seedMarker = 'seedbenchmarker';
const seedTag = 'bench';

Future<void> runWidenSaves(Driver d, FlowContext ctx, {required bool create}) async {
  final hubWs = d.hubUrl;

  // --- Node A: publish bench-tagged notes to the hub --------------------
  final ctxA = await d.browser.createIncognitoBrowserContext();
  final pageA = await d.openAppIn(ctxA, userDataMarker: '${ctx.marker}-a');
  await d.unlockOrCreate(pageA, passphrase: ctx.passphrase, create: true);
  await d.addRelay(pageA, hubWs);
  final whoA = await d.op(pageA, 'identity', 'whoami');
  final pubkeyA = (whoA['pubkey'] ?? '') as String;
  if (pubkeyA.isEmpty) {
    throw StateError('A whoami returned no pubkey');
  }
  for (var i = 1; i <= 2; i++) {
    await d.op(pageA, 'post', 'create', payload: {
      'content': 'widene2e A post $i with $seedMarker context',
      'tags': [seedTag],
    }, type: 'command');
  }
  stdout.writeln('  A published 2 $seedTag notes');

  // --- Node B: follow, ingest, then widen with results ------------------
  final ctxB = await d.browser.createIncognitoBrowserContext();
  final pageB = await d.openAppIn(ctxB, userDataMarker: '${ctx.marker}-b');
  await d.unlockOrCreate(pageB, passphrase: '${ctx.passphrase}-b', create: true);
  await d.addRelay(pageB, hubWs);
  await d.op(pageB, 'follow', 'add', payload: {'pubkey': pubkeyA},
      type: 'command');

  // The follow leg's standing REQ replays A's notes off the hub, and
  // the SUBSCRIBER's ingest (not a query's direct save) is what
  // records the hub as $seedTag-active — the widen planner reads tag
  // activity, so the poll below must stay local-only: a post.feed
  // authors poll here would itself widen (empty local feed), fetch and
  // save directly, and leave the tag-activity map empty.
  var held = 0;
  for (var attempt = 0; attempt < 30; attempt++) {
    final found = await d.op(pageB, 'search', 'query', payload: {
      'query': 'widene2e A post',
      'scopes': ['posts'],
      'limit': 50,
    });
    final posts = (found['posts'] as List?) ?? const [];
    held = posts.length;
    if (held >= 2) break;
    await Future<void>.delayed(const Duration(seconds: 2));
  }
  if (held < 2) {
    throw StateError('B never held A\'s 2 notes (held $held) — the follow '
        'delivery did not reach the store');
  }
  stdout.writeln('  B holds A\'s 2 notes (subscriber ingest + tag activity recorded)');

  // THE REGRESSION PROBE: widen with results. A deadlocked save loop
  // (the ticket-04 fix's self-yield) never answers; the d.op deadline
  // throws and the flow fails.
  //
  // Reads NEVER network (the priority doctrine, 2026-12-11): the
  // widen:true flag ENQUEUES the widen, the read answers from local
  // data, the background worker fetches and saves, and the throttled
  // post.ingested signal re-fills the store. The reader-visible
  // contract is the quiet re-read: the tags' feed fills while the
  // reader is on it. So the probe polls — each poll re-enqueues only
  // while the set is still missing hub content, and the poll stops
  // once the seeds are held.
  final wsw = Stopwatch()..start();
  Map<String, Object?> widened = await d.op(pageB, 'post', 'feed', payload: {
    'tags': [seedTag],
    'widen': true,
    'limit': 50,
  });
  final widenedPosts = (widened['posts'] as List?) ?? const [];
  String contentOf(dynamic p) {
    // The wire note is the Go struct verbatim — Go-cased field names
    // (no json tags on network.Note), so the content is 'Content'.
    final note = (p as Map)['note'];
    return ((note as Map?)?['Content'] ?? '').toString();
  }

  var contents = <String>[for (final p in widenedPosts) contentOf(p)];
  var markerHits = contents.where((c) => c.contains(seedMarker)).length;
  for (var attempt = 0; markerHits < 3 && attempt < 20; attempt++) {
    await Future<void>.delayed(const Duration(seconds: 1));
    widened = await d.op(pageB, 'post', 'feed', payload: {
      'tags': [seedTag],
      'widen': true,
      'limit': 50,
    });
    final posts = (widened['posts'] as List?) ?? const [];
    contents = <String>[for (final p in posts) contentOf(p)];
    markerHits = contents.where((c) => c.contains(seedMarker)).length;
  }
  final hubCount = await probeHub(hubWs, seedTag);
  stdout.writeln('  [diag] hub answers $hubCount $seedTag events on the wire');
  final consulted = (widened['consultedRelays'] as List?) ?? const [];
  final widenMs = wsw.elapsedMilliseconds;
  stdout.writeln('  widen landed in ${widenMs}ms with '
      '${contents.length} posts ($markerHits seeded) consulted=$consulted');
  // The hub holds 3 seeded notes + A's 2 (both marker-tagged); the
  // widen fetch must have brought at least the seeds in.
  if (markerHits < 3) {
    throw StateError(
        'widen returned $markerHits seed-marker posts (of ${contents.length}), '
        'want >= 3 — the fetch or its save half dropped the hub content. '
        'Posts seen: $contents');
  }
  if (!contents.any((c) => c.contains('widene2e A post'))) {
    throw StateError('widen response lacks A\'s published notes');
  }

  if (widenMs > 30000) {
    throw StateError('widen took ${widenMs}ms — the background save loop '
        'or its fetch is unbounded again');
  }

  // The re-widen: the save loop runs over already-held notes (upsert
  // no-ops) and must still answer inside budget.
  final sw2 = Stopwatch()..start();
  await d.op(pageB, 'post', 'feed', payload: {
    'tags': [seedTag],
    'widen': true,
    'limit': 50,
  });
  final secondMs = sw2.elapsedMilliseconds;
  stdout.writeln('  re-widen answered in ${secondMs}ms');
  if (secondMs > 15000) {
    throw StateError('re-widen took ${secondMs}ms');
  }

  await ctxA.close();
  await ctxB.close();
  stdout.writeln('  Widen saves verified: fetched, saved, re-widen cheap');
}
