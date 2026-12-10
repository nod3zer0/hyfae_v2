// The pin-latency bench (the "subscriptions cleared after ~20s" report):
// reproduce the user's session shape on the seeded hub — a fresh account
// subscribes a tag, the standing tags REQ replays the hub's whole bench
// archive (an ingest burst), and the interest picker's ops fire DURING
// and AFTER the burst. Each op's latency prints; a ladder burn (>=4s)
// is the failing shape. RUN WITH E2E_HUB_SEED=300.
import 'dart:io';

import '../wasm_e2e.dart';

const seedTag = 'bench';

Future<void> runPinBench(Driver d, FlowContext ctx, {required bool create}) async {
  final hubWs = d.hubUrl;
  final seedN = int.tryParse(Platform.environment['E2E_HUB_SEED'] ?? '') ?? 0;
  if (seedN < 100) {
    throw StateError('pinbench needs E2E_HUB_SEED>=100 (the ingest burst '
        'is its fixture); run with E2E_HUB_SEED=300');
  }

  final page = await d.openApp(userDataMarker: ctx.marker);
  await d.unlockOrCreate(page, passphrase: ctx.passphrase, create: true);
  await d.addRelay(page, hubWs);

  // Phase 1: the pin DURING the burst. subscription.set arms the tags
  // REQ; its replay of the hub's N bench notes is the ingest burst the
  // user's session raced. The interest.set fires while it runs.
  await Future<void>.delayed(const Duration(seconds: 3)); // the REQ stands
  var sw = Stopwatch()..start();
  await d.op(page, 'retention', 'interest.set', payload: {
    'tags': ['news', 'tech', 'science', 'art', 'music'],
  }, type: 'command', timeout: const Duration(seconds: 30));
  stdout.writeln('[bench] interest.set DURING burst: ${sw.elapsedMilliseconds}ms');

  sw.reset();
  await d.op(page, 'retention', 'subscription.set', payload: {
    'subject': 'tag',
    'value': 'news',
  }, type: 'command', timeout: const Duration(seconds: 30));
  stdout.writeln('[bench] subscription.set DURING burst: ${sw.elapsedMilliseconds}ms');

  // Phase 2: wait the burst out (poll the held count via FTS), then
  // pin again on the settled store.
  var held = 0;
  final t0 = Stopwatch()..start();
  var lastLogged = 0;
  while (t0.elapsedMilliseconds < 600000) {
    final found = await d.op(page, 'search', 'query', payload: {
      'query': 'seedbenchmarker',
      'scopes': ['posts'],
      'limit': 500,
    }, timeout: const Duration(seconds: 30));
    held = ((found['posts'] as List?) ?? const []).length;
    if (held - lastLogged >= 20) {
      lastLogged = held;
      stdout.writeln('[bench] ... $held of $seedN held at '
          '${(t0.elapsedMilliseconds / 1000).toStringAsFixed(0)}s '
          '(${(held / (t0.elapsedMilliseconds / 1000)).toStringAsFixed(2)}/s)');
    }
    if (held >= seedN) break;
    await Future<void>.delayed(const Duration(seconds: 2));
  }
  stdout.writeln('[bench] burst settled: $held of $seedN held '
      '(poll ran ${(t0.elapsedMilliseconds / 1000).toStringAsFixed(0)}s, '
      'avg ${(held / (t0.elapsedMilliseconds / 1000)).toStringAsFixed(2)}/s)');

  sw.reset();
  await d.op(page, 'retention', 'interest.set', payload: {
    'tags': ['news', 'tech', 'science', 'art', 'music', 'bench'],
  }, type: 'command', timeout: const Duration(seconds: 30));
  stdout.writeln('[bench] interest.set settled: ${sw.elapsedMilliseconds}ms');

  sw.reset();
  await d.op(page, 'retention', 'subscription.set', payload: {
    'subject': 'tag',
    'value': 'tech',
  }, type: 'command', timeout: const Duration(seconds: 30));
  stdout.writeln('[bench] subscription.set settled: ${sw.elapsedMilliseconds}ms');

  // The verdict: a settled-store pin must answer inside the UI's 4s
  // budget (the ladder is 3 attempts — anything over ~4s means the
  // first attempt burned).
  sw.reset();
  await d.op(page, 'retention', 'interest.set', payload: {
    'tags': const <String>[],
  }, type: 'command', timeout: const Duration(seconds: 30));
  final clearMs = sw.elapsedMilliseconds;
  stdout.writeln('[bench] interest.clear settled: ${clearMs}ms');
  if (clearMs > 4000) {
    throw StateError('interest.set took ${clearMs}ms on a settled store — '
        'the op itself is the hold, not the burst');
  }
  stdout.writeln('[bench] DONE');
}
