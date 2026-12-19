import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:media_kit/media_kit.dart';

import 'package:frontend/app.dart';
import 'package:frontend/shared/diagnostics/diagnostics_store.dart';
import 'package:frontend/src/app/bootstrap.dart';
import 'package:frontend/src/app/hyfae_error_widget.dart';
import 'package:frontend/shared/telemetry/telemetry_service.dart';
import 'package:frontend/shared/utils/nostr_event_link.dart';
import 'package:frontend/shared/utils/shared_event_uri.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';

Future<void> main() async {
  // Last-resort visibility: provider-level handling (EngineHelper + explicit
  // error surfaces) is the first line, but anything that still escapes must
  // reach the console instead of vanishing — silent failure is what let
  // `unknown module "relay"` sit unnoticed for a full cutover.
  FlutterError.onError = (FlutterErrorDetails details) {
    // The exception AND its stack: an error without a stack ("Cannot
    // modify an unmodifiable list") is unattributable — the trace is
    // what turns a repeat occurrence into a one-line fix.
    debugPrint('[flutter-error] ${details.exception}\n${details.stack}');
    FlutterError.presentError(details);
  };
  // Async errors (platform channels, fire-and-forget futures) never reach
  // FlutterError.onError, so the buffer records them here — safe first
  // line only, same rule as the render path (user-testing ticket 07).
  // The return value stays false: unchanged console reporting.
  PlatformDispatcher.instance.onError = (Object error, StackTrace stack) {
    debugPrint('[async-error] $error\n$stack');
    DiagnosticsStore.instance.recordRenderError(
      message: safeFirstLine('$error'),
      detail: '${error.runtimeType}${stackHead(stack)}',
    );
    return false; // let the default handler report it too
  };
  // The visible state for a widget that throws in build/layout/paint:
  // ErrorWidget.builder is process-global, so main installs the app's own
  // surface once here. Recording happens inside the builder itself.
  ErrorWidget.builder = hyfaeErrorWidget;
  WidgetsFlutterBinding.ensureInitialized();
  // Registers media_kit's native libraries before any Player is constructed
  // (feed_video_player.dart) — required once at process startup regardless
  // of platform.
  MediaKit.ensureInitialized();
  // Ticket 08: the telemetry service (install id, opt-out state, batch
  // timer). Not awaited: a slow prefs read must not delay first paint for
  // an analytics buffer, and events recorded before it finishes are held in
  // a small pre-start queue rather than lost.
  unawaited(TelemetryService.instance.start());
  final NostrEventLink? sharedTarget = initialWebSharedEvent();
  final AppBootstrap bootstrap = await bootstrapApp(
    account: sharedTarget == null || !kIsWeb
        ? BootRequest.unlockExisting
        : const BootRequest(anonymous: true),
  );
  runApp(
    HyfaeApp(
      engine: bootstrap.engine,
      usingMockEngine: bootstrap.usingMockEngine,
      // Null unless the engine loaded and refused to boot; non-null blocks
      // the app on the failure screen or the account gate (user-testing
      // tickets 01 and 05). The probe above boots with no credentials, which is
      // how a locked device's `locked` refusal is learned in the first place.
      initFailure: bootstrap.initFailure,
      createdAccount: bootstrap.createdAccount,
      initialSharedLink: sharedTarget,
    ),
  );
}
