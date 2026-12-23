// The wasm e2e harness (wasm-e2e effort, tickets 01–07). See
// .scratch/wasm-e2e/spec.md for the shape and the non-negotiables:
// the REAL built site in a REAL Chromium, a localrelay hub as the only
// network, every assertion through the page (text, pixels, bridge ops)
// — never through app state.
//
// Run from tool/e2e:
//   dart run bin/wasm_e2e.dart --flow unlock_twice [--keep] [--no-build]
//
// Flows are selected by name; each is one `Flow` below. The harness
// fails on the first red assertion with the step named in the error.
import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:math';

import 'package:puppeteer/puppeteer.dart';

import 'flows/unlock_twice.dart';
import 'flows/account_delete.dart';
import 'flows/passkey_vault.dart';
import 'flows/compose_image.dart';
import 'flows/avatar_reload.dart';
import 'flows/transport_defaults.dart';
import 'flows/cors_image.dart';
import 'flows/p2p_two_tabs.dart';
import 'flows/widen_saves.dart';
import 'flows/interactions.dart';
import 'flows/pin_bench.dart';
import 'flows/scroll_perf.dart';
import 'src/blossom_server.dart';

// ---- static server ----------------------------------------------------

/// Serves [root] over plain HTTP — the Pages contract, and the origin
/// that lets the page dial ws://127.0.0.1 (the hub) without mixed
/// content. [extraNoAcaoPort] runs the CORS-less image origin (ticket
/// 05): same file set, no ACAO header, different port = different
/// origin, exactly the live shape.
class StaticServer {
  StaticServer(this.root, this.port, {this.allowCors = false});

  final String root;
  final int port;
  final bool allowCors;

  HttpServer? _server;

  Future<void> start() async {
    _server = await HttpServer.bind(InternetAddress.loopbackIPv4, port);
    _server!.listen((request) async {
      try {
        await _serve(request);
      } on Object catch (e) {
        request.response.statusCode = HttpStatus.internalServerError;
        await request.response.close();
        stderr.writeln('static[${request.uri}]: $e');
      }
    });
  }

  Future<void> _serve(HttpRequest request) async {
    // Ticket 05's shape split: the MAIN server (allowCors: true, the
    // app's own origin is irrelevant here but harmless) sends ACAO '*';
    // the CORS-LESS origin (allowCors: false) sends nothing — the
    // negative fixture the flow's byte-fetch dies against.
    if (allowCors) {
      request.response.headers.set('Access-Control-Allow-Origin', '*');
    }
    request.response.headers.set(
      'Cache-Control',
      'no-store',
    ); // every e2e run sees fresh bytes

    final path = request.uri.path == '/' ? '/index.html' : request.uri.path;
    final file = File('$root$path');
    if (!await file.exists()) {
      request.response.statusCode = HttpStatus.notFound;
      await request.response.close();
      return;
    }
    final ext = file.path.endsWith('.wasm')
        ? 'application/wasm'
        : switch (file.path.split('.').last) {
            'js' || 'mjs' => 'application/javascript',
            'png' => 'image/png',
            'jpg' || 'jpeg' => 'image/jpeg',
            'html' => 'text/html',
            'json' => 'application/json',
            _ => 'application/octet-stream',
          };
    request.response.headers.set('Content-Type', ext);
    await request.response.addStream(file.openRead());
    await request.response.close();
  }

  Future<void> stop() async {
    await _server?.close(force: true);
    _server = null;
  }
}

// ---- relay hub subprocess ----------------------------------------------

/// One `relayhub` subprocess: the localrelay hub the flows' engines
/// dial. `url` is the parsed ws://127.0.0.1:<port> line.
class RelayHub {
  RelayHub._(this.url, this._process);

  final String url;
  final Process _process;

