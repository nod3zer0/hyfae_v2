import 'package:flutter/material.dart';
import 'package:frontend/src/app/bootstrap.dart';
import 'package:frontend/src/app/home_screen.dart';
import 'package:frontend/shared/theme/app_theme.dart';

class HyfaeApp extends StatelessWidget {
  const HyfaeApp({required this.bootstrap, super.key});

  final AppBootstrap bootstrap;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'hyfae',
      theme: AppTheme.darkTheme,
      darkTheme: AppTheme.darkTheme,
      themeMode: ThemeMode.dark,
      home: HyfaeHomeScreen(bootstrap: bootstrap),
    );
  }
}
