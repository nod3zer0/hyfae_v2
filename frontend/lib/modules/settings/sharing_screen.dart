import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/sharing_provider.dart';
import '../../shared/theme/app_theme.dart';
import 'sharing_activity_screen.dart';
import 'sharing_content_screen.dart';
import 'sharing_devices_screen.dart';
import 'sharing_overview_screen.dart';
import 'sharing_rules_screen.dart';

class SharingScreen extends ConsumerWidget {
  const SharingScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    return DefaultTabController(
      length: 5,
      child: Scaffold(
        appBar: AppBar(
          title: Text(l10n.sharingTitle),
          actions: <Widget>[
            IconButton(
              tooltip: l10n.sharingRefresh,
              icon: const Icon(Icons.refresh),
              onPressed: () {
                ref.invalidate(sharingStatusProvider);
                ref.invalidate(sharingPolicyProvider);
                ref.invalidate(sharingContentProvider);
                ref.invalidate(sharingActivityProvider);
              },
            ),
          ],
          bottom: TabBar(
            isScrollable: true,
            labelColor: HyfaeTokens.accent,
            unselectedLabelColor: HyfaeTokens.textSecondary,
            indicatorColor: HyfaeTokens.accent,
            tabs: <Widget>[
              Tab(text: l10n.sharingTabOverview),
              Tab(text: l10n.sharingTabRules),
              Tab(text: l10n.sharingTabContent),
              Tab(text: l10n.sharingTabActivity),
              Tab(text: l10n.sharingTabDevices),
            ],
          ),
        ),
        body: const TabBarView(
          children: <Widget>[
            SharingOverviewScreen(),
            SharingRulesScreen(),
            SharingContentScreen(),
            SharingActivityScreen(),
            SharingDevicesScreen(),
          ],
        ),
      ),
    );
  }
}