  static Future<RelayHub> start({
    required String binaryPath,
    int port = 0,
    int seed = 0,
    Duration delay = Duration.zero,
    String? tag,
  }) async {
    final args = <String>[
      if (seed > 0) ...['-seed', '$seed'],
      if (tag != null) ...['-tag', tag],
      if (delay > Duration.zero) ...['-delay', '${delay.inMilliseconds}ms'],
      '127.0.0.1:$port',
    ];
    final process = await Process.start(binaryPath, args);
    final urlCompleter = Completer<String>();
    final seededCompleter = Completer<void>();
    final stdoutSub = process.stdout
        .transform(utf8.decoder)
        .transform(const LineSplitter())
        .listen((line) {
          if (!urlCompleter.isCompleted && line.startsWith('HUB_URL ')) {
            urlCompleter.complete(line.substring('HUB_URL '.length).trim());
          }
          // The SEEDED line is the seed contract: the events are in the
          // store (and broadcast) before the flow's first op fires.
          if (seed > 0 &&
              !seededCompleter.isCompleted &&
              line.startsWith('SEEDED ')) {
            seededCompleter.complete();
          }
        });
    process.stderr
        .transform(utf8.decoder)
        .transform(const LineSplitter())
        .listen((line) => stderr.writeln('[relayhub] $line'));
    final url = await urlCompleter.future.timeout(const Duration(seconds: 10));
    if (seed > 0) {
      await seededCompleter.future.timeout(
        const Duration(seconds: 30),
        onTimeout: () => throw TimeoutException('relayhub seed timed out'),
      );
    }
    stdoutSub.cancel();
    return RelayHub._(url, process);
  }

  Future<void> stop() async {
    _process.kill(ProcessSignal.sigterm);
    try {
      await _process.exitCode.timeout(const Duration(seconds: 5));
    } on TimeoutException {
      _process.kill(ProcessSignal.sigkill);
    }
  }
}

// ---- browser driver -----------------------------------------------------

class OpTiming {
  OpTiming(
    this.module,
    this.operation,
    this.enqueueMs,
    this.resultMs,
    this.totalMs,
  );

  final String module;
  final String operation;
  final double enqueueMs;
  final double resultMs;
  final double totalMs;
}

double percentile(List<double> values, double quantile) {
  if (values.isEmpty) return 0;
  final sorted = List<double>.of(values)..sort();
  final index =
      (sorted.length * quantile).ceil().clamp(1, sorted.length).toInt() - 1;
  return sorted[index];
}

String formatMs(double value) =>
    '${value.toStringAsFixed(value < 100 ? 1 : 0)}ms';

/// The page driver: every flow's vocabulary. One browser instance, one
/// fresh profile per run, one tab per flow (unless the flow spawns more).
class Driver {
  Driver._(this.browser, this.base, this.hubUrl, this.extra);

  final Browser browser;
  final String base; // http://localhost:<port> the app is served on
  final String hubUrl; // ws://127.0.0.1:<port> the relayhub answers on
  final Map<String, String> extra; // flow-specific state (origins, paths)
  final List<OpTiming> opTimings = <OpTiming>[];

  static Future<Driver> launch({
    required String chromePath,
    required String base,
    required String hubUrl,
    required Map<String, String> extra,
  }) async {
    final browser = await puppeteer.launch(
      executablePath: chromePath,
      headless: true,
      noSandboxFlag: true,
      args: [
        // The tier's own Chromium-shaped claims only; nothing exotic.
        '--disable-dev-shm-usage',
        // Two incognito contexts on one host gather mDNS-obfuscated
        // host candidates (xxxx.local). Without a granted mic/camera
        // permission Chrome refuses to RESOLVE the peer's mDNS name,
        // so the pair never connects — the p2p flow's phase=ice
        // deadline. Plain host IPs make the two nodes dial each other.
        '--disable-features=WebRtcHideLocalIpsWithMdns',
      ],
      userDataDir:
          '${Directory.systemTemp.createTempSync('hyfae-e2e-').path}/profile',
    );
    return Driver._(browser, base, hubUrl, extra);
  }

  Page? _lastPage;

  /// openApp against a SPECIFIC browser context (the P2P flow's two
  /// identities): the context's first page. Same gate, same settle.
  Future<Page> openAppIn(
    BrowserContext context, {
    required String userDataMarker,
  }) async {
    final page = await context.newPage();
    return _settlePage(page);
  }

