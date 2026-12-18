import 'dart:async';
import 'dart:convert';
import 'dart:math';

import 'package:crypto/crypto.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';
import 'package:http/http.dart' as http;
import 'package:shared_preferences/shared_preferences.dart';

import '../app_stamp.dart';
import 'graph_telemetry_snapshot.dart';
import 'telemetry_file.dart';

/// The client half of user-testing ticket 08: the same events ticket 07 put
/// on screen get a second consumer - a batched POST to the collector the
/// owner hosts. Study builds with an endpoint start enabled; the Diagnostics
/// switch turns sharing off and drops pending data. Endpointless builds stay
/// disabled.
///
/// Arbitrary content is structurally excluded: [TelemetryEvent] is a closed
/// class with a fixed [TelemetryEvent.toJson] key set, so an event cannot
/// attach a free-form payload, search term, or article body. The study's
/// graph event is a separate closed exception containing per-install aliases,
/// relay hosts, trust tags, and counts; names, pubkeys, note IDs, and content
/// bodies have no fields. The file collector drops `graph` as unknown, while
/// the study ingester validates and normalizes that nested schema too.
///
/// Identity is a per-install random id in prefs, never the npub: an npub in
/// the collector's files would join the usage log against the public relay
/// record of the same person, which is the exact move this app argues
/// against. [rotateInstallId] exists for the account-delete flow the app
/// does not have yet; when it lands, it calls this before wiping identity.

/// One telemetry line. Closed on purpose: arbitrary content has nowhere to
/// attach. The typed [graph] exception carries aliases and counts only, and
/// both collectors independently enforce their own wire allowlists.
class TelemetryEvent {
  /// A screen appeared ([op] `in`) or was left (`out`); the screen names are
  /// the app's own route names, never anything a user typed.
  const TelemetryEvent.nav(this.screen, {required this.op})
    : kind = 'nav',
      module = null,
      result = null,
      latencyMs = null,
      rows = null,
      diagKind = null,
      message = null,
      detail = null,
      graph = null;

  const TelemetryEvent.op({
    required this.module,
    required this.op,
    required this.result,
    this.latencyMs,
  }) : kind = 'op',
       screen = null,
       rows = null,
       diagKind = null,
       message = null,
       detail = null,
       graph = null;

  const TelemetryEvent.query({
    required this.module,
    required this.op,
    required this.rows,
  }) : kind = 'query',
       screen = null,
       result = null,
       latencyMs = null,
       diagKind = null,
       message = null,
       detail = null,
       graph = null;

  /// The wire volume of one engine round trip: request + response
  /// payload byte counts (identity-presentation ticket 01's "how much
  /// data per day"). rows carries the byte count - the ingester reads
  /// it as the value; the daily counter buckets it per day.
  const TelemetryEvent.bytes({required int byteCount})
    : kind = 'bytes',
      screen = null,
      module = null,
      op = null,
      result = null,
      latencyMs = null,
      rows = byteCount,
      diagKind = null,
      message = null,
      detail = null,
      graph = null;

  const TelemetryEvent.diag({
    required this.diagKind,
    this.module,
    this.op,
    this.message,
    this.detail,
  }) : kind = 'diag',
       screen = null,
       result = null,
       latencyMs = null,
       rows = null,
       graph = null;

  const TelemetryEvent.graph(this.graph)
    : kind = 'graph',
      screen = null,
      module = null,
      op = null,
      result = null,
      latencyMs = null,
      rows = null,
      diagKind = null,
      message = null,
      detail = null;

  const TelemetryEvent.boot({required this.op, required this.latencyMs})
    : kind = 'boot',
      screen = null,
      module = null,
      result = null,
      rows = null,
      diagKind = null,
      message = null,
      detail = null,
      graph = null;

  /// nav | op | query | diag | boot - the wire vocabulary of this file.
  final String kind;
  final String? screen;
  final String? module;
  final String? op;

