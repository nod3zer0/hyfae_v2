import 'dart:async';
import 'dart:convert';
import 'dart:math';

import 'package:crypto/crypto.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';
import 'package:http/http.dart' as http;
import 'package:shared_preferences/shared_preferences.dart';

import '../app_stamp.dart';
import 'cohort_telemetry.dart';
import 'graph_telemetry_snapshot.dart';
import 'network_health_telemetry.dart';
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
      graph = null,
      health = null,
      cohort = null;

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
       graph = null,
       health = null,
       cohort = null;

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
       graph = null,
       health = null,
       cohort = null;

  /// Request + response JSON bytes exchanged with the in-process engine.
  /// This is not relay traffic. rows carries the byte count - the ingester
  /// reads it as the value; the daily counter buckets it per day.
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
      graph = null,
      health = null,
      cohort = null;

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
       graph = null,
       health = null,
       cohort = null;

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
      detail = null,
      health = null,
      cohort = null;

  const TelemetryEvent.health(this.health)
    : kind = 'health',
      screen = null,
      module = null,
      op = null,
      result = null,
      latencyMs = null,
      rows = null,
      diagKind = null,
      message = null,
      detail = null,
      graph = null,
      cohort = null;

  const TelemetryEvent.cohort(this.cohort)
    : kind = 'cohort',
      screen = null,
      module = null,
      op = null,
      result = null,
      latencyMs = null,
      rows = null,
      diagKind = null,
      message = null,
      detail = null,
      graph = null,
      health = null;

  const TelemetryEvent.boot({required this.op, required this.latencyMs})
    : kind = 'boot',
      screen = null,
      module = null,
      result = null,
      rows = null,
      diagKind = null,
      message = null,
      detail = null,
      graph = null,
      health = null,
      cohort = null;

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

  /// Sanitized relay connectivity and read/write evidence.
  final TelemetryNetworkHealthSnapshot? health;

  /// Identifiable first-cohort names, keys, follows, posts, and provenance.
  final CohortSnapshot? cohort;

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
      if (health != null) 'health': health!.toJson(),
      if (cohort != null) 'cohort': cohort!.toJson(),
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

  /// One POST stays well below the collector's body limit even when the
  /// queue contains large diagnostics. Backlog drains on later cycles rather
  /// than turning recovery into a burst of oversized requests.
  static const int maxBatchEvents = 250;
  static const int maxBatchBytes = 512 * 1024;

  @visibleForTesting
  static Duration uploadTimeout = const Duration(seconds: 15);
  @visibleForTesting
  static Duration retryBaseDelay = const Duration(seconds: 60);
  @visibleForTesting
  static Duration retryMaxDelay = const Duration(minutes: 15);
  @visibleForTesting
  static bool retryJitter = true;
  @visibleForTesting
  static DateTime Function() clock = DateTime.now;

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
  DateTime? _accountReadyAt;

  http.Client? _injected;
  http.Client? _owned;
  Timer? _timer;
  Timer? _checkpointTimer;
  Future<void> _persistentWrites = Future<void>.value();
  TelemetryFileStore? _file;
  bool _started = false;
  bool _carried = false;
  bool _sending = false;
  int _consecutiveFailures = 0;
  DateTime? _retryNotBefore;
  Duration? _nextTimerDelay;
  DateTime? _lastUploadAttemptAt;
  DateTime? _lastUploadSuccessAt;
  String? _lastUploadError;
  int _lastRejectedLines = 0;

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

  DateTime? get lastUploadAttemptAt => _lastUploadAttemptAt;
  DateTime? get lastUploadSuccessAt => _lastUploadSuccessAt;
  String? get lastUploadError => _lastUploadError;
  int get lastRejectedLines => _lastRejectedLines;
  bool get retryWaiting =>
      _retryNotBefore != null && clock().isBefore(_retryNotBefore!);

  DateTime? get retryNotBefore => _retryNotBefore;
  @visibleForTesting
  int get consecutiveFailures => _consecutiveFailures;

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
      // The previous run's unsent batch rejoins as-is: its lines already
      // carry the install id that persisted with them.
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
    final DateTime? blocked = _retryNotBefore;
    if (blocked != null && clock().isBefore(blocked)) {
      _timer = Timer(blocked.difference(clock()), _onTimer);
      return;
    }
    await flushNow();
    if (_enabled && _endpoint.isNotEmpty) {
      _timer = Timer(_nextTimerDelay ?? _cycleDelay, _onTimer);
    }
  }

  Duration _failureDelay(http.Response? response) {
    final int shift = min(_consecutiveFailures - 1, 6);
    final int capped = min(
      retryMaxDelay.inMilliseconds,
      retryBaseDelay.inMilliseconds * (1 << shift),
    );
    final int half = capped ~/ 2;
    int milliseconds = retryJitter && half > 0
        ? half + _rng.nextInt(half + 1)
        : capped;

    // A collector rate limit is explicit backpressure, not a reason to retry
    // immediately. Honor both delta-seconds and HTTP-date forms.
    final String? retryAfter = response?.headers['retry-after'];
    if (retryAfter != null) {
      final int? seconds = int.tryParse(retryAfter.trim());
      final DateTime? at = seconds == null
          ? DateTime.tryParse(retryAfter)
          : null;
      final int serverMs = seconds != null
          ? seconds * 1000
          : at == null
          ? 0
          : max(0, at.difference(clock()).inMilliseconds);
      milliseconds = max(milliseconds, serverMs);
      if (retryJitter && serverMs > 0) {
        // Retry-After otherwise restarts every blocked participant on the
        // same clock edge. Add up to 10% (bounded at 30s) after the server's
        // deadline; never retry earlier than it asked.
        milliseconds += _rng.nextInt(max(1, min(30000, milliseconds ~/ 10)));
      }
    }
    return Duration(milliseconds: milliseconds);
  }

  void _scheduleCheckpoint() {
    if (_file == null) return;
    _checkpointTimer ??= Timer(const Duration(seconds: 1), () {
      _checkpointTimer = null;
      unawaited(checkpointPending());
    });
  }

  Future<void> _writePersistent(List<String> lines) {
    final List<String> snapshot = List<String>.unmodifiable(lines);
    _persistentWrites = _persistentWrites
        .catchError((Object _) {})
        .then((_) => _file?.writePendingLines(snapshot));
    return _persistentWrites;
  }

  Future<void> _clearPersistent() {
    _checkpointTimer?.cancel();
    _checkpointTimer = null;
    _persistentWrites = _persistentWrites
        .catchError((Object _) {})
        .then((_) => _file?.clear());
    return _persistentWrites;
  }

  /// Forces the latest bounded queue snapshot to durable storage. The timer
  /// normally calls this once per second; tests and lifecycle hooks can await
  /// it directly without waiting for the network flush cadence.
  Future<void> checkpointPending() {
    _checkpointTimer?.cancel();
    _checkpointTimer = null;
    return _writePersistent(_pending);
  }

  static bool isStudyInstrumentation(String module, String operation) =>
      module == 'rendezvous' &&
      (operation == 'studySnapshot' || operation == 'studyCohort');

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
    if (isStudyInstrumentation(module, op)) return;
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
    if (isStudyInstrumentation(module, op)) return;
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

  /// Request + response JSON bytes exchanged with the in-process engine.
  /// This is not relay/network traffic and must not be interpreted as such.
  void recordBytes(int byteCount, {String? module, String? op}) {
    if (byteCount <= 0 ||
        (module != null && op != null && isStudyInstrumentation(module, op))) {
      return;
    }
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
    _scheduleCheckpoint();
  }

  /// One sanitized operational snapshot. Health is separate from graph growth
  /// so latency and connection changes do not create fake social-graph history.
  /// Keep only four while offline; the ordinary queue cap applies independently.
  void recordNetworkHealth(TelemetryNetworkHealthSnapshot snapshot) {
    _enqueue(TelemetryEvent.health(snapshot));
    var seen = 0;
    for (var i = _pending.length - 1; i >= 0; i--) {
      if (!_pending[i].contains('"kind":"health"')) continue;
      seen++;
      if (seen > 4) _pending.removeAt(i);
    }
    _scheduleCheckpoint();
  }

  /// One identifiable cohort observation. Keep only the latest four while
  /// offline; the ordinary bounded queue and the same retry/backoff path as
  /// graph and health carry it to the owner's collector.
  void recordCohort(CohortSnapshot snapshot) {
    _enqueue(TelemetryEvent.cohort(snapshot));
    var seen = 0;
    for (var i = _pending.length - 1; i >= 0; i--) {
      if (!_pending[i].contains('"kind":"cohort"')) continue;
      seen++;
      if (seen > 4) _pending.removeAt(i);
    }
    _scheduleCheckpoint();
  }

  /// Cold-start timing and friends, measured from [start]'s uptime clock.
  void recordBoot({required String op, required int latencyMs}) {
    _enqueue(TelemetryEvent.boot(op: op, latencyMs: latencyMs));
  }

  int get uptimeMs => _uptime.elapsedMilliseconds;

  /// Time since identity readiness when available. New-account recovery and
  /// nickname steps are user onboarding, not engine/network cold-start time.
  int get dataSessionUptimeMs {
    final DateTime? ready = _accountReadyAt;
    if (ready == null) return uptimeMs;
    return max(0, clock().difference(ready).inMilliseconds);
  }

  void markAccountReady() {
    _accountReadyAt ??= clock();
  }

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
    _scheduleCheckpoint();
  }

  Future<void> _dropPending() async {
    _pending.clear();
    _early.clear();
    await _clearPersistent();
  }

  void _uploadFailed(String reason, http.Response? response) {
    _consecutiveFailures++;
    _lastUploadError = reason;
    final Duration delay = _failureDelay(response);
    _retryNotBefore = clock().add(delay);
    _nextTimerDelay = delay;
    notifyListeners();
  }

  /// Sends one bounded batch. Any non-2xx response, timeout, or transport
  /// error keeps it durable for a later retry. Exponential equal-jitter
  /// backoff applies to every caller, including changed graph snapshots, so
  /// instrumentation cannot turn a collector outage into a request storm.
  Future<void> flushNow() async {
    final DateTime? blocked = _retryNotBefore;
    if (!_enabled ||
        !_endpoint.isNotEmpty ||
        _sending ||
        _pending.isEmpty ||
        (blocked != null && clock().isBefore(blocked))) {
      return;
    }
    _sending = true;
    final List<String> batch = <String>[];
    var batchBytes = 0;
    for (final String line in _pending) {
      if (batch.length >= maxBatchEvents) break;
      final int lineBytes = utf8.encode(line).length + 1;
      if (batch.isNotEmpty && batchBytes + lineBytes > maxBatchBytes) break;
      batch.add(line);
      batchBytes += lineBytes;
      if (batchBytes >= maxBatchBytes) break;
    }
    _lastUploadAttemptAt = clock();
    http.Response? response;
    try {
      // Persist before sending. A crash after the collector accepts but
      // before acknowledgement may duplicate a batch; it must never lose it.
      await _writePersistent(batch);
      response = await _http
          .post(
            Uri.parse(_endpoint),
            headers: <String, String>{
              ...collectorAuthHeaders,
              'content-type': 'application/x-ndjson',
            },
            body: batch.join('\n'),
          )
          .timeout(uploadTimeout);
      if (response.statusCode >= 200 && response.statusCode < 300) {
        _lastRejectedLines = 0;
        try {
          final result = jsonDecode(response.body);
          if (result is Map) {
            _lastRejectedLines = (result['rejected'] as num? ?? 0).toInt();
          }
        } on Object {
          // The file collector has a different success response shape.
        }
        if (_lastRejectedLines > 0) {
          debugPrint('telemetry collector rejected $_lastRejectedLines lines');
        }

        // Remove only the acknowledged prefix. If opt-out cleared the queue
        // while this request was in flight, newly collected lines are not
        // mistaken for the old batch.
        var sent = 0;
        while (sent < batch.length &&
            sent < _pending.length &&
            _pending[sent] == batch[sent]) {
          sent++;
        }
        _pending.removeRange(0, sent);
        _consecutiveFailures = 0;
        _retryNotBefore = null;
        _nextTimerDelay = _cycleDelay;
        _lastUploadSuccessAt = clock();
        _lastUploadError = null;
        if (_pending.isEmpty) {
          await _clearPersistent();
        } else {
          await _writePersistent(_pending);
        }
        notifyListeners();
      } else {
        _uploadFailed('http_${response.statusCode}', response);
      }
    } on TimeoutException {
      _uploadFailed('timeout', response);
    } on Object {
      _uploadFailed('unreachable', response);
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
    await _clearPersistent();
    _file = null;
    _pending.clear();
    _early.clear();
    _started = false;
    _carried = false;
    _sending = false;
    _consecutiveFailures = 0;
    _retryNotBefore = null;
    _nextTimerDelay = null;
    _lastUploadAttemptAt = null;
    _lastUploadSuccessAt = null;
    _lastUploadError = null;
    _lastRejectedLines = 0;
    _persistentWrites = Future<void>.value();
    _enabled = false;
    _installId = null;
    _graphSalt = null;
    _accountReadyAt = null;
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