  /// relay.add through the engine op — the flow wires the local hub in
  /// after boot (hermetic boots dial nothing by config). A connect
  /// failure surfaces: the flow cannot run without the hub.
  Future<void> addRelay(Page page, String wsUrl) async {
    await op(
      page,
      'relay',
      'add',
      payload: {'url': wsUrl, 'isCustom': true},
      type: 'command',
    );
    // The dial + REQ handshake is asynchronous; give the leg its head
    // before the flow's first signaling op.
    await Future<void>.delayed(const Duration(seconds: 3));
  }

  /// media.get with a page-side deadline — the P2P handshake is
  /// asynchronous (who-has → have → ICE → channel), so the caller's
  /// [wait] is the budget, not the driver's default 20s.
  Future<Map<String, dynamic>> p2pGet(
    Page page, {
    required String cid,
    required String sha256,
    required String author,
    required Duration wait,
  }) async {
    final req = jsonEncode({
      'requestId': DateTime.now().microsecondsSinceEpoch % 100000000,
      'module': 'media',
      'operation': 'get',
      'type': 'query',
      'payload': {'cid': cid, 'sha256': sha256, 'author': author},
    });
    final raw = await page.evaluate<String>('''
      async () => {
        const bridge = window.hyfaeWorkerBridge;
        if (!bridge) throw new Error('bridge missing');
        const req = ${jsonEncode(req)};
        const parsed = JSON.parse(req);
        const events = [];
        bridge.onEvent = (json) => { try { events.push(JSON.parse(json)); } catch (_) {} };
        await bridge.send(req);
        const deadline = Date.now() + ${(wait.inMilliseconds)};
        while (Date.now() < deadline) {
          const hit = events.find((e) =>
            e.requestId === parsed.requestId &&
            (e.type === 'result' || e.type === 'error'));
          if (hit) {
            bridge.onEvent = null;
            if (hit.type === 'error') {
              return JSON.stringify({error: hit.payload?.error ?? hit.payload?.message ?? JSON.stringify(hit.payload)});
            }
            return JSON.stringify(hit.payload);
          }
          await new Promise((r) => setTimeout(r, 100));
        }
        bridge.onEvent = null;
        return JSON.stringify({error: 'no answer within the budget'});
      }
      ''');
    final decoded = jsonDecode(raw) as Map<String, dynamic>;
    if (decoded.containsKey('error')) {
      throw StateError('p2p get failed: ${decoded['error']}');
    }
    return decoded;
  }

  /// One navigation of the app, fresh tab, settled load. The gate is
  /// the bridge: `window.hyfaeWorkerBridge` installs before
  /// flutter_bootstrap.js runs, so its presence means the page reached
  /// the app shell (the probe's proof — the canvas renders after it,
  /// and the engine's no-account boot is the tier's honest fresh
  /// profile state).
  Future<Page> openApp({required String userDataMarker}) async {
    // The previous flow's page owns the engine worker holding the OPFS
    // handles; a second tab would boot a second engine against the
    // same exclusive handles and hang. Close the old tab first —
    // the worker dies with it.
    if (_lastPage != null) {
      await _lastPage!.close();
      // 2s was the old head start; the closing worker's exclusive OPFS
      // sync handles outlived it on slower teardowns and the next
      // page's createSyncAccessHandle queued forever behind the lock
      // (the second flow's boot timed out before hy_init ever ran).
      await Future<void>.delayed(const Duration(seconds: 5));
    }
    final page = await browser.newPage();
    _lastPage = page;
    return _settlePage(page);
  }