  /// For op events: `ok`, or the DiagnosticsKind name of the failure class
  /// (opError, opTimeout, opRefused, opNoData) - one vocabulary for the
  /// failure taxonomy on screen, in the buffer, and in the collector.
  final String? result;
  final int? latencyMs;
  final int? rows;
  final String? diagKind;

  /// Diag events only: the capped engine/render text ticket 07 already
  /// vetted (engine-authored, 400-rune cap, first-line for render errors).
  final String? message;
  final String? detail;

  /// Enabled field-study graph snapshot; aliases and counts only.
  final TelemetryGraphSnapshot? graph;

  /// The fixed key set. Keep in step with `knownFields` in
  /// backend/cmd/hyfcollect/main.go - the collector drops anything outside
  /// its copy of this list, so a key added here without the twin is silently
  /// dropped at the server, which is the safe direction of the mistake.
  ///
  /// [build] and [tier] are the field-study spec's additions: they ride
  /// every line, resolved once per process by the service (the stamp and the
  /// platform cannot vary within a run), so they are parameters here rather
  /// than fields on the event - the closed-class no-payload guarantee stays
  /// untouched. An empty [build] (dev builds, tests, any build the script
  /// did not make) is omitted rather than sent as an empty string.
  Map<String, Object?> toJson({
    required String installId,
    DateTime? at,
    String? build,
    String? tier,
  }) {
    return <String, Object?>{
      'v': 1,
      'ts': (at ?? DateTime.now().toUtc()).toIso8601String(),
      'installId': installId,
      'kind': kind,
      if (screen != null) 'screen': screen,
      if (module != null) 'module': module,
      if (op != null) 'op': op,
      if (result != null) 'result': result,
      if (latencyMs != null) 'latencyMs': latencyMs,
      if (rows != null) 'rows': rows,
      if (diagKind != null) 'diagKind': diagKind,
      if (message != null) 'message': message,
      if (detail != null) 'detail': detail,
      if (graph != null) 'graph': graph!.toJson(),
      if (build != null && build.isNotEmpty) 'build': build,
      if (tier != null && tier.isNotEmpty) 'tier': tier,
    };
  }
}

class TelemetryService extends ChangeNotifier {
  TelemetryService._();

  static final TelemetryService instance = TelemetryService._();

  /// How many unsent events the buffer holds: 2000 small JSON lines is far
  /// more than a session produces between successful flushes, so the drop
  /// that happens past the cap is the runaway-loop case the bound exists
  /// for. Same value bounds the pending file, which is a rewrite of this
  /// list rather than a second store.
  static const int pendingCapacity = 2000;

  /// The collector, set at build time with
  /// `--dart-define=TELEMETRY_URL=https://...`. Empty (the default) means
  /// "this build sends nothing, ever" - debug builds and CI never ship a
  /// URL by accident, and the user-testing build is the one that does.
  static const String endpoint = String.fromEnvironment('TELEMETRY_URL');

  /// Test seam: the flush path reads [_endpoint], so suites can point it at
  /// a MockClient URL without a dart-define (and CI can prove the send
  /// exists without shipping one).
  @visibleForTesting
  static String? endpointOverride;

  /// Optional bearer token matching the ingester's `-token`/`INGEST_TOKEN`.
  static const String ingestToken = String.fromEnvironment('INGEST_TOKEN');

  @visibleForTesting
  static String? ingestTokenOverride;

  Map<String, String> get collectorAuthHeaders {
    final token = ingestTokenOverride ?? ingestToken;
    return <String, String>{
      if (token.isNotEmpty) 'Authorization': 'Bearer $token',
    };
  }

  /// Test seam: the pending file's absolute path, so a suite can observe
  /// the carry-on-start and clear-on-flush behavior against a real file in
  /// a temp directory instead of the app's support dir.
  @visibleForTesting
  static String? testPendingPath;

  String get _endpoint => endpointOverride ?? endpoint;

  Uri? get _collectorOrigin {
    final Uri collector = Uri.tryParse(_endpoint) ?? Uri();
    if (_endpoint.isEmpty || !collector.hasScheme || !collector.hasAuthority) {
      return null;
    }
    return Uri(
      scheme: collector.scheme,
      host: collector.host,
      port: collector.hasPort ? collector.port : null,
    );
  }

