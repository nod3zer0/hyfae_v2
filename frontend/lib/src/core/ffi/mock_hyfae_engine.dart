import 'dart:async';
import '../contracts/backend_endpoints.dart';

import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';

class MockHyfaeEngine implements HyfaeEngine, HyfaeRequestCancellation {
  MockHyfaeEngine({
    Map<String, Map<String, Object?>>? responses,
    Map<String, Map<String, Object?>>? failures,
    void Function(EngineRequest request)? onSend,
    List<String> activeInterests = const <String>[],
    List<Map<String, Object?>> noticeSubscriptions =
        const <Map<String, Object?>>[],
    Set<String> landThenFail = const <String>{},
  }) : _responses = responses ?? const {},
       _failures = failures ?? const {},
       _onSend = onSend,
       _activeInterests = List<String>.of(activeInterests),
       _noticeSubscriptions = List<Map<String, Object?>>.of(
         noticeSubscriptions,
       ),
       _landThenFail = Set<String>.of(landThenFail);

  final Map<String, Map<String, Object?>> _responses;
  final List<String> _activeInterests;

  /// Notice-subscription rows (notification-forwarding ticket 03), each
  /// `{kind, value}` — the same shape `subscription.list` answers with.
  /// The mock upholds the backend's semantics for the
  /// subscription ops (subject vocabulary mapped onto notice-scope kinds,
  /// leading `#` stripped from tag values, upsert on set, row removed on
  /// remove) so provider and widget tests exercise the real contract
  /// instead of a canned payload that cannot change.
  final List<Map<String, Object?>> _noticeSubscriptions;

  /// Persisted only by this fake backend instance. Reusing the instance across
  /// provider containers models an application restart without making
  /// SharedPreferences a second subscription store.
  List<String> get activeInterests =>
      List<String>.unmodifiable(_activeInterests);

  /// Current notice-subscription rows, the backend's list read mirrored.
  List<Map<String, Object?>> get noticeSubscriptions =>
      List<Map<String, Object?>>.unmodifiable(_noticeSubscriptions);

  /// Requests to fail: keyed `'module.operation'`, the value is the
  /// error event's payload. Without this the mock could only ever
  /// answer success, leaving every failure path in the providers
  /// (optimistic reverts, load-failure fallbacks) untestable.
  final Map<String, Map<String, Object?>> _failures;

  /// Requests that LAND their mutation on the fake backend and THEN
  /// answer with the mapped failure — the timeout-kill shape: the real
  /// engine took the write (or its effect is indistinguishable from
  /// taken) while the caller's ladder burned and reported failure.
  /// Backing the resync doctrine's test surface: a failure handler that
  /// reverts to a stale snapshot instead of resyncing silently undoes
  /// these writes, which the tests assert survive.
  final Set<String> _landThenFail;
  final void Function(EngineRequest request)? _onSend;

  final StreamController<EngineEvent> _controller =
      StreamController<EngineEvent>.broadcast();

  @override
  Stream<EngineEvent> get events => _controller.stream;

  /// Injects an engine-initiated event (a `notification`, in practice) as
  /// if the FFI callback had delivered it — the test-side stand-in for
  /// the push path built in ticket 32.
  void emit(EngineEvent event) => _controller.add(event);

  /// The backend's `subscriptionSubjects` vocabulary (retention.go),
  /// mirrored so the mock's rows carry the same notice-scope kinds the
  /// real list read returns.
  static String? _noticeKindForSubject(String subject) {
    switch (subject) {
      case 'person':
        return 'person-notice';
      case 'tag':
        return 'exact-tag-notice';
      case 'thread':
        return 'thread';
      case 'thread-content':
        return 'thread-content';
      case 'circle':
        return 'circle-notice';
      case 'circle-replies':
        return 'circle-replies-notice';
      case 'circle-off':
        return 'circle-off-notice';
      default:
        return null;
    }
  }

  @override
  Future<void> initialize() async {
    _controller.add(
      const EngineEvent(
        type: 'engine_ready',
        module: BackendEndpoints.ffiEventsModule,
        operation: BackendEndpoints.ffiInitialize,
        payload: <String, Object?>{'mode': 'mock'},
      ),
    );
  }

