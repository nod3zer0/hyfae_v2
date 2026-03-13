import 'package:flutter/material.dart';
import 'package:frontend/src/app/bootstrap.dart';
import 'package:frontend/src/app/home_screen.dart';

class HyfaeApp extends StatelessWidget {
  const HyfaeApp({required this.bootstrap, super.key});

  final AppBootstrap bootstrap;

  @override
  Widget build(BuildContext context) {
    final ColorScheme colorScheme = ColorScheme.fromSeed(
      seedColor: const Color(0xFF5EA66C),
      brightness: Brightness.dark,
    );

    return MaterialApp(
      title: 'hyfae',
      theme: ThemeData(
        colorScheme: colorScheme,
        scaffoldBackgroundColor: const Color(0xFF111315),
        cardTheme: const CardThemeData(
          color: Color(0xFF181C1F),
          margin: EdgeInsets.zero,
        ),
        inputDecorationTheme: InputDecorationTheme(
          filled: true,
          fillColor: const Color(0xFF15191C),
          border: OutlineInputBorder(borderRadius: BorderRadius.circular(10)),
        ),
      ),
      home: HyfaeHomeScreen(bootstrap: bootstrap),
    );
  }
}
