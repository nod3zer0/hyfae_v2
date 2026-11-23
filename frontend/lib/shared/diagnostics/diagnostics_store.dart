import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/ffi/hyfae_engine.dart';
import '../telemetry/telemetry_service.dart';

/// The client half of user-testing ticket 07 ("nothing fails invisibly"): a
/// process-wide ring buffer of the failures this app SAW, in one place, so a
/// tester's "it just didn't load" has an artifact behind it (Settings →
/// Diagnostics → copy).
///
/// The store is deliberately a singleton, not a provider-owned object: the
/// engine, the render-error builder, and boot all report into it from places
/// with no BuildContext, and a ChangeNotifierProvider would dispose it when
/// any test container went away. It is exposed to widgets through
/// [diagnosticsStoreProvider], a plain Provider, NEVER a
/// ChangeNotifierProvider — the day's runtime is the writer, disposal would
/// eat the buffer with it.
///
/// The privacy line is structural, same argument the backend's log sink
/// makes: [DiagnosticsEntry] has no field a payload could live in, so there
/// is no code path that records request bodies, post text, or anything an
/// author wrote. Entries carry the op that failed, the message it carried,
/// timings, and (for render errors) the exception's first line — see
/// hyfae_error_widget.dart for why a full exception text is not kept.

/// What kind of failure an entry names. The wire word written by
/// [DiagnosticsEntry.toJson] is the enum NAME itself, so renaming a value
/// would silently change the diagnostics vocabulary and break joins across
/// tester submissions (ticket 08) — rename like a protocol field.
enum DiagnosticsKind {
  /// The engine answered an operation with an error event.
  opError,

  /// No answer arrived inside the timeout.
  opTimeout,

  /// The engine refused the request outright (non-zero send status, a
  /// closed event stream, or a send that threw before the request left).
  opRefused,

  /// A query got an ack with no data or an empty payload (ticket 35's
  /// class) — usually "is the real engine loaded?".
  opNoData,

  /// A warning/error line the engine logged itself (backend's log sink).
  engineLog,

  /// A widget threw during build/layout/paint, or an async error escaped.
  renderError,

  /// The engine never came up (identity, store, network stage failure).
  bootError,
}

class DiagnosticsEntry {
  const DiagnosticsEntry({
    required this.at,
    required this.kind,
    required this.message,
    this.module,
    this.operation,
    this.detail,
    this.latencyMs,
  });

  final DateTime at;
  final DiagnosticsKind kind;
  final String message;

  /// The engine module the failure names (e.g. `post`), when one applies.
  final String? module;

  /// The operation (`getFeed`, `log`, `boot`...) when one applies.
  final String? operation;

  /// Optional second line: the render exception's type plus stack head, or
  /// the error attr of an engine log line. Capped like [message].
  final String? detail;

  /// Round-trip time of the failed op, when the entry names one.
  final int? latencyMs;

  Map<String, Object?> toJson() => <String, Object?>{
    'at': at.toUtc().toIso8601String(),
    'kind': kind.name,
    'message': message,
    if (module != null) 'module': module,
    if (operation != null) 'operation': operation,
    if (detail != null) 'detail': detail,
    if (latencyMs != null) 'latencyMs': latencyMs,
  };
}

/// One verbose engine line (relays-as-trackers ticket 08, decision 11): a log
/// record the engine forwarded with its attrs intact, which is exactly why it
/// gets its own type instead of a [DiagnosticsEntry] with a flag on it.
///
/// The point is what this class cannot do. It has NO `toJson`, so
/// [DiagnosticsStore.exportText] cannot include one, and it is not the type
/// [TelemetryService.recordDiag] is ever handed, so no encoded telemetry body
/// can contain one. Two walls, both structural: "verbose never leaves the
/// device" holds because there is no serializer to hold it, not because a
/// filter remembers to drop it. The entry may contain a note body, a search
/// term, or a recipient - that is the whole reason the switch is a hyfdebug
/// build's and off by default.
class VerboseLogEntry {
  const VerboseLogEntry({
    required this.at,
    required this.level,
    required this.message,
    this.module,
    this.error,
    this.attrs,
  });

