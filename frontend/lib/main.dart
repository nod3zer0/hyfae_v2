import 'package:flutter/material.dart';
import 'package:frontend/app.dart';
import 'package:frontend/src/app/bootstrap.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  final AppBootstrap bootstrap = await bootstrapApp();
  runApp(HyfaeApp(engine: bootstrap.engine));
}