  @override
  Future<int> send(EngineRequest request) async {
    _onSend?.call(request);
    final key = '${request.module}.${request.operation}';

    // Failures take precedence over responses: a request both mapped
    // would otherwise answer whichever the map lookup found first, and
    // the failure contract is what the tests keyed on.
    final Map<String, Object?>? failure = _failures[key];
    final bool landThenFail = failure != null && _landThenFail.contains(key);
    if (failure != null && !landThenFail) {
      _controller.add(
        EngineEvent(
          type: 'error',
          module: request.module,
          operation: request.operation,
          requestId: request.requestId,
          payload: failure,
        ),
      );
      return 0;
    }

    Map<String, Object?>? response = _responses[key];
    // Optional Home expansions and auxiliary verdict reads default to empty,
    // not a transport failure. Tests exercising an outage still use failures,
    // which take precedence above. The pin-then-act preflight's honest default
    // is "not held here": a canned found:true note would fabricate content.
    if (key == 'rendezvous.people.recommend') {
      response ??= const <String, Object?>{'people': <Object>[]};
    } else if (key == 'calendar.feed') {
      response ??= const <String, Object?>{'events': <Object>[]};
    } else if (key == 'post.blockedAuthors') {
      response ??= const <String, Object?>{'pubkeys': <Object>[]};
    } else if (key == 'post.fetchById') {
      response ??= const <String, Object?>{'found': false};
    } else if (key == 'retention.interest.set') {
      _activeInterests
        ..clear()
        ..addAll(
          List<Object?>.from(
            request.payload['tags'] as List<Object?>? ?? const <Object?>[],
          ).map((Object? tag) => tag.toString()),
        );
      response ??= <String, Object?>{
        'tags': activeInterests,
        'planId': 'mock-retention-plan',
      };
    } else if (key == 'retention.interest.get') {
      response ??= <String, Object?>{
        'rows': _activeInterests
            .map(
              (String tag) => <String, Object?>{
                'scope': 'exact-tag:$tag',
                'kind': 'exact-tag',
                'value': tag,
                'subscribed': true,
                'updatedAt': 1,
                'lastActivity': 1,
              },
            )
            .toList(growable: false),
        'sources': 'mock backend active-interest registry',
      };
    } else if (key == 'retention.subscription.set') {
      final String? kind = _noticeKindForSubject(
        request.payload['subject']?.toString() ?? '',
      );
      String value = request.payload['value']?.toString() ?? '';
      if (kind != null) {
        value = value.trim();
        if (kind == 'exact-tag-notice') {
          value = value.trim().replaceFirst(RegExp('^#'), '').trim();
        }
      }
      if (kind != null && value.isNotEmpty) {
        _noticeSubscriptions.removeWhere(
          (Map<String, Object?> row) =>
              row['kind'] == kind && row['value'] == value,
        );
        _noticeSubscriptions.add(<String, Object?>{
          'kind': kind,
          'value': value,
        });
      }
      response ??= <String, Object?>{
        'scope': kind == null || value.isEmpty ? '' : '$kind:$value',
        'kind': kind ?? '',
      };
    } else if (key == 'retention.subscription.remove') {
      final String? kind = _noticeKindForSubject(
        request.payload['subject']?.toString() ?? '',
      );
      String value = request.payload['value']?.toString() ?? '';
      if (kind != null) {
        value = value.trim();
        if (kind == 'exact-tag-notice') {
          value = value.trim().replaceFirst(RegExp('^#'), '').trim();
        }
      }
      _noticeSubscriptions.removeWhere(
        (Map<String, Object?> row) =>
            row['kind'] == kind && row['value'] == value,
      );
      response ??= <String, Object?>{
        'scope': kind == null || value.isEmpty ? '' : '$kind:$value',
      };
    } else if (key == 'retention.subscription.list') {
      response ??= <String, Object?>{
        'rows': List<Object?>.of(_noticeSubscriptions),
      };
    }

    if (failure != null && landThenFail) {
      // The mutation above already landed on the fake backend; the
      // answer is the failure the caller's ladder reports. This is the
      // timeout-kill shape the resync doctrine's tests replay.
      _controller.add(
        EngineEvent(
          type: 'error',
          module: request.module,
          operation: request.operation,
          requestId: request.requestId,
          payload: failure,
        ),
      );
      return 0;
    }
    if (response != null) {
      _controller.add(
        EngineEvent(
          type: 'result',
          module: request.module,
          operation: request.operation,
          requestId: request.requestId,
          payload: response,
        ),
      );
    } else {
      _controller.add(
        EngineEvent(
          type: 'ack',
          module: request.module,
          operation: request.operation,
          requestId: request.requestId,
          payload: request.payload,
        ),
      );
    }
    return 0;
  }

  @override
  Future<void> cancelRequest(int requestId) async {
    // Mock responses are emitted synchronously from send(), so no executing
    // backend work remains for a timeout to cancel.
  }

  @override
  Future<void> shutdown() async {
    await _controller.close();
  }
}