  final DateTime at;

  /// The record's own level word (`debug`, `info`, `warn`, `error`) - wider
  /// than [DiagnosticsKind], because verbose carries the trace, not the
  /// failure taxonomy.
  final String level;
  final String message;

  /// The engine module the record was tagged with, when it carried one.
  final String? module;

  /// The record's `error` attr, kept apart from the attrs map the way the
  /// vetted entry keeps it: it is the one attr this codebase has a convention
  /// for.
  final String? error;

  /// Everything else the record and its logger carried, as text.
  final Map<String, String>? attrs;
}

class DiagnosticsStore extends ChangeNotifier {
  DiagnosticsStore._();

  static final DiagnosticsStore instance = DiagnosticsStore._();

  /// Ticket 07's N: the buffer is a ring so a runaway failure loop cannot
  /// grow memory, and 256 entries is far more of a repro window than a
  /// tester ever scrolls back through.
  static const int capacity = 256;

  /// Single cap for every text field, in runes. Comfortably longer than any
  /// real log or exception first line; short enough that an accidental
  /// fragment cannot become a content channel.
  static const int textCap = 400;

  /// How many verbose lines the second ring holds. Larger than [capacity]
  /// because verbose is a trace and not a failure list: one engine op emits
  /// several Info lines, so 256 of them cover seconds rather than a session.
  /// The ceiling still matters - each entry's texts are capped and its attr
  /// count is bounded at the producer - and a dev build is not the build that
  /// ships, which is where the extra standing memory is affordable.
  static const int verboseCapacity = 512;

  final List<DiagnosticsEntry> _entries = <DiagnosticsEntry>[];

  /// The verbose half of the buffer: same origin, different type, no mirror.
  /// Kept in its own list rather than mixed into [_entries] so the failure
  /// list stays the failure list - a session with verbose on produces
  /// hundreds of Info lines, and a tester's "what broke" must not have to
  /// scroll through a trace to find out.
  final List<VerboseLogEntry> _verbose = <VerboseLogEntry>[];
  StreamSubscription<EngineEvent>? _engineSub;

  List<DiagnosticsEntry> get entries =>
      List<DiagnosticsEntry>.unmodifiable(_entries);

  List<VerboseLogEntry> get verboseEntries =>
      List<VerboseLogEntry>.unmodifiable(_verbose);

  /// Whether this session has seen a single verbose line. Sticky in practice
  /// without a flag of its own: the ring only ever drops from the front, so
  /// once verbose has arrived the list is never empty again - and the warning
  /// the screen reads from this has to stay up as long as the entries it
  /// warns about are on screen.
  bool get verboseSeen => _verbose.isNotEmpty;

  int get length => _entries.length;

  /// Engine-originated failures, recorded by EngineHelper where the
  /// module/operation/latency live.
  void recordOpError({
    required String module,
    required String operation,
    required String message,
    int? latencyMs,
  }) => _add(
    DiagnosticsKind.opError,
    module: module,
    operation: operation,
    message: message,
    latencyMs: latencyMs,
  );

  void recordOpTimeout({
    required String module,
    required String operation,
    required String message,
    int? latencyMs,
  }) => _add(
    DiagnosticsKind.opTimeout,
    module: module,
    operation: operation,
    message: message,
    latencyMs: latencyMs,
  );

  void recordOpRefused({
    required String module,
    required String operation,
    required String message,
    int? latencyMs,
  }) => _add(
    DiagnosticsKind.opRefused,
    module: module,
    operation: operation,
    message: message,
    latencyMs: latencyMs,
  );

  void recordOpNoData({
    required String module,
    required String operation,
    required String message,
  }) => _add(
    DiagnosticsKind.opNoData,
    module: module,
    operation: operation,
    message: message,
  );

