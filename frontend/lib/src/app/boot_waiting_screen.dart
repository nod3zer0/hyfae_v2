import 'package:flutter/material.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';

/// The gate shown while the engine's own `identity.whoami` resolves at startup.
///
/// Named for what it is, because for a while it was not: this file used to be
/// `onboarding_screen.dart`, and ticket 06's actual first-run tour
/// (`first_run_tour.dart`) would have been the second thing in this app with the
/// word "onboarding" in its name - one of them a spinner with a greeting on it.
///
/// The engine provisions its identity automatically (a mnemonic generated and
/// persisted per data directory at first boot), so waiting for this one query is
/// all the "setup" a native boot involves. The account lifecycle added since
/// (ticket 05) means the app can also stop in front of this gate at the account
/// gate instead, which `app.dart` decides above it.
class BootWaitingScreen extends StatelessWidget {
  const BootWaitingScreen({super.key});

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: HyfaeTokens.bg,
      body: Center(
        child: Padding(
          padding: const EdgeInsets.all(HyfaeTokens.space5),
          child: Column(
            mainAxisAlignment: MainAxisAlignment.center,
            children: <Widget>[
              const Icon(
                Icons.hub_outlined,
                size: 80,
                color: HyfaeTokens.accent,
              ),
              const SizedBox(height: HyfaeTokens.space5),
              Text(
                AppLocalizations.of(context).welcomeTitle,
                style: HyfaeText.display,
              ),
              const SizedBox(height: HyfaeTokens.space6),
              const CircularProgressIndicator(color: HyfaeTokens.accent),
            ],
          ),
        ),
      ),
    );
  }
}
