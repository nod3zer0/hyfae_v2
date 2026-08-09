import 'package:flutter/material.dart';
import 'package:media_kit/media_kit.dart';

import 'package:frontend/app.dart';
import 'package:frontend/src/app/bootstrap.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  // Registers media_kit's native libraries before any Player is constructed
  // (feed_video_player.dart) — required once at process startup regardless
  // of platform.
  MediaKit.ensureInitialized();
  final AppBootstrap bootstrap = await bootstrapApp();
  runApp(HyfaeApp(engine: bootstrap.engine));
}
