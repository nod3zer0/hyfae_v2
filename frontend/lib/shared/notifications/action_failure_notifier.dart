import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/ffi/hyfae_engine.dart';
import '../engine/engine_helper.dart';

/// Files one locally-raised notification into the backend's notification
/// center (the follow-timeout ticket's optimistic-failure surface): when
/// an optimistic UI action's engine command fails, the error belongs in
/// the persistent center — with history across restarts — not only in a
/// transient snackbar the user may not be looking at.
///
/// Best-effort by design: if the raise itself fails (engine wedged,
/// request channel frozen), there is nothing left to try — swallowing it
/// here is the only honest option, and the action's own caller still
/// shows its inline error.
class ActionFailureNotifier {
  const ActionFailureNotifier._();

  /// Records a failed [action] (e.g. 'follow', 'unfollow') against
  /// [target] (a display name or key form) with [reason] (the error
  /// text). The row lands in the center typed `action.failed` and
  /// bumps the bell's unread count.
  static Future<void> raise(
    HyfaeEngine engine, {
    required String action,
    required String target,
    required String reason,
  }) async {
    try {
      await EngineHelper.sendCommand(
        engine: engine,
        module: BackendEndpoints.notificationModule,
        operation: BackendEndpoints.notificationRaise,
        payload: <String, Object?>{
          'type': 'action.failed',
          'payload': <String, Object?>{
            'action': action,
            'target': target,
            'reason': reason,
          },
        },
      );
    } catch (_) {
      // The raise is itself a best-effort report about a failure; a
      // failure to report a failure has nowhere left to go.
    }
  }
}