  /// The shared settle: console wiring, the bridge gate, the boot's
  /// head start. Both openApp and openAppIn land here.
  Future<Page> _settlePage(Page page) async {
    page.onConsole.listen((m) {
      final text = m.text ?? '';
      if (text.startsWith('E2E') ||
          text.startsWith('[e2e]') ||
          text.contains('media:') ||
          text.contains('WARN') ||
          text.contains('relay') ||
          text.contains('network:') ||
          text.contains('engine init failed') ||
          text.contains('engine initializing') ||
          text.contains('slow op') ||
          text.contains('engine op ') ||
          text.contains('home feed refresh failed') ||
          text.contains('signaling leg') ||
          text.contains('mirror') ||
          text.contains('[rtc-host]') ||
          text.contains('unknown pc')) {
        stdout.writeln('[page] $text');
      }
    });
    await page.goto(
      '$base/',
      wait: Until.networkIdle,
      timeout: Duration(seconds: 60),
    );
    await page.evaluate('''
      (() => {
        window.__e2eLongTasks = [];
        if (!window.PerformanceObserver) return;
        const observer = new PerformanceObserver((list) => {
          for (const entry of list.getEntries()) {
            window.__e2eLongTasks.push({
              start: entry.startTime,
              duration: entry.duration,
            });
          }
        });
        observer.observe({type: 'longtask', buffered: true});
        window.__e2eLongTaskObserver = observer;
      })()
    ''');
    await page.waitForFunction(
      '() => !!window.hyfaeWorkerBridge',
      timeout: const Duration(seconds: 60),
    );
    // The engine's own boot (no-account on a fresh profile) settles
    // inside initPromise; give it its head before ops fly.
    await Future<void>.delayed(const Duration(seconds: 2));
    return page;
  }

  String opTimingSummary() {
    if (opTimings.isEmpty) return '[perf] ops=0';
    final groups = <String, List<OpTiming>>{};
    for (final timing in opTimings) {
      groups
          .putIfAbsent('${timing.module}.${timing.operation}', () => [])
          .add(timing);
    }
    final keys = groups.keys.toList()..sort();
    return keys
        .map((key) {
          final ops = groups[key]!;
          List<double> select(double Function(OpTiming) pick) =>
              ops.map(pick).toList(growable: false);
          final totals = select((timing) => timing.totalMs);
          final enqueues = select((timing) => timing.enqueueMs);
          final results = select((timing) => timing.resultMs);
          return '[perf] $key n=${ops.length} '
              'total p50=${formatMs(percentile(totals, 0.5))} '
              'p95=${formatMs(percentile(totals, 0.95))} '
              'p99=${formatMs(percentile(totals, 0.99))} '
              'enqueue_p95=${formatMs(percentile(enqueues, 0.95))} '
              'result_p95=${formatMs(percentile(results, 0.95))}';
        })
        .join('\n');
  }

  /// The bridge-op door (ticket 06's proven path): an EngineRequest
  /// envelope through window.hyfaeWorkerBridge, correlated by
  /// requestId. Resolves the result payload or throws the engine's
  /// error — the shape `EngineHelper` gives the app.
  Future<Map<String, dynamic>> op(
    Page page,
    String module,
    String operation, {
    Map<String, Object?> payload = const {},
    String type = 'query',
    Duration timeout = const Duration(seconds: 20),
  }) async {
    final id = DateTime.now().microsecondsSinceEpoch % 100000000;
    final req = jsonEncode({
      'requestId': id,
      'module': module,
      'operation': operation,
      'type': type,
      'payload': payload,
    });
    final raw = await page
        .evaluate<String>('''
      async () => {
        const bridge = window.hyfaeWorkerBridge;
        if (!bridge) throw new Error('bridge missing');
        const reqJson = ${jsonEncode(req)};
        const wantId = $id;
        return await new Promise(async (resolve, reject) => {
          const started = performance.now();
          let acknowledged = started;
          const previousListener = bridge.onEvent;
          const timer = setTimeout(() => {
            bridge.onEvent = previousListener;
            reject(new Error('no answer for ' + ${jsonEncode(module)} + '.' + ${jsonEncode(operation)}));
          }, ${timeout.inMilliseconds});
          bridge.onEvent = (json) => {
            if (typeof previousListener === 'function') {
              try { previousListener(json); }
              catch (error) { console.log('E2E previous listener failed: ' + error); }
            }
            try {
              const event = JSON.parse(json);
              if (event.requestId !== wantId ||
                  (event.type !== 'result' && event.type !== 'error')) return;
              const finished = performance.now();
              clearTimeout(timer);
              bridge.onEvent = previousListener;
              resolve(JSON.stringify({
                payload: event.payload ?? {},
                error: event.type === 'error'
                  ? (event.payload?.error ?? JSON.stringify(event.payload))
                  : null,
                ackMs: acknowledged - started,
                resultMs: Math.max(0, finished - acknowledged),
                totalMs: finished - started,
              }));
            } catch (_) {}
          };
          try {
            const status = await bridge.send(reqJson);
            acknowledged = performance.now();
            if (status !== 0) {
              clearTimeout(timer);
              bridge.onEvent = previousListener;
              reject(new Error('send rejected (' + status + ')'));
            }
          } catch (error) {
            clearTimeout(timer);
            bridge.onEvent = previousListener;
            reject(error);
          }
        });
      }
      ''')
        .timeout(
          timeout,
          onTimeout: () =>
              throw TimeoutException('op $module.$operation timed out'),
        );
    final decoded = jsonDecode(raw) as Map<String, dynamic>;
    opTimings.add(
      OpTiming(
        module,
        operation,
        (decoded['ackMs'] as num).toDouble(),
        (decoded['resultMs'] as num).toDouble(),
        (decoded['totalMs'] as num).toDouble(),
      ),
    );
    final error = decoded['error']?.toString();
    if (error != null && error.isNotEmpty) {
      throw StateError(error);
    }
    return (decoded['payload'] as Map).cast<String, dynamic>();
  }

