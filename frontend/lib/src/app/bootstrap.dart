import 'package:flutter/foundation.dart';

import 'package:frontend/src/core/ffi/engine_factory_stub.dart'
    as engine_factory;
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

class AppBootstrap {
  const AppBootstrap({
    required this.engine,
    required this.usingMockEngine,
    this.initFailure,
    this.createdAccount = false,
  });

  final HyfaeEngine engine;

  /// True when THIS boot created the device's account, which is the only
  /// moment the recovery phrase is shown unprompted (ticket 05: "show once,
  /// require an explicit 'I saved it'"). It is a fact about the boot that
  /// succeeded — [BootRequest.createAccount] plus a zero status — and not a
  /// flag read back from the engine, because the engine keeps the phrase for
  /// the life of the process either way and `identity.reveal` would happily
  /// answer a second, unasked-for look at it.
  final bool createdAccount;

  /// True when the real engine failed to load and the app is running
  /// on the mock engine — a degraded mode the UI must not present as a
  /// working node (ticket 35: a silently-mocked build is why the mobile
  /// app crashed on a null identity instead of reporting the missing
  /// .so).
  final bool usingMockEngine;

  /// Set when the engine LOADED and refused to BOOT (`hy_init` nonzero) —
  /// user-testing ticket 01. Non-null is a blocking state: [engine] is the
  /// inert mock only so nothing downstream dereferences a null, and the shell
  /// shows the failure screen instead of a feed.
  ///
  /// The distinction is the whole point. A missing library leaves nothing to
  /// ask, so the mock fallback plus a banner is the honest answer; a node that
  /// exists and could not start has a reason the user can act on (a data
  /// directory it cannot open, a key it cannot read), and running on mocks
  /// behind a 12px strip is how that reason gets lost.
  final EngineInitException? initFailure;
}

/// Boots the app's engine, telling the device's key what to do per [account].
///
/// Callable more than once, and since ticket 05 it is: the first call is the
/// app's own `unlockExisting` probe, and every later one comes from the account
/// gate (a passphrase typed, a create, a restore) or from log-out followed by
/// log-in. That is the lifecycle ADR 0037 chose — a locked device has no engine
/// to ask, so "logged out" is the absence of a boot and "logged in" is the next
/// one. The caller swaps the engine it was given; nothing here remembers state
/// between boots.
Future<AppBootstrap> bootstrapApp({
  BootRequest account = BootRequest.unlockExisting,
}) async {
  try {
    final engine = await engine_factory.createEngine(account: account);
    return AppBootstrap(
      engine: engine,
      usingMockEngine: false,
      createdAccount: account.createAccount,
    );
  } on EngineInitException catch (err) {
    // Boot failure: keep an engine object alive for the providers, but hand
    // the shell the failure so it can block on it. Logged loudly for the same
    // reason the load failure is - this message is what a developer reads,
    // while the screen is what the user does.
    debugPrint('hyfae: engine loaded but failed to boot: $err');
    final MockHyfaeEngine mockEngine = MockHyfaeEngine();
    await mockEngine.initialize();
    return AppBootstrap(
      engine: mockEngine,
      usingMockEngine: true,
      initFailure: err,
    );
  } catch (err) {
    // Loud, not silent: the mock engine answers every unknown request
    // with an empty ack, which downstream turns into null-cast crashes
    // far from the real cause. Log the load failure so it shows up in
    // adb logcat / flutter run output, then keep the app running in a
    // degraded mode the UI can label. debugPrint, not stderr.writeln:
    // this file compiles for web too, where dart:io's stderr throws
    // UnsupportedError — which would escape this catch and white-screen
    // the app in exactly the load-failure case it exists to handle.
    debugPrint(
      'hyfae: real engine failed to load ($err) — falling back to the '
      'MOCK engine; every module call will fail. On native the .so is '
      'missing or unbuildable (run the backend Makefile copy targets); '
      'on web hyfae_bridge.js or the wasm module failed to load.',
    );
    final MockHyfaeEngine mockEngine = MockHyfaeEngine();
    await mockEngine.initialize();
    return AppBootstrap(engine: mockEngine, usingMockEngine: true);
  }
}
