// The pin-latency bench (the "subscriptions cleared after ~20s" report):
// reproduce the user's session shape on the seeded hub — a fresh account
// subscribes a tag, the standing tags REQ replays the hub's whole bench
// archive (an ingest burst), and the interest picker's ops fire DURING
// and AFTER the burst. Each op's latency prints; a ladder burn (>=4s)
// is the failing shape. RUN WITH E2E_HUB_SEED=300.
import 'dart:io';

import '../wasm_e2e.dart';

const seedTag = 'bench';

Future<void> runPinBench(
  Driver d,
  FlowContext ctx, {
  required bool create,
}) async {
  final hubWs = d.hubUrl;
  final seedN = int.tryParse(Platform.environment['E2E_HUB_SEED'] ?? '') ?? 0;
  if (seedN < 100) {
    throw StateError(
      'pinbench needs E2E_HUB_SEED>=100 (the ingest burst '
      'is its fixture); run with E2E_HUB_SEED=300',
    );
  }

  final page = await d.openApp(userDataMarker: ctx.marker);
  await d.unlockOrCreate(page, passphrase: ctx.passphrase, create: true);
  await d.addRelay(page, hubWs);

  // The fixture intentionally exceeds the product's 100-person / 200-tag
  // retention defaults: this benchmark measures history throughput, not
  // eviction. Raise only this test account's ceilings before ingest starts.
  final limits = await d.op(
    page,
    'retention',
    'set',
    payload: {
      'config': {'perFriend': seedN * 2, 'perTag': seedN * 2},
    },
    type: 'command',
    timeout: const Duration(seconds: 30),
  );
  if (limits['status'] != 'applied') {
    throw StateError('retention override was not applied: ${limits['status']}');
  }

  // Phase 1: the pin DURING the burst. subscription.set arms the tags
  // REQ; its replay of the hub's N bench notes is the ingest burst the
  // user's session raced. The interest.set fires while it runs.
  await Future<void>.delayed(const Duration(seconds: 3)); // the REQ stands
  var sw = Stopwatch()..start();
  await d.op(
    page,
    'retention',
    'interest.set',
    payload: {
      'tags': ['news', 'tech', 'science', 'art', 'music', seedTag],
    },
    type: 'command',
    timeout: const Duration(seconds: 30),
  );
  stdout.writeln(
    '[bench] interest.set DURING burst: ${sw.elapsedMilliseconds}ms',
  );

  sw.reset();
  await d.op(
    page,
    'retention',
    'subscription.set',
    payload: {'subject': 'tag', 'value': 'news'},
    type: 'command',
    timeout: const Duration(seconds: 30),
  );
  stdout.writeln(
    '[bench] subscription.set DURING burst: ${sw.elapsedMilliseconds}ms',
  );

  // Phase 2: wait the burst out (poll the exact tag census), then pin
  // again on the settled store.
  Future<int> readHeld() async {
    final census = await d.op(
      page,
      'post',
      'tagCounts',
      payload: {'prefix': seedTag},
      timeout: const Duration(seconds: 30),
    );
    for (final row in (census['tags'] as List?) ?? const []) {
      if (row is Map && row['tag'] == seedTag) {
        return (row['count'] as num?)?.toInt() ?? 0;
      }
    }
    return 0;
  }

  var held = 0;
  final t0 = Stopwatch()..start();
  final settleBudgetMs =
      int.tryParse(Platform.environment['E2E_BENCH_SETTLE_MS'] ?? '') ?? 600000;
  var lastLogged = 0;
  Map<String, Object?>? cursor;
  var firstFeed = true;
  final trace = Platform.environment['E2E_BENCH_TRACE'] == '1';
  // The discovery sample records the local hub's tag activity. Waiting
  // for it keeps this history benchmark off the real bootstrap-relay
  // fallback and removes the cold-planner race from the measurement.
  while (held == 0 && t0.elapsedMilliseconds < 30000) {
    held = await readHeld();
    if (held == 0) {
      await Future<void>.delayed(const Duration(milliseconds: 100));
    }
  }
  if (held == 0) {
    throw StateError('discovery delivered no local $seedTag sample');
  }
  while (t0.elapsedMilliseconds < settleBudgetMs) {
    // Follow the app's actual history path: open the tag, then ask for
    // the next older page. Search alone never requests tag history and
    // used to mistake the 37-row discovery sample for a stalled ingest.
    final requestCursor = cursor;
    final feed = await d.op(
      page,
      'post',
      'feed',
      payload: {
        'tag': seedTag,
        'limit': 20,
        '_intent': 'feed:bench',
        if (firstFeed) 'widen': true,
        if (cursor != null) 'before': cursor,
      },
      timeout: const Duration(seconds: 30),
    );
    firstFeed = false;
    final nextCursor = feed['nextCursor'];
    cursor = nextCursor is Map ? Map<String, Object?>.from(nextCursor) : null;
    held = await readHeld();
    if (trace) {
      stdout.writeln(
        '[trace] before=${requestCursor?['eventId']} '
        'posts=${(feed['posts'] as List?)?.length} '
        'hasMore=${feed['hasMore']} next=${cursor?['eventId']} '
        'held=$held',
      );
    }
    if (held - lastLogged >= 20) {
      lastLogged = held;
      stdout.writeln(
        '[bench] ... $held of $seedN held at '
        '${(t0.elapsedMilliseconds / 1000).toStringAsFixed(0)}s '
        '(${(held / (t0.elapsedMilliseconds / 1000)).toStringAsFixed(2)}/s)',
      );
    }
    if (held >= seedN) break;
    await Future<void>.delayed(const Duration(seconds: 2));
  }
  if (held < seedN) {
    final retention = await d.op(page, 'retention', 'get');
    final diagnostics = await d.op(
      page,
      'retention',
      'diagnostics',
      payload: {'limit': 5},
    );
    stdout.writeln('[diag] retention=${retention['config']}');
    stdout.writeln('[diag] admission=${diagnostics['rows']}');
    throw StateError(
      'tag history stalled at $held of $seedN after '
      '${(t0.elapsedMilliseconds / 1000).toStringAsFixed(0)}s',
    );
  }
  stdout.writeln(
    '[bench] burst settled: $held of $seedN held '
    '(poll ran ${(t0.elapsedMilliseconds / 1000).toStringAsFixed(0)}s, '
    'avg ${(held / (t0.elapsedMilliseconds / 1000)).toStringAsFixed(2)}/s)',
  );

  sw.reset();
  await d.op(
    page,
    'retention',
    'interest.set',
    payload: {
      'tags': ['news', 'tech', 'science', 'art', 'music', 'bench'],
    },
    type: 'command',
    timeout: const Duration(seconds: 30),
  );
  stdout.writeln('[bench] interest.set settled: ${sw.elapsedMilliseconds}ms');

  sw.reset();
  await d.op(
    page,
    'retention',
    'subscription.set',
    payload: {'subject': 'tag', 'value': 'tech'},
    type: 'command',
    timeout: const Duration(seconds: 30),
  );
  stdout.writeln(
    '[bench] subscription.set settled: ${sw.elapsedMilliseconds}ms',
  );

  // The verdict: a settled-store pin must answer inside the UI's 4s
  // budget (the ladder is 3 attempts — anything over ~4s means the
  // first attempt burned).
  sw.reset();
  await d.op(
    page,
    'retention',
    'interest.set',
    payload: {'tags': const <String>[]},
    type: 'command',
    timeout: const Duration(seconds: 30),
  );
  final clearMs = sw.elapsedMilliseconds;
  stdout.writeln('[bench] interest.clear settled: ${clearMs}ms');
  if (clearMs > 4000) {
    throw StateError(
      'interest.set took ${clearMs}ms on a settled store — '
      'the op itself is the hold, not the burst',
    );
  }
  stdout.writeln(d.opTimingSummary());
  final rawLongTasks = await page.evaluate<List<dynamic>>(
    'window.__e2eLongTasks || []',
  );
  final longTaskMs = rawLongTasks
      .whereType<Map>()
      .map((entry) => (entry['duration'] as num).toDouble())
      .toList(growable: false);
  if (longTaskMs.isEmpty) {
    stdout.writeln('[perf] main long tasks: none over 50ms');
  } else {
    for (final entry in rawLongTasks.whereType<Map>()) {
      stdout.writeln(
        '[perf] long task '
        'start=${formatMs((entry['start'] as num).toDouble())} '
        'duration=${formatMs((entry['duration'] as num).toDouble())}',
      );
    }
    stdout.writeln(
      '[perf] main long tasks n=${longTaskMs.length} '
      'p50=${formatMs(percentile(longTaskMs, 0.5))} '
      'p95=${formatMs(percentile(longTaskMs, 0.95))} '
      'p99=${formatMs(percentile(longTaskMs, 0.99))} '
      'max=${formatMs(longTaskMs.reduce((a, b) => a > b ? a : b))}',
    );
  }
  stdout.writeln('[bench] DONE');
}
