import 'package:flutter/material.dart';

import '../../l10n/generated/app_localizations.dart';

/// Shown while the engine's own identity.whoami resolves at startup. The
/// new engine provisions its identity automatically (no user action
/// required), so this is a branded loading gate, not an identity-creation
/// flow.
class OnboardingScreen extends StatelessWidget {
  const OnboardingScreen({super.key});

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: Colors.black,
      body: Center(
        child: Padding(
          padding: const EdgeInsets.all(24.0),
          child: Column(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              const Icon(Icons.hub_outlined, size: 80, color: Colors.greenAccent),
              const SizedBox(height: 24),
              Text(
                AppLocalizations.of(context).welcomeTitle,
                style: const TextStyle(
                  fontSize: 32,
                  fontWeight: FontWeight.bold,
                  letterSpacing: 1.2,
                  color: Colors.white,
                ),
              ),
              const SizedBox(height: 48),
              const CircularProgressIndicator(color: Colors.greenAccent),
            ],
          ),
        ),
      ),
    );
  }
}
