import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';

import '../../src/core/ffi/hyfae_engine.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../diagnostics/diagnostics_store.dart';
import '../telemetry/telemetry_service.dart';

/// Helper utilities for engine request/response patterns
///
/// Wraps the common pattern of sending a request and waiting for a response,
/// used across 37+ locations in the codebase
class EngineHelper {
  /// Monotonically increasing request id source. A wall-clock
  /// millisecond timestamp collided whenever two calls to the same
  /// module.operation landed in the same millisecond — both waiters'
  /// firstWhere predicates matched the FIRST response to arrive, so
  /// each waiter could consume the other's data while the second
  /// response matched nobody. Burst screens (a feed refresh firing
  /// post.feed + tag aggregates + engagement queries on one frame)
  /// make same-ms collisions routine, so the id is a counter, never
  /// a clock.
  static int _nextRequestId = 0;

  /// Public hand-out from the same monotonic source [sendQuery] uses.
  /// The feed controllers build EngineRequests by hand (they listen on
  /// the shared events stream with their own per-request predicates),
  /// and per-controller counters made two `post.feed` requests with
  /// equal ids in flight consumable by BOTH controllers — deterministic
  /// on feed-screen entry, where the All provider and the tag provider
  /// each minted id 1 from their own counter. One app-wide source: the
  /// id space every waiter filters is one space.
  static int nextRequestId() => ++_nextRequestId;

  /// One-shot latch for the cold-start telemetry line; process-lifetime like
  /// the request counter, with the same test reset the suites need.
  static bool _firstDataRecorded = false;

  @visibleForTesting
  static void resetColdStartForTest() => _firstDataRecorded = false;

  /// Sends a request and waits for the matching response event
  ///
  /// Returns the response event (either 'result' or 'error' type)
  ///
  /// Re-issues the request on a bare TimeoutException, up to [retries]
  /// times — the same contract [sendQuery]'s retries document. Only a
  /// timeout retries: the engine spoke on an error event or a refused
  /// send, and repeating those asks the same question twice. The OPFS
  /// storm log (2026-12-10 16:29) burned every retried read through its
  /// ladder while `profile.get` (this path, 10s) died on its first
  /// timeout, so the ladder moves here where [request] call sites —
  /// which wait on raw events, not payload maps — can opt in too. A
  /// re-issued request must be idempotent at the engine; default 0 keeps
  /// non-idempotent senders exactly where they were.
  static Future<EngineEvent> sendRequest({
    required HyfaeEngine engine,
    required String module,
    required String operation,
    required EngineOperationType type,
    Map<String, Object?>? payload,
    Duration timeout = const Duration(seconds: 4),
    int retries = 0,
  }) async {
    EngineEvent event;
    var attempt = 0;
    while (true) {
      try {
        event = await _sendRequestOnce(
          engine: engine,
          module: module,
          operation: operation,
          type: type,
          payload: payload,
          timeout: timeout,
        );
        break;
      } on TimeoutException {
        if (attempt >= retries) rethrow;
        attempt++;
      }
    }
    return event;
  }

