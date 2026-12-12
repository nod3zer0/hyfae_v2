import 'dart:io';

import 'package:puppeteer/puppeteer.dart' show DeviceViewport, Point, Until;

import '../wasm_e2e.dart';
import 'widen_saves.dart' show probeHub;

Future<void> runScrollPerf(
  Driver d,
  FlowContext ctx, {
  required bool create,
}) async {
  final relay = Platform.environment['E2E_PROFILE_RELAY'] ?? d.hubUrl;
  final tag = Platform.environment['E2E_PROFILE_TAG'] ?? 'bench';
  stdout.writeln('[scroll-perf] relay=$relay tag=$tag');
  final available = await probeHub(relay, tag);
  if (available == 0) {
    throw StateError('relay returned no $tag posts for the scroll profile');
  }

  final page = await d.openApp(userDataMarker: ctx.marker);
  await d.unlockOrCreate(page, passphrase: ctx.passphrase, create: create);

  await page.setViewport(const DeviceViewport(width: 1365, height: 768));

  await page.evaluate('() => window.hyfaeWorkerPost({t: "checkpoint"})');
  await page.reload(wait: Until.networkIdle);
  await Future<void>.delayed(const Duration(seconds: 2));
  await page.mouse.click(Point(680, 365));
  await Future<void>.delayed(const Duration(milliseconds: 500));
  await page.mouse.click(Point(650, 372));
  await page.keyboard.type(ctx.passphrase);
  await page.mouse.click(Point(496, 510));
  await Future<void>.delayed(const Duration(seconds: 4));
  await page.mouse.click(Point(430, 478)); // first-run tour Skip
  await Future<void>.delayed(const Duration(seconds: 2));

  // Register the endpoint without addRelay's 3s settling delay, then pin
  // before any feed query puts bench in the census. pinTag updates Home
  // immediately and performs both backend writes with a usable endpoint.
  await d.op(
    page,
    'relay',
    'add',
    payload: {'url': relay, 'isCustom': true},
    type: 'command',
  );
  await page.mouse.click(Point(435, 80));
  await Future<void>.delayed(const Duration(seconds: 1));
  await page.mouse.click(Point(650, 644));
  await page.keyboard.type(tag);
  await Future<void>.delayed(const Duration(seconds: 1));
  await page.mouse.click(Point(600, 732)); // Pin "bench"
  await Future<void>.delayed(const Duration(seconds: 2));
  final seedN = int.tryParse(Platform.environment['E2E_HUB_SEED'] ?? '') ?? 300;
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

  int seededPosts(Map<String, dynamic> feed) =>
      ((feed['posts'] as List?) ?? const [])
          .whereType<Map>()
          .where(
            (post) => (((post['note'] as Map?)?['Content']) as String? ?? '')
                .contains('seedbenchmarker'),
          )
          .length;

  const requiredPosts = 30;
  var visible = 0;
  final started = Stopwatch()..start();
  while (visible < requiredPosts && started.elapsedMilliseconds < 90000) {
    final feed = await d.op(
      page,
      'post',
      'feed',
      payload: {
        'tag': tag,
        'limit': 30,
        'widen': true,
        '_intent': 'feed:scroll-perf',
      },
      timeout: const Duration(seconds: 30),
    );
    visible = seededPosts(feed);
    if (visible < requiredPosts) {
      await Future<void>.delayed(const Duration(seconds: 2));
    }
  }
  if (visible < requiredPosts) {
    throw StateError(
      'scroll profile received only $visible seeded posts after 90s',
    );
  }
  stdout.writeln(
    '[scroll-perf] visible posts=$visible load=${started.elapsedMilliseconds}ms',
  );

  final uiFeed = await d.op(
    page,
    'post',
    'feed',
    payload: {'tag': tag, 'limit': 30, '_intent': 'feed:scroll-perf'},
  );
  final uiCounts = await d.op(
    page,
    'post',
    'tagCounts',
    payload: {'prefix': tag},
  );
  stdout.writeln(
    '[scroll-perf] after pin feed=${(uiFeed['posts'] as List?)?.length} '
    'seeded=${seededPosts(uiFeed)} census=${uiCounts['tags']}',
  );
  final listenerType = await page.evaluate(
    'typeof window.hyfaeWorkerBridge.onEvent',
  );
  if (listenerType != 'function') {
    throw StateError('scroll profile displaced the app bridge listener');
  }

  await Future<void>.delayed(const Duration(seconds: 3));

  await page.evaluate('''
    (() => {
      window.__e2eLongTasks = [];
      if (window.PerformanceObserver) {
        window.__e2eLongTaskObserver = new PerformanceObserver((list) => {
          for (const entry of list.getEntries()) {
            window.__e2eLongTasks.push({
              start: entry.startTime,
              duration: entry.duration,
            });
          }
        });
        window.__e2eLongTaskObserver.observe({type: 'longtask'});
      }
      window.__e2eFrameTimes = [];
      window.__e2eFramePrevious = undefined;
      window.__e2eFrameTick = (now) => {
        if (window.__e2eFramePrevious !== undefined) {
          window.__e2eFrameTimes.push(now - window.__e2eFramePrevious);
        }
        window.__e2eFramePrevious = now;
        window.__e2eFrameHandle = requestAnimationFrame(window.__e2eFrameTick);
      };
      window.__e2eFrameHandle = requestAnimationFrame(window.__e2eFrameTick);
    })()
  ''');

  await page.mouse.move(Point(650, 400));
  for (var i = 0; i < 40; i++) {
    await page.mouse.wheel(deltaY: 500);
    await Future<void>.delayed(const Duration(milliseconds: 100));
  }
  await page.evaluate('cancelAnimationFrame(window.__e2eFrameHandle)');

  final frameMs = (await page.evaluate<List<dynamic>>(
    'window.__e2eFrameTimes',
  )).whereType<num>().map((value) => value.toDouble()).toList(growable: false);
  if (frameMs.isEmpty) {
    throw StateError('scroll profile captured no frame intervals');
  }
  final over20 = frameMs.where((value) => value > 20).length;
  final over50 = frameMs.where((value) => value > 50).length;
  stdout.writeln(
    '[scroll-perf] frames n=${frameMs.length} '
    'p50=${formatMs(percentile(frameMs, 0.5))} '
    'p95=${formatMs(percentile(frameMs, 0.95))} '
    'p99=${formatMs(percentile(frameMs, 0.99))} '
    'max=${formatMs(frameMs.reduce((a, b) => a > b ? a : b))} '
    '>20ms=$over20 >50ms=$over50',
  );

  final longTasks = await page.evaluate<List<dynamic>>('window.__e2eLongTasks');
  final longTaskMs = longTasks
      .whereType<Map>()
      .map((entry) => (entry['duration'] as num).toDouble())
      .toList(growable: false);
  if (longTaskMs.isEmpty) {
    stdout.writeln('[scroll-perf] long tasks: none over 50ms');
  } else {
    for (final entry in longTasks.whereType<Map>()) {
      stdout.writeln(
        '[scroll-perf] long task '
        'start=${formatMs((entry['start'] as num).toDouble())} '
        'duration=${formatMs((entry['duration'] as num).toDouble())}',
      );
    }
    stdout.writeln(
      '[scroll-perf] long tasks n=${longTaskMs.length} '
      'p95=${formatMs(percentile(longTaskMs, 0.95))} '
      'max=${formatMs(longTaskMs.reduce((a, b) => a > b ? a : b))}',
    );
  }
  stdout.writeln(
    '[scroll-perf] setup bridge-probe timings (not app feed ops):',
  );
  stdout.writeln(d.opTimingSummary());

  final shot = await page.screenshot();
  await File('/tmp/hyfae-scroll-perf.png').writeAsBytes(shot);
  stdout.writeln('[scroll-perf] screenshot=/tmp/hyfae-scroll-perf.png');
}