  /// Base URL for the matching `/v1/report` endpoint. REPORT_URL remains an
  /// override in the report flow; the ordinary study build needs only
  /// TELEMETRY_URL instead of two copies of the same collector address.
  String get reportBaseUrl => _collectorOrigin?.toString() ?? '';

  /// The field-study survey URL for this install: the collector hosts the
  /// survey on the same origin, linked only by the random install ID.
  Uri? get surveyUrl {
    final Uri? origin = _collectorOrigin;
    if (origin == null) return null;
    return origin.replace(
      path: '/survey',
      queryParameters: <String, String>{'installId': _installId ?? ''},
    );
  }

  /// The build this binary was stamped with ([AppStamp.stamp]) and the tier
  /// it actually runs on ([_tierOf]). Resolved once, here, because neither
  /// varies within a process; the field-study spec's build/tier breakdown
  /// keys off these two fields on every line. The stamp is deliberately read
  /// through the same const the About screen shows - no seam to rewrite.
  static String get build =>
      buildOverride.isNotEmpty ? buildOverride : AppStamp.stamp;

  /// Test seam: a suite can stand in for a stamped build without a
  /// dart-define (the stamp itself has none, and the default stays empty -
  /// an unstamped line omits the key).
  @visibleForTesting
  static String buildOverride = '';

  /// Test seam: production reads [defaultTargetPlatform]; a suite can stand
  /// in for "this is the browser build" without running under a browser.
  @visibleForTesting
  static TargetPlatform? Function() tierOverride = () => null;

  static String get _tier =>
      kIsWeb ? 'web' : _tierOf(tierOverride() ?? defaultTargetPlatform);

  /// One lowercase word per tier - the vocabulary the study's tier
  /// breakdown groups by, written to be stable across releases rather than
  /// pretty.
  static String _tierOf(TargetPlatform platform) {
    switch (platform) {
      case TargetPlatform.android:
        return 'android';
      case TargetPlatform.fuchsia:
        return 'fuchsia';
      case TargetPlatform.iOS:
        return 'ios';
      case TargetPlatform.linux:
        return 'linux';
      case TargetPlatform.macOS:
        return 'macos';
      case TargetPlatform.windows:
        return 'windows';
    }
  }

  static const String _installIdKey = 'telemetry_install_id';
  static const String _graphSaltKey = 'telemetry_graph_salt';
  static const String _enabledKey = 'telemetry_share_enabled';

  /// Pre-start events, few by nature (boot is short) and capped so a service
  /// that never starts cannot grow. Spliced into the buffer once the install
  /// id is loaded, so a boot failure is never lost to the race with prefs.
  static const int _earlyCapacity = 64;
  // The daily counters (the sweep's product-insights grilling, Q3):
  // every event bumps its metric's count for today - the "how much per
  // day" answers the owner asked for, kept in prefs so they survive
  // restarts. The flush appends one daily summary line and rolls the
  // counters into the new day; the raw events keep the existing
  // buffer lifecycle.
  static const String _dailyKey = 'telemetry_daily';
  Map<String, int> _daily = <String, int>{};
  String _dailyDay = '';

  final List<String> _pending = <String>[];
  final List<TelemetryEvent> _early = <TelemetryEvent>[];
  final Random _rng = Random();
  final Stopwatch _uptime = Stopwatch()..start();

  http.Client? _injected;
  http.Client? _owned;
  Timer? _timer;
  TelemetryFileStore? _file;
  bool _started = false;
  bool _carried = false;
  bool _sending = false;

  /// Study builds default on when an endpoint exists; endpointless builds and
  /// an explicit off stay disabled. Off means no buffering, flush timer, or
  /// pending-file read.
  bool _enabled = false;
  String? _installId;
  String? _graphSalt;

  bool get shareEnabled => _enabled;

  @visibleForTesting
  String get installId => _installId ?? '';