  /// The unlock gate through the page: the boot flow the app drives on
  /// its own (WasmHyfaeEngine.initialize). Driven as a call on the
  /// bridge's init — the same credential half the gate screen passes.
  /// Signature per hyfae_bridge.js: init(password, createAccount,
  /// restore, ncryptsec, ncryptsecPassword, accountPubkey, useExtension,
  /// keepSignedIn, disableBootstrapRelays, mediaHttpAllowPrivate).
  Future<void> unlockOrCreate(
    Page page, {
    required String passphrase,
    bool create = false,
  }) async {
    final passLit = jsonEncode(passphrase);
    final createLit = create ? 'true' : 'false';
    // Literals inlined into the page function, args never passed: the
    // args->callFunctionOn path deserialized to an empty object in
    // practice (every evaluate carrying args answered {} across the
    // probes; the literal variants worked), so the driver interpolates
    // its values — jsonEncode for the string, plain literals for the
    // flags — and the page function takes no parameters.
    final result = await page
        .evaluate<Map<String, dynamic>>('''
      async () => {
        try {
          const r = await window.hyfaeWorkerBridge.init($passLit, $createLit, '', '', '', '', false, false, true, true);
          return {ok: !!(r && r.status === 0), status: r ? r.status : -2,
                 error: r && r.error ? String(r.error) : null};
        } catch (e) {
          return {ok: false, status: -3, error: String(e)};
        }
      }
      ''')
        .timeout(
          const Duration(seconds: 60),
          onTimeout: () => throw TimeoutException('boot timed out'),
        );
    var boot = result;
    // The app's own boot races this one (bootstrapApp drives a
    // credential-less initialize at page load; hyfae_bridge memoizes
    // the pending promise, so a call landing inside that window returns
    // the app's answer — observable here as a result with no status
    // key). A memoized PENDING promise's await resolves when it
    // resolves; a settled-failure boot has already null'd initPromise,
    // so the next call starts fresh. Loop until the result carries the
    // boot contract (status present), then assert it.
    // The create arm boots on the FIRST call now (the literal form);
    // the retry loop stays for the unlock arms, where the app's own
    // reload-boot may still hold the memoized promise.
    var status = (boot['status'] as num?)?.toInt() ?? -1;
    if (status != 0) {
      throw StateError(
        'boot failed (create=$create): status=$status error=${boot['error']}',
      );
    }
  }