  /// A thrown render error or escaped async error. Say the TYPE of the
  /// exception in [detail]; [message] must already be the safe first line
  /// only (see hyfae_error_widget.dart).
  void recordRenderError({required String message, String? detail}) =>
      _add(DiagnosticsKind.renderError, message: message, detail: detail);

  void recordBootError({required String stage, required String message}) =>
      _add(DiagnosticsKind.bootError, operation: stage, message: message);

  /// Subscribes to the engine's event stream so backend 'log' events (the
  /// Go half of this ticket, cmd/hyfae_ffi/log_sink.go) land in the same
  /// buffer as the client-side ones. Re-attaching replaces the subscription:
  /// app.dart re-attaches on every successful boot, and re-init after a
  /// shutdown hands the app a NEW engine object.
  void attachEngine(HyfaeEngine engine) {
    // The subscription swap is the whole point of re-entry — an additional
    // `if (identical(engine, _engine))` guard would protect nothing.
    final StreamSubscription<EngineEvent>? old = _engineSub;
    _engineSub = engine.events.listen(_onEngineEvent);
    if (old != null) unawaited(old.cancel());
  }

  void _onEngineEvent(EngineEvent event) {
    // The verbose channel is a DIFFERENT EVENT TYPE, not a flag on the log
    // event, and that is the fail-safe half of the wall: a client build that
    // predates this path (or one that forgets to update) drops the entry
    // instead of routing it into the mirrored buffer below. Payload markers
    // travel along for whoever reads an entry out of band, but nothing keys on
    // them.
    if (event.type == 'verboseLog') {
      _addVerbose(event);
      return;
    }
    if (event.type != 'log') return;
    final Object? level = event.payload['level'];
    final Object? message = event.payload['message'];
    if (level is! String || message is! String) return;
    // Mirror to logcat: the engine's native stderr is /dev/null on
    // release builds, and adb logcat is the only capture a connected
    // phone offers without the reader exporting by hand.
    final errorSuffix = event.payload['error'] == null
        ? ''
        : ' | error: ${event.payload['error']}';
    // ignore: avoid_print
    print('[hyfae:$level] $message$errorSuffix');
    // operation is always 'log' from the Go side; keep it in the entry so
    // the backend half reads as one line with the client ones.
    _add(
      DiagnosticsKind.engineLog,
      module: event.module.isEmpty ? null : event.module,
      operation: 'log',
      message: '$level: $message',
      detail: event.payload['error'] as String?,
    );
  }

  /// The verbose half of the engine's log stream: buffer and screen only.
  ///
  /// Read the shape of this method rather than its length — it is [_add]
  /// without the `TelemetryService.instance.recordDiag(...)` line, and that
  /// omission is the containment. Nothing here hands the entry to anything
  /// that could encode it: no mirror, no prefs, no file, no `toJson` on the
  /// type. The engine side guarantees the same thing from the other end by
  /// emitting no vetted `log` event at all while verbose is on.
  void _addVerbose(EngineEvent event) {
    try {
      final Object? level = event.payload['level'];
      final Object? message = event.payload['message'];
      if (level is! String || message is! String) return;
      final Object? error = event.payload['error'];
      final Object? rawAttrs = event.payload['attrs'];
      Map<String, String>? attrs;
      if (rawAttrs is Map) {
        attrs = <String, String>{
          for (final MapEntry<Object?, Object?> e in rawAttrs.entries)
            if (e.key is String && e.value != null)
              e.key! as String: _cap('${e.value}'),
        };
        if (attrs.isEmpty) attrs = null;
      }
      _verbose.add(
        VerboseLogEntry(
          at: DateTime.now().toUtc(),
          level: level,
          message: _cap(message),
          module: event.module.isEmpty ? null : event.module,
          error: error is String && error.isNotEmpty ? _cap(error) : null,
          attrs: attrs,
        ),
      );
      final int overflow = _verbose.length - verboseCapacity;
      if (overflow > 0) _verbose.removeRange(0, overflow);
      notifyListeners();
    } catch (_) {
      // Same reasoning as _add: the thing that records failures must not
      // become a failure. A malformed verbose entry is dropped silently
      // rather than thrown into the stream handler that fed it.
    }
  }

