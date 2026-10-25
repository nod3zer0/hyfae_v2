import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:media_kit/media_kit.dart';

import 'package:frontend/app.dart';
import 'package:frontend/src/app/bootstrap.dart';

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
  PlatformDispatcher.instance.onError = (Object error, StackTrace stack) {
    debugPrint('[async-error] $error\n$stack');
    return false; // let the default handler report it too
  };
  WidgetsFlutterBinding.ensureInitialized();
  // Registers media_kit's native libraries before any Player is constructed
  // (feed_video_player.dart) — required once at process startup regardless
  // of platform.
  MediaKit.ensureInitialized();
  final AppBootstrap bootstrap = await bootstrapApp();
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
    ),
  );
}