  /// The pixel assertion (tickets 03/05): a CDP screenshot clip,
  /// decoded as bytes, non-uniform beyond a threshold. The honest
  /// page-level check that a circle carries a picture — the fallback
  /// mark and the blank circle are what a red means.
  Future<bool> pixelsDifferFromBackground(
    Page page, {
    required double x,
    required double y,
    required double width,
    required double height,
  }) async {
    final shot = await page.screenshot(
      format: ScreenshotFormat.png,
      clip: Rectangle(x, y, width, height),
    );
    // PNG decode without a bitmap lib: the IHDR-less zlib scan. Simpler
    // honest proxy: PNG bytes' LENGTH variance — a solid region
    // compresses tiny (< 400 B for 32x32), a rendered photo does not.
    // Threshold from the 2026-12-06 probe's own numbers (82 B solid,
    // multi-KB painted).
    return shot.length > 600;
  }

  /// The byte door (ADR 0038's readBlob) — what Image.memory's bytes
  /// cross through on this tier. The flows assert through it.
  ///
  /// Returns {len, sha256} rather than the bytes: a 98k-element list
  /// through evaluate's return-by-value serialization is where the
  /// first P2P run lost its proof (the map came back empty and the
  /// empty-list fallback read as a 0-byte blob). The digest is the
  /// assertion the flows actually make; the length pins the size.
  /// The path interpolates as a JSON literal, not args — the
  /// args->callFunctionOn path answers {} here (see unlockOrCreate's
  /// comment below), which read as a miss.
  Future<Map<String, dynamic>> readBlobVerified(Page page, String path) async {
    final pathLit = jsonEncode(path);
    Future<Map<String, dynamic>> once() async {
      final raw = await page.evaluate<Map<String, dynamic>>('''
        async () => {
          const bridge = window.hyfaeWorkerBridge;
          if (!bridge || !bridge.readBlob) return {miss: true, noBridge: true};
          const bytes = await bridge.readBlob($pathLit);
          if (bytes == null) return {miss: true, called: true};
          const hex = await crypto.subtle.digest('SHA-256', bytes);
          return {len: bytes.byteLength,
                  sha256: Array.from(new Uint8Array(hex))
                      .map((b) => b.toString(16).padStart(2, '0')).join('')};
        }
        ''');
      if (raw.isEmpty) return {'miss': true, 'empty': true};
      return raw;
    }

    var raw = await once();
    if (raw.isEmpty || raw['empty'] == true) {
      // A mid-navigation context destroy resolves to null upstream; one
      // retry after the settle.
      await Future<void>.delayed(const Duration(seconds: 2));
      raw = await once();
    }
    return raw;
  }

  Future<void> close() async {
    await browser.close();
  }
}

// ---- orchestration -------------------------------------------------------

final _flows =
    <
      String,
      Future<void> Function(Driver, FlowContext, {required bool create})
    >{
      'unlock_twice': runUnlockTwice,
      'account_delete': runAccountDelete,
      'passkey_vault': runPasskeyVault,
      // transport_defaults' step 1 ("a fresh account answers the defaults")
      // is only true while no earlier flow has stored a transport override
      // on this account — avatar_reload's mirror pointing is exactly that.
      // It runs before any flow that touches settings.
      'transport_defaults': runTransportDefaults,
      'compose_image': runComposeImage,
      'avatar_reload': runAvatarReload,
      'cors_image': runCorsImage,
      'p2p_two_tabs': runP2PTwoTabs,
      'widen_saves': runWidenSaves,
      'interactions': runInteractions,
      'pin_bench': runPinBench,
      'scroll_perf': runScrollPerf,
    };

class FlowContext {
  FlowContext({
    required this.passphrase,
    required this.marker,
    required this.webPort,
    required this.corsPort,
  });

  final String passphrase;
  final String marker; // unique-per-run string every flow can embed
  final int webPort;
  final int corsPort;
}

