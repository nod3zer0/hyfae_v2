import 'package:flutter/material.dart';

import '../../l10n/generated/app_localizations.dart';
import 'node_status_screen.dart';
import 'swarm_settings_screen.dart';

/// The one operator destination in the compact menu (auth-login 05/06).
/// Both surfaces are always discoverable, regardless of network state;
/// each reuses the same body/controller as its direct Settings link.
class NetworkDiagnosticsScreen extends StatelessWidget {
  const NetworkDiagnosticsScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return DefaultTabController(
      length: 2,
      child: Scaffold(
        appBar: AppBar(
          title: Text(l10n.menuNetworkDiagnostics),
          bottom: TabBar(
            tabs: <Widget>[
              Tab(text: l10n.menuNodeStatus),
              Tab(text: l10n.menuSwarm),
            ],
          ),
        ),
        body: const TabBarView(
          children: <Widget>[
            NodeStatusView(),
            SwarmSettingsScreen(embedded: true),
          ],
        ),
      ),
    );
  }
}
