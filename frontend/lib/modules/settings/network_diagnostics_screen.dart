import 'package:flutter/material.dart';

import '../../l10n/generated/app_localizations.dart';
import 'node_status_screen.dart';

/// Operator diagnostics: node/relay status only. The retired swarm sits
/// behind neither a tab nor an empty placeholder.
class NetworkDiagnosticsScreen extends StatelessWidget {
  const NetworkDiagnosticsScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.menuNetworkDiagnostics)),
      body: const NodeStatusView(),
    );
  }
}