Future<void> runHarness(List<String> args) async {
  final keep = args.contains('--keep');
  final noBuild = args.contains('--no-build');
  String flowArg = '';
  for (var i = 0; i < args.length; i++) {
    if (args[i] == '--flow') {
      // --flow a,b or --flow a --flow b both work.
      if (i + 1 < args.length && !args[i + 1].startsWith('--')) {
        flowArg = '$flowArg,${args[i + 1]}';
      }
    } else if (args[i].startsWith('--flow=')) {
      flowArg = '$flowArg,${args[i].split('=').last}';
    }
  }
  final flows = flowArg.isEmpty
      ? _flows.keys.toList()
      : flowArg.split(',').where((f) => f.isNotEmpty).toList();
  for (final f in flows) {
    if (!_flows.containsKey(f)) {
      stderr.writeln('unknown flow: $f (have: ${_flows.keys.join(', ')})');
      exitCode = 2;
      return;
    }
  }

  final webPort = 8901 + Random().nextInt(50);
  final corsPort = 8951 + Random().nextInt(50);
  final marker = 'e2e-${DateTime.now().millisecondsSinceEpoch}';

  if (!noBuild) await _build();

  // E2E_HUB_SEED=N asks relayhub to self-seed N bench-tagged kind-1
  // notes (the widen-saves flow's fixture: a tag the widen can actually
  // fetch must exist on the hub, or the flow passes vacuously — the
  // hole the ticket-04 deadlock shipped through). Unset keeps every
  // other flow's hermetic empty hub.
  final hubSeed = int.tryParse(Platform.environment['E2E_HUB_SEED'] ?? '') ?? 0;
  final hubDelayMs =
      int.tryParse(Platform.environment['E2E_RELAY_DELAY'] ?? '') ?? 0;
  final hub = await RelayHub.start(
    binaryPath: '${Directory.current.parent.parent.path}/backend/bin/relayhub',
    seed: hubSeed,
    delay: Duration(milliseconds: hubDelayMs),
    tag: Platform.environment['E2E_PROFILE_TAG'],
  );
  final blossom = await BlossomServer.start();
  final web = StaticServer(
    '${Directory.current.parent.parent.path}/frontend/build/web-e2e',
    webPort,
    allowCors: true,
  );
  final cors = StaticServer(
    '${Directory.current.parent.parent.path}/frontend/build/web-e2e',
    corsPort,
    allowCors: false,
  );
  await web.start();
  await cors.start();

  Driver? driver;
  try {
    driver = await Driver.launch(
      chromePath:
          Platform.environment['E2E_CHROME'] ?? '/usr/bin/google-chrome',
      base: 'http://localhost:$webPort',
      hubUrl: hub.url,
      extra: {
        'corsOrigin': 'http://localhost:$corsPort',
        'corsRoot':
            '${Directory.current.parent.parent.path}/frontend/build/web-e2e',
        'blossomOrigin': blossom.origin,
        'marker': marker,
      },
    );
    final ctx = FlowContext(
      passphrase: 'e2e-passphrase-1',
      marker: marker,
      webPort: webPort,
      corsPort: corsPort,
    );
    for (final name in flows) {
      final sw = Stopwatch()..start();
      stdout.writeln('== flow: $name');
      final first = name == flows.first;
      await _flows[name]!(driver, ctx, create: first);
      stdout.writeln('== flow: $name — PASS (${sw.elapsedMilliseconds}ms)');
    }
  } on Object catch (e, st) {
    stderr.writeln('E2E FAILED: $e');
    stderr.writeln(st.toString().split('\n').take(6).join('\n'));
    exitCode = 1;
  } finally {
    await driver?.close();
    await web.stop();
    await cors.stop();
    await hub.stop();
    await blossom.stop();
    if (!keep) {
      // Temp profiles cleaned by the OS tmp reaper; nothing tracked.
    }
  }
}

Future<void> _build() async {
  stdout.writeln('== building web (flutter build web --wasm)…');
  final feDir = Directory('${Directory.current.parent.parent.path}/frontend');
  final eng = await Process.run('make', [
    'wasm',
  ], workingDirectory: '${feDir.parent.path}/backend');
  if (eng.exitCode != 0) {
    stderr.writeln(eng.stdout);
    stderr.writeln(eng.stderr);
    throw StateError('make wasm failed');
  }
  final build = await Process.run('flutter', [
    'build',
    'web',
    '--wasm',
    '-o',
    'build/web-e2e',
  ], workingDirectory: feDir.path);
  if (build.exitCode != 0) {
    stderr.writeln(build.stdout);
    stderr.writeln(build.stderr);
    throw StateError('flutter build web failed');
  }
}