  /// The copy-report bundle, JSON: one document with a timestamp plus the
  /// newest-first entry list. Pretty-printed — its destination is an email
  /// or issue body, and JSON this size is free.
  ///
  /// Verbose entries are NOT in it, and cannot be: [_verbose] holds
  /// [VerboseLogEntry], which has no `toJson`, while this method maps
  /// [DiagnosticsEntry.toJson] over [_entries]. The copy button is the one
  /// affordance on this screen that leads off the device (clipboard, then an
  /// email), so the half of the buffer that may hold private text has no path
  /// into it. The Diagnostics screen says so where the verbose lines render.
  String exportText() {
    // Newest first: a tester reports what just happened, not what happened
    // an hour ago.
    final List<DiagnosticsEntry> ordered = _entries.reversed.toList(
      growable: false,
    );
    const JsonEncoder encoder = JsonEncoder.withIndent('  ');
    return encoder.convert(<String, Object?>{
      'app': 'hyfae',
      'generatedAt': DateTime.now().toUtc().toIso8601String(),
      'entries': ordered.map((DiagnosticsEntry e) => e.toJson()).toList(),
    });
  }

  void _add(
    DiagnosticsKind kind, {
    required String message,
    String? module,
    String? operation,
    String? detail,
    int? latencyMs,
  }) {
    // Called from FlutterError handlers and stream onDone paths: a throw
    // here would be the failure silencing everything that follows it, so
    // the store protects itself before it protects the reader's data.
    try {
      final DiagnosticsEntry entry = DiagnosticsEntry(
        at: DateTime.now().toUtc(),
        kind: kind,
        module: module,
        operation: operation,
        message: _cap(message),
        detail: detail == null ? null : _cap(detail),
        latencyMs: latencyMs,
      );
      _entries.add(entry);
      // Drop from the front; the newest capacity entries are the buffer.
      final int overflow = _entries.length - capacity;
      if (overflow > 0) _entries.removeRange(0, overflow);
      // Ticket 08's second consumer: every entry this buffer keeps is also
      // mirrored to the telemetry service (which decides, from its own
      // opt-out state, whether anything leaves the device). The entry
      // arrives already capped and first-line-safe - ticket 07 vetted it
      // on the way in; the mirror changes nothing, it only copies.
      TelemetryService.instance.recordDiag(
        diagKind: entry.kind.name,
        module: entry.module,
        op: entry.operation,
        message: entry.message,
        detail: entry.detail,
      );
      notifyListeners();
    } catch (e) {
      // This method exists to never throw (see the FlutterError/onDone
      // reasoning above), so the failure is named here rather than
      // re-raised or left silent. debugPrint cannot recurse back into
      // this store, so it's safe even from a diagnostics-recording path.
      debugPrint('diagnostics: record failed: $e');
    }
  }

  static String _cap(String s) =>
      s.length <= textCap ? s : s.substring(0, textCap);

  /// Test isolation only: the singleton survives between tests in one
  /// process, so suites call reset in setUp rather than hoping for order.
  ///
  /// The buffer clears SYNCHRONOUSLY and the subscription is cancelled
  /// after: a caller that does `reset(); recordX();` on one line (the
  /// screenshot harness seeds exactly that way) must not have its fresh
  /// entries deleted by a clear deferred behind a cancel future.
  @visibleForTesting
  Future<void> reset() async {
    final StreamSubscription<EngineEvent>? sub = _engineSub;
    _engineSub = null;
    _entries.clear();
    // Both rings, or a test that turned verbose on would leave the standing
    // warning rendered on the next test's clean screen - and the warning's
    // absence is the case that assertion exists to pin.
    _verbose.clear();
    notifyListeners();
    await sub?.cancel();
  }
}

/// Plain Provider, not ChangeNotifierProvider: see the class comment.
final Provider<DiagnosticsStore> diagnosticsStoreProvider =
    Provider<DiagnosticsStore>((Ref ref) => DiagnosticsStore.instance);