  /// [sendRequest]'s single-attempt body: one subscription, one wait,
  /// one diagnostics/telemetry record per round trip. Split out so the
  /// retry ladder above can re-issue without stacking subscriptions or
  /// double-recording an attempt's timeout (each attempt records its
  /// own — the ladder's shape is the diagnostics buffer showing the
  /// storm, one opTimeout line per burned attempt).
  static Future<EngineEvent> _sendRequestOnce({
    required HyfaeEngine engine,
    required String module,
    required String operation,
    required EngineOperationType type,
    Map<String, Object?>? payload,
    Duration timeout = const Duration(seconds: 4),
  }) async {
    final reqId = ++_nextRequestId;

    // Subscribed *before* send() is awaited: engine.events is a broadcast
    // stream, which never buffers for late subscribers. An engine that
    // can respond synchronously within send() itself (e.g. a test double)
    // would otherwise emit its event with nobody listening yet, and this
    // would wait out the full timeout for an event that already happened.
    //
    // The listener is an explicit subscription, cancelled in whenComplete:
    // .timeout() on firstWhere's future abandons the WAIT but leaves the
    // underlying predicate listener attached to the broadcast stream —
    // for a request whose response never arrives (a dropped request, a
    // slow op) that listener inspected every subsequent event forever.
    // Repeated timeouts accumulated listeners; now the timeout path
    // detaches.
    late final StreamSubscription<EngineEvent> subscription;
    final completer = Completer<EngineEvent>();
    subscription = engine.events.listen(
      (e) {
        if (e.module == module &&
            e.operation == operation &&
            e.requestId == reqId &&
            // 'ack' is what the backend sends for a successful command whose
            // handler returns a nil payload (see cmd/hyfae_ffi/engine.go's
            // handleRequest) — commands with no data to return never produce a
            // 'result' event, so omitting 'ack' here made every such command
            // time out unconditionally regardless of backend speed.
            (e.type == 'result' || e.type == 'error' || e.type == 'ack')) {
          if (!completer.isCompleted) completer.complete(e);
        }
      },
      onError: (Object e) {
        if (!completer.isCompleted) completer.completeError(e);
      },
      onDone: () {
        if (!completer.isCompleted) {
          // Exception, not StateError: StateError implements Error, and
          // the app's catch sites (wiki providers, settings, composers)
          // all catch on Exception — a StateError here would sail past
          // every one of them and crash the screen instead of showing
          // its error state.
          completer.completeError(
            Exception('engine event stream closed before the response'),
          );
        }
      },
    );
    final futureEvent = completer.future.timeout(timeout);

    // User-testing ticket 07: every way this request can FAIL gets recorded
    // into the diagnostics buffer from here, because this is the only place
    // that knows the op name and its round-trip time together. Successful
    // round trips that carry an error event are recorded just below where
    // the event lands.
    final Stopwatch stopwatch = Stopwatch()..start();
    // The refused path below throws AFTER recording; without this flag the
    // catch clause would record its own record a second time.
    bool recorded = false;

    try {
      final int sendStatus = await engine.send(
        EngineRequest(
          requestId: reqId,
          module: module,
          operation: operation,
          type: type,
          payload: payload ?? {},
        ),
      );
      if (sendStatus != 0) {
        // The engine itself refused the request (hy_send_json returns
        // non-zero on a full request buffer or a torn-down engine) — no
        // response event can ever arrive, so fail fast rather than wait
        // out the timeout. The abandoned wait future must be ignored
        // here: a later stream close (onDone) completes its completer
        // with an error nobody listens to anymore, which would surface
        // as an unhandled async error. Exception (not StateError) for
        // the same reason as onDone above.
        futureEvent.ignore();
        DiagnosticsStore.instance.recordOpRefused(
          module: module,
          operation: operation,
          message: 'engine refused request (send status: $sendStatus)',
          latencyMs: stopwatch.elapsedMilliseconds,
        );
        TelemetryService.instance.recordOp(
          module: module,
          op: operation,
          result: 'opRefused',
          latencyMs: stopwatch.elapsedMilliseconds,
        );
        recorded = true;
        throw Exception(
          'engine refused $module.$operation (send status: $sendStatus)',
        );
      }
      final EngineEvent event = await futureEvent;
      if (event.type == 'error') {
        DiagnosticsStore.instance.recordOpError(
          module: module,
          operation: operation,
          message: '${event.payload['message'] ?? 'operation failed'}',
          latencyMs: stopwatch.elapsedMilliseconds,
        );
      }
      // Ticket 08: every round trip gets a telemetry line, ok included —
      // "op latency, op result" is on that ticket's wanted list, and the
      // ok-case is the denominator the error families only mean against.
      // The result word is the DiagnosticsKind name the failure already
      // used, or 'ok'; one vocabulary across buffer, screen and collector.
      TelemetryService.instance.recordOp(
        module: module,
        op: operation,
        result: event.type == 'error' ? 'opError' : 'ok',
        latencyMs: stopwatch.elapsedMilliseconds,
      );
      return event;
    } on TimeoutException {
      // A timeout retires the WAIT and the backend work. Without this the
      // retry ladder keeps the single engine connection busy with answers
      // nobody is waiting for. Cancellation is best-effort during teardown;
      // preserve the original timeout if the transport is already gone.
      try {
        await cancelHyfaeRequest(engine, reqId);
      } on Object catch (error) {
        debugPrint('engine op cancel failed: $module.$operation ($error)');
      }
      // Name the burned op on the console (the 01:4x live run's probe:
      // the user-facing TimeoutException stack dies at the helper and
      // never says which module.operation starved — the backfill
      // storms' leftovers were unattributable). One line per burn.
      debugPrint(
        'engine op timeout: $module.$operation '
        '(${stopwatch.elapsedMilliseconds}ms, attempt ${timeout.inSeconds}s)',
      );
      DiagnosticsStore.instance.recordOpTimeout(
        module: module,
        operation: operation,
        message: 'no response within ${timeout.inSeconds}s',
        latencyMs: stopwatch.elapsedMilliseconds,
      );
      TelemetryService.instance.recordOp(
        module: module,
        op: operation,
        result: 'opTimeout',
        latencyMs: stopwatch.elapsedMilliseconds,
      );
      rethrow;
    } catch (e) {
      // The remaining throw paths: the send itself failed (a transport
      // error on the wasm tier, or a torn-down engine refusing early), or
      // the event stream closed mid-wait (engine died) — the request never
      // got an answer, which is refusal by another name.
      //
      // The wait future must be abandoned here as it is on the non-zero
      // status path above: its .timeout() timer is already armed, and a
      // timer nobody awaits anymore completes the future with a
      // TimeoutException 4s later — an unhandled zone error that surfaces
      // far from the refusal (the `errors_patch.dart:40 Uncaught
      // Exception` noise in the wasm logs).
      futureEvent.ignore();
      if (!recorded) {
        DiagnosticsStore.instance.recordOpRefused(
          module: module,
          operation: operation,
          message: 'request never reached an answer: $e',
        );
        TelemetryService.instance.recordOp(
          module: module,
          op: operation,
          result: 'opRefused',
          latencyMs: stopwatch.elapsedMilliseconds,
        );
      }
      rethrow;
    } finally {
      // Detaches the predicate listener whichever way the wait ended —
      // matched, timed out, or errored. A timeout does NOT cancel the
      // request itself; the response (if it ever arrives) is simply no
      // longer consumed.
      //
      // NOT awaited on purpose: a broadcast controller that never
      // closes (every long-lived engine, and the test mock) resolves
      // its cancel future only via the done signal — awaiting it here
      // parks the caller indefinitely and the response never reaches
      // its consumer. Detach asynchronously; the leak fix is the
      // detach itself, not waiting for it.
      unawaited(subscription.cancel());
    }
  }