  /// The encoded pending batch, oldest first - test surface, and honest
  /// about the wire form.
  List<String> get pendingSnapshot => List<String>.unmodifiable(_pending);

  /// Size of that batch without materializing a copy of it.
  int get pendingCount => _pending.length;

  http.Client get _http => _injected ?? (_owned ??= http.Client());

  /// Called once from main(): loads (or mints) the install id, applies the
  /// stored off preference or the build default, carries the previous run's
  /// file only when sharing is on, and starts the flush timer only then.
  /// Safe to call twice; the second call is a no-op.
  Future<void> start() async {
    if (_started) return;
    _started = true;
    _uptime.start();
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      _enabled = prefs.getBool(_enabledKey) ?? _endpoint.isNotEmpty;
      _installId =
          prefs.getString(_installIdKey) ?? await _mintInstallId(prefs);
      _graphSalt =
          prefs.getString(_graphSaltKey) ?? await _mintGraphSalt(prefs);
    } on Object {
      // No platform store (a test that forgot the mock, a tier where prefs
      // threw): run in-memory with a minted id. Telemetry is not allowed to
      // be the reason anything else fails.
      _installId = _randomInstallId();
      _graphSalt = _randomInstallId();
    }
    if (_enabled) {
      await _ensureFlushing();
    }
    await _loadDaily();
    _spliceEarly();
    if (!_enabled) await _dropPending();
    notifyListeners();
  }

  Future<String> _mintInstallId(SharedPreferences prefs) async {
    final String id = _randomInstallId();
    await prefs.setString(_installIdKey, id);
    return id;
  }

  Future<String> _mintGraphSalt(SharedPreferences prefs) async {
    final String salt = _randomInstallId();
    await prefs.setString(_graphSaltKey, salt);
    return salt;
  }

  /// Stable within this install, unlinkable across installs: the random salt
  /// never leaves the device. Raw pubkeys and relay URLs are not telemetry
  /// identifiers; only this 48-bit display alias is buffered.
  String graphAlias(String value, {required String prefix}) {
    final String input = '${_graphSalt ?? _installId ?? ''}:$value';
    final String digest = sha256.convert(utf8.encode(input)).toString();
    return '${prefix}_${digest.substring(0, 12)}';
  }

  /// 16 random bytes, hex: enough to make two installs never collide, short
  /// enough to eyeball in a log line. Random.secure, not the jitter RNG:
  /// this value is the pseudonym the whole privacy story rests on.
  static String _randomInstallId() {
    final Random secure = Random.secure();
    final StringBuffer sb = StringBuffer();
    for (int i = 0; i < 16; i++) {
      sb.write(secure.nextInt(256).toRadixString(16).padLeft(2, '0'));
    }
    return sb.toString();
  }

  /// Rotates the pseudonym so the next install's events join under a new id,
  /// and drops the unsent batch - those lines carry the old id and must not
  /// be resent under the new one. The account-delete flow the app does not
  /// have yet is this method's caller; nothing else should rotate.
  Future<void> rotateInstallId() async {
    await _dropPending();
    _installId = _randomInstallId();
    _graphSalt = _randomInstallId();
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      await prefs.setString(_installIdKey, _installId!);
      await prefs.setString(_graphSaltKey, _graphSalt!);
    } on Object {
      // in-memory rotation; see start()'s comment
    }
    notifyListeners();
  }

  /// The Settings → Diagnostics switch - the explicit act the field-study
  /// spec requires before anything leaves the device. Off means the next
  /// flush does not happen AND the pending batch is dropped rather than held
  /// (the ticket's own test): "off" that secretly keeps a batch to send if
  /// you change your mind would not survive the privacy reading of this
  /// screen.
  Future<void> setShareEnabled(bool on) async {
    _enabled = on;
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      await prefs.setBool(_enabledKey, on);
    } on Object {
      // the switch still works for this session without a store
    }
    if (on) {
      await _ensureFlushing();
    } else {
      await _dropPending();
    }
    notifyListeners();
  }

  Future<void> _ensureFlushing() async {
    if (!_endpoint.isNotEmpty || !_started) return;
    _file ??= await TelemetryFileStore.open(overridePath: testPendingPath);
    if (!_carried) {
      _carried = true;
      // The previous run's unsent batch (native tiers; the stub answers
      // empty). They were encoded with the install id that persisted, so
      // they rejoin the buffer as-is.
      for (final String line in await _file!.readPendingLines()) {
        _appendLine(line);
      }
    }
    _timer ??= Timer(_firstDelay, _onTimer);
  }

  Duration get _firstDelay => Duration(seconds: 15 + _rng.nextInt(10));

  Duration get _cycleDelay => Duration(seconds: 40 + _rng.nextInt(40));

  void _onTimer() {
    unawaited(_flushAndReschedule());
  }

  Future<void> _flushAndReschedule() async {
    await flushNow();
    if (_enabled && _endpoint.isNotEmpty) {
      _timer = Timer(_cycleDelay, _onTimer);
    }
  }

  /// Records a screen transition ([enter] false means popped away from).
  void recordNav(String screen, {bool enter = true}) {
    _enqueue(TelemetryEvent.nav(screen, op: enter ? 'in' : 'out'));
  }

  /// One engine round trip, from EngineHelper - the choke point that knows
  /// the op name and its latency. [result] is `ok` or a DiagnosticsKind name.
  void recordOp({
    required String module,
    required String op,
    required String result,
    int? latencyMs,
  }) {
    _enqueue(
      TelemetryEvent.op(
        module: module,
        op: op,
        result: result,
        latencyMs: latencyMs,
      ),
    );
  }

  /// The page size of a successful query ("feed page sizes" on the ticket's
  /// list): a number, never the rows.
  void recordQuery({
    required String module,
    required String op,
    required int rows,
  }) {
    _enqueue(TelemetryEvent.query(module: module, op: op, rows: rows));
  }

  /// The mirror of one diagnostics entry - error families by module, render
  /// errors, boot failures, the works. The text was vetted and capped by
  /// ticket 07 on its way into the buffer; it arrives already safe.
  void recordDiag({
    required String diagKind,
    String? module,
    String? op,
    String? message,
    String? detail,
  }) {
    _enqueue(
      TelemetryEvent.diag(
        diagKind: diagKind,
        module: module,
        op: op,
        message: message,
        detail: detail,
      ),
    );
  }

  /// The wire volume of one engine round trip (the sweep's
  /// product-insights ticket 01, the "how much data per day" group).
  void recordBytes(int byteCount) {
    if (byteCount <= 0) return;
    _enqueue(TelemetryEvent.bytes(byteCount: byteCount));
  }

  /// One pseudonymous researcher-view graph snapshot. The closed payload
  /// carries aliases, public relationship structure, relay hosts, trust tags,
  /// and counts; names, pubkeys, note ids, and content have no wire fields.
  void recordGraph(TelemetryGraphSnapshot snapshot) {
    _enqueue(TelemetryEvent.graph(snapshot));
    // Changed snapshots are much larger than ordinary events. Keep only the
    // newest eight while a collector is unreachable; the ordinary event cap
    // still applies independently.
    var seen = 0;
    for (var i = _pending.length - 1; i >= 0; i--) {
      if (!_pending[i].contains('"kind":"graph"')) continue;
      seen++;
      if (seen > 8) _pending.removeAt(i);
    }
  }

  /// Cold-start timing and friends, measured from [start]'s uptime clock.
  void recordBoot({required String op, required int latencyMs}) {
    _enqueue(TelemetryEvent.boot(op: op, latencyMs: latencyMs));
  }

  int get uptimeMs => _uptime.elapsedMilliseconds;

  void _enqueue(TelemetryEvent event) {
    if (_installId == null) {
      // before start() finished loading prefs: hold briefly, splice later.
      if (_early.length < _earlyCapacity) _early.add(event);
      return;
    }
    if (!_enabled) return; // off means not even buffered
    _appendLine(_encode(event));
    _bumpDaily(event);
  }

  /// The daily counter's metric name for one event: kind, or
  /// kind.module.op when the kind carries a module - the same
  /// vocabulary the ingester normalizes to.
  String _metricOf(TelemetryEvent event) {
    String metric = event.kind;
    if (event.module != null && event.module!.isNotEmpty) {
      metric += '.${event.module}';
      if (event.op != null && event.op!.isNotEmpty) metric += '.${event.op}';
    } else if (event.screen != null && event.screen!.isNotEmpty) {
      metric += '.${event.screen}';
    }
    return metric;
  }

  /// Bumps today's counter for one event; rolls the counters at the
  /// day boundary (yesterday's counters flush as their own summary
  /// line before the reset, so a day boundary mid-session never loses
  /// the day's totals).
  void _bumpDaily(TelemetryEvent event) {
    final String day = DateTime.now().toUtc().toIso8601String().substring(
      0,
      10,
    );
    if (_dailyDay != day) {
      if (_dailyDay.isNotEmpty && _daily.isNotEmpty) {
        _appendLine(_dailySummaryLine(_dailyDay, _daily));
      }
      _dailyDay = day;
      _daily = <String, int>{};
    }
    final String metric = _metricOf(event);
    _daily[metric] = (_daily[metric] ?? 0) + 1;
    _persistDaily();
  }

  /// One daily summary line in the ingester's normalized shape: the
  /// per-metric counts ride attrs, the value is the day's total event
  /// count.
  String _dailySummaryLine(String day, Map<String, int> metrics) {
    int total = 0;
    metrics.forEach((_, int count) => total += count);
    return jsonEncode(
      _stamp(<String, Object?>{
        'v': 1,
        'ts': DateTime.now().toUtc().toIso8601String(),
        'installId': _installId,
        'kind': 'daily',
        'op': day,
        'rows': total,
        'metrics': metrics,
      }),
    );
  }

  /// Persists the daily counters (the day key and the metric counts
  /// ride one JSON blob in prefs).
  Future<void> _persistDaily() async {
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      await prefs.setString(
        _dailyKey,
        jsonEncode(<String, Object?>{'day': _dailyDay, 'metrics': _daily}),
      );
    } on Object {
      // No platform store: the counters degrade to in-memory, same
      // posture start() takes.
    }
  }

  /// Loads the persisted daily counters at start(); a counter whose
  /// day is not today belongs to yesterday - it flushes as its own
  /// summary line on the next flush, then the counters start fresh.
  Future<void> _loadDaily() async {
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      final String? raw = prefs.getString(_dailyKey);
      if (raw == null || raw.isEmpty) return;
      final Map<String, Object?> decoded =
          jsonDecode(raw) as Map<String, Object?>;
      final String day = decoded['day']?.toString() ?? '';
      final Object? metrics = decoded['metrics'];
      if (metrics is Map) {
        _daily = <String, int>{
          for (final entry in metrics.entries)
            entry.key.toString(): (entry.value as num?)?.toInt() ?? 0,
        };
        _dailyDay = day;
      }
    } on Object {
      // Corrupt daily state is dropped, never surfaced: the raw
      // buffer is the source of truth the flush already trusts.
    }
  }

  void _spliceEarly() {
    if (_installId == null || !_enabled || _early.isEmpty) {
      _early.clear();
      return;
    }
    for (final TelemetryEvent event in _early) {
      _appendLine(_encode(event));
    }
    _early.clear();
  }

  /// The wire form of one event: [TelemetryEvent.toJson] with the
  /// process-wide [build] and [tier] stamped in. The one encoding path -
  /// the daily summary runs through [_stamp] for the same fields - so a
  /// future field lands everywhere or nowhere.
  String _encode(TelemetryEvent event) =>
      jsonEncode(_stamp(event.toJson(installId: _installId!)));

  /// Adds the study's cohort fields to one outgoing line map.
  Map<String, Object?> _stamp(Map<String, Object?> line) => <String, Object?>{
    ...line,
    if (build.isNotEmpty) 'build': build,
    'tier': _tier,
  };

  void _appendLine(String line) {
    _pending.add(line);
    final int overflow = _pending.length - pendingCapacity;
    if (overflow > 0) _pending.removeRange(0, overflow);
  }

  Future<void> _dropPending() async {
    _pending.clear();
    _early.clear();
    await _file?.clear();
  }

  /// Sends the buffered batch now. A non-2xx or a throw keeps the batch for
  /// the next tick - a collector behind a flaky VPN is normal during a test,
  /// and the bound, not the drop, is what keeps that safe.
  Future<void> flushNow() async {
    if (!_enabled || !_endpoint.isNotEmpty || _sending || _pending.isEmpty) {
      return;
    }
    _sending = true;
    final List<String> batch = List<String>.from(_pending);
    try {
      // Checkpoint before the network: a send that succeeds and a crash
      // before the clear would lose the batch, so the file is written first
      // and emptied after - a double-send beats a silent loss, and the
      // collector's day files are append-only with the client's ts inside.
      await _file?.writePendingLines(batch);
      final http.Response response = await _http.post(
        Uri.parse(_endpoint),
        headers: <String, String>{
          ...collectorAuthHeaders,
          'content-type': 'application/x-ndjson',
        },
        body: batch.join('\n'),
      );
      if (response.statusCode >= 200 && response.statusCode < 300) {
        // The study endpoint accepts a batch even when individual lines fail
        // validation. Do not let a 200 hide a silently rejected graph line.
        try {
          final result = jsonDecode(response.body);
          if (result is Map && (result['rejected'] as num? ?? 0) > 0) {
            debugPrint(
              'telemetry collector rejected ${result['rejected']} lines',
            );
          }
        } on Object {
          // The file collector has a different response shape; no warning.
        }
        // Drop exactly what was sent; events recorded during the await stay
        // for the next batch. min() because the capacity drop may have
        // shrunk the list past the snapshot while the POST was in flight.
        final int sent = _pending.length < batch.length
            ? _pending.length
            : batch.length;
        _pending.removeRange(0, sent);
        if (_pending.isEmpty) {
          await _file?.clear();
        } else {
          await _file?.writePendingLines(_pending);
        }
      }
    } on Object {
      // keep the batch; the file already mirrors it
    } finally {
      _sending = false;
    }
  }

  /// Test isolation only: the singleton survives between tests, so suites
  /// reset in setUp - same reason (and same shape) as DiagnosticsStore's.
  @visibleForTesting
  Future<void> reset() async {
    _timer?.cancel();
    _timer = null;
    await _file?.clear();
    _file = null;
    _pending.clear();
    _early.clear();
    _started = false;
    _carried = false;
    _sending = false;
    _enabled = false;
    _installId = null;
    _graphSalt = null;
    notifyListeners();
  }

  /// Test seam: the HTTP client. Production leaves it null and gets its own;
  /// tests inject `package:http/testing.dart`'s MockClient.
  @visibleForTesting
  set client(http.Client? value) {
    _injected = value;
  }
}

/// The nav hook: the app's routes are pushed as MaterialPageRoute without
/// names, so the screens worth counting carry a
/// `settings: RouteSettings(name: ...)` and this observer records exactly
/// those (pushes without a name - dialogs, sheets, pickers - stay invisible;
/// ledgered in the ticket file). One instance, installed on the app's
/// MaterialApp.
class TelemetryNavObserver extends NavigatorObserver {
  @override
  void didPush(Route<dynamic> route, Route<dynamic>? previousRoute) {
    final String? name = route.settings.name;
    if (name != null && name.isNotEmpty) {
      TelemetryService.instance.recordNav(name, enter: true);
    }
  }

  @override
  void didPop(Route<dynamic> route, Route<dynamic>? previousRoute) {
    final String? name = route.settings.name;
    if (name != null && name.isNotEmpty) {
      TelemetryService.instance.recordNav(name, enter: false);
    }
  }
}
