// The review-harness entrypoint: the production main.dart plus the flutter
// driver extension, so the Dart MCP's flutter_driver_command can tap, type
// and screenshot the REAL app (real engine, real fonts) driven like a user.
// Not shipped: a development artifact for the agent-driven UI review round.
import 'package:flutter/material.dart';
import 'package:flutter_driver/driver_extension.dart';

import 'package:frontend/main.dart' as app;

Future<void> main() async {
  enableFlutterDriverExtension(
    handler: (String? message) async {
      // The default handler already serves getText/getVMInfo; this passthrough
      // keeps future custom probes open without rebuilding the harness.
      return '';
    },
  );
  await app.main();
}