  /// Sends a query and returns the result payload
  ///
  /// Throws if the response is an error
  static Future<Map<String, Object?>> sendQuery({
    required HyfaeEngine engine,
    required String module,
    required String operation,
    Map<String, Object?>? payload,
    Duration timeout = const Duration(seconds: 4),

    /// Re-issues the request on a bare timeout, up to [retries] times. The
    /// wait itself is one-shot on purpose: a longer window cannot rescue a
    /// response that was DROPPED on the way (the worker's bounded event
    /// queue shedding a result under churn), and a fresh request answers
    /// both that and a boot-window congestion burst — which is why the
    /// callers are read queries, whose re-issue is idempotent either way
    /// (demo-account ticket 07). A real engine answer (error event, a
    /// refused send) is never retried: the engine spoke, repeating asks
    /// the same question twice.
    int retries = 0,
  }) async {
    EngineEvent event;
    var attempt = 0;
    while (true) {
      try {
        event = await sendRequest(
          engine: engine,
          module: module,
          operation: operation,
          type: EngineOperationType.query,
          payload: payload,
          timeout: timeout,
        );
        break;
      } on TimeoutException {
        if (attempt >= retries) rethrow;
        attempt++;
      }
    }

    if (event.type == 'error') {
      final message = event.payload['message']?.toString() ?? 'Query failed';
      // The admission gate's own error is final — no retry anywhere
      // downstream: the server already held the request through its
      // whole reap age before answering, and a re-issue would just
      // start another wait the newer asks win anyway. Callers see the
      // failure shape they already have (the nameless/labelless row).
      if (message.contains('queue full')) {
        throw QueueFullException(message);
      }
      throw Exception(message);
    }

    // A query answered by an 'ack' (nil payload) carries no data — e.g.
    // the mock engine's fallback for any request it doesn't know. Treat
    // that as the failure it is instead of handing callers an empty map
    // for them to null-cast on downstream (ticket 35: the mobile crash
    // "Null is not a subtype of type String" was exactly this shape).
    if (event.type == 'ack' || event.payload.isEmpty) {
      TelemetryService.instance.recordOp(
        module: module,
        op: operation,
        result: 'opNoData',
      );
      DiagnosticsStore.instance.recordOpNoData(
        module: module,
        operation: operation,
        message:
            '$module.$operation answered with no data (type: ${event.type})',
      );
      throw Exception(
        '$module.$operation returned no data (type: ${event.type}) — '
        'is the real engine loaded?',
      );
    }

    // The wire volume (product-insights ticket 01, "how much data per
    // day"): this round trip's request + response payload sizes. The
    // daily counter buckets it per day; the raw event carries the
    // split only as the op's own record.
    TelemetryService.instance.recordBytes(
      jsonEncode(payload ?? {}).length + jsonEncode(event.payload).length,
    );

    // Telemetry (ticket 08): page size is the count of the payload's first
    // list value - the page's extent, the items themselves stay right here.
    for (final Object? value in event.payload.values) {
      if (value is List) {
        TelemetryService.instance.recordQuery(
          module: module,
          op: operation,
          rows: value.length,
        );
        break;
      }
    }
    // The first query that answered anything is this app's cold-start
    // marker: the feed itself arrives through raw events, not here, so the
    // closest honest figure is "boot until the node answered with data".
    if (!_firstDataRecorded) {
      _firstDataRecorded = true;
      TelemetryService.instance.recordBoot(
        op: 'firstData',
        latencyMs: TelemetryService.instance.uptimeMs,
      );
    }

    return event.payload;
  }

