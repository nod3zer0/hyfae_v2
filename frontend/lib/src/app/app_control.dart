import 'package:flutter_riverpod/flutter_riverpod.dart';

/// The two app-level actions a screen deep in the tree can ask for, and cannot
/// perform itself because it does not own the engine (user-testing ticket 05).
///
/// Log-out and log-in are engine lifecycles, not navigation: under ADR 0037 a
/// locked device has no node to ask, so "log out" is `hy_shutdown` followed by a
/// boot that comes back `locked`, and the account gate is what the reader lands
/// on. That means the action has to reach the object that holds the engine and
/// swaps it - `HyfaeApp`'s state - from a sheet pushed by a menu three levels
/// down. An override at the ProviderScope that owns the engine is how this app
/// already crosses that distance (the same mechanism delivers `engineProvider`),
/// and it keeps the account screen free of a callback prop it would have to
/// thread through every caller.
abstract interface class AppControl {
  /// Closes the account: shuts the running node down and boots the app again
  /// with no credentials, which is the question the gate is built to answer.
  ///
  /// It never clears stored data. The key stays on this device, sealed, and the
  /// next unlock reads it: a log-out that deleted the key would delete the
  /// account, which is the thing this whole ticket exists to make impossible.
  Future<void> logOut();

  /// Deletes [pubkey]'s local account data after stopping the running engine.
  /// This is local-device deletion only: published events are not retracted.
  Future<void> deleteAccount(String pubkey);

  /// The answer outside the running app; see [UnwiredAppControl].
  static const AppControl unwired = UnwiredAppControl();
}

/// The actions available in the current widget tree. Overridden by `app.dart`
/// for everything under the running app; outside that scope the answer is
/// [unwired], so a screen tested in isolation cannot silently believe a log-out
/// happened.
final Provider<AppControl> appControlProvider = Provider<AppControl>(
  (Ref ref) => AppControl.unwired,
);

extension AppControlRef on WidgetRef {
  /// The installed [AppControl]. Never null: an unwired tree says so when the
  /// action is taken rather than by hiding the row that offers it.
  AppControl get appControl => read(appControlProvider);
}

/// What [appControlProvider] answers where no app scope installed a real one: a
/// widget-test tree, or any tree built outside `app.dart`.
///
/// It refuses out loud instead of resolving quietly. A log-out button that
/// returned without doing anything would leave the reader in an unlocked app
/// believing their session had closed, which is the one outcome worse than an
/// exception in a test.
class UnwiredAppControl implements AppControl {
  const UnwiredAppControl();

  @override
  Future<void> logOut() => throw UnsupportedError(
    'appControlProvider is not wired: this tree was built without HyfaeApp, '
    'so nothing owns an engine to shut down.',
  );

  @override
  Future<void> deleteAccount(String pubkey) => throw UnsupportedError(
    'appControlProvider is not wired: this tree was built without HyfaeApp, '
    'so nothing owns an engine to shut down.',
  );
}