  /// Sends a command (fire-and-forget or wait for completion)
  ///
  /// Commands typically don't return data, just success/failure
  static Future<void> sendCommand({
    required HyfaeEngine engine,
    required String module,
    required String operation,
    Map<String, Object?>? payload,
    Duration timeout = const Duration(seconds: 4),

    /// Re-issues the request on a bare timeout, up to [retries] times —
    /// the same contract [sendQuery]'s retries document. Commands default
    /// to 0 ON PURPOSE: most commands are not idempotent (a re-issued
    /// post.create posts twice), so only an op whose effect survives a
    /// second application may opt in. A bare timeout is the retryable
    /// shape either way: the engine accepted the request (status 0) and
    /// the response event was shed or is still queued behind congestion —
    /// an error event or a refused send is never retried.
    int retries = 0,
  }) async {
    EngineEvent event;
    var attempt = 0;
    while (true) {
      try {
        event = await sendRequest(
          engine: engine,
          module: module,
          operation: operation,
          type: EngineOperationType.command,
          payload: payload,
          timeout: timeout,
        );
        break;
      } on TimeoutException {
        if (attempt >= retries) rethrow;
        attempt++;
      }
    }

    if (event.type == 'error') {
      throw Exception(event.payload['message'] ?? 'Command failed');
    }
  }
}

/// Short-form engine ops: the same [EngineHelper] sends, with the engine
/// as the receiver instead of a named parameter. The 170 call sites that
/// used to pass `engine: ref.read(engineProvider)` as boilerplate shrink
/// to a method call on the engine they already hold.
extension HyfaeEngineOps on HyfaeEngine {
  Future<Map<String, Object?>> query({
    required String module,
    required String operation,
    Map<String, Object?>? payload,
    Duration timeout = const Duration(seconds: 4),
    int retries = 0,
  }) => EngineHelper.sendQuery(
    engine: this,
    module: module,
    operation: operation,
    payload: payload,
    timeout: timeout,
    retries: retries,
  );

  Future<void> command({
    required String module,
    required String operation,
    Map<String, Object?>? payload,
    Duration timeout = const Duration(seconds: 4),
    int retries = 0,
  }) => EngineHelper.sendCommand(
    engine: this,
    module: module,
    operation: operation,
    payload: payload,
    timeout: timeout,
    retries: retries,
  );

  Future<EngineEvent> request({
    required String module,
    required String operation,
    EngineOperationType type = EngineOperationType.command,
    Map<String, Object?>? payload,
    Duration timeout = const Duration(seconds: 4),
    int retries = 0,
  }) => EngineHelper.sendRequest(
    engine: this,
    module: module,
    operation: operation,
    type: type,
    payload: payload,
    timeout: timeout,
    retries: retries,
  );
}

/// The engine's admission gate answered "queue full": the request was
/// held through its whole server-side reap age and rejected, and a
/// client retry would only start another wait the newer asks win.
/// Every retry ladder checks for this type before re-issuing.
class QueueFullException implements Exception {
  QueueFullException(this.message);
  final String message;
  @override
  String toString() => 'QueueFullException: $message';
}
