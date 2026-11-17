import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../modules/notifications/notification_center_screen.dart';
import '../../modules/settings/flagger_roster_screen.dart';
import '../../modules/settings/network_diagnostics_screen.dart';
import '../../modules/settings/relay_map_screen.dart';
import '../../modules/settings/settings_screen.dart';
import '../../modules/wot_history/wot_history_screen.dart';
import '../../src/app/account_screen.dart';
import '../../src/app/app_control.dart';
import '../../src/app/logout_flow.dart';
import '../providers/notification_provider.dart';
import '../theme/app_theme.dart';

/// Compact launcher (auth-login 05/06), not a second primary
/// navigation bar: Feed/Wiki/Bazaar/Chat/Profile belong to the bottom
/// navigation alone. Each row closes this sheet and routes once; the
/// only immediate action is logout, whose existing confirmation and
/// session-close flow is unchanged.
class MenuSheet extends ConsumerWidget {
  const MenuSheet({super.key});

  static Future<void> show(BuildContext context) {
    return showModalBottomSheet<void>(
      context: context,
      backgroundColor: Colors.transparent,
      isScrollControlled: true,
      builder: (_) => const MenuSheet(),
    );
  }

  void _push(BuildContext context, Widget screen, {String? name}) {
    Navigator.of(context).pop();
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        settings: name == null ? null : RouteSettings(name: name),
        builder: (_) => screen,
      ),
    );
  }

  /// Ask before stopping. Cancellation leaves this sheet open; only
  /// confirmation closes it before the persistent account gate appears.
  Future<void> _logOutFromMenu(BuildContext context, WidgetRef ref) async {
    // Looked up before the first await: the dialog and sheet can close
    // around the same frame, invalidating the tile's render context.
    final AppControl control = ref.appControl;
    final NavigatorState navigator = Navigator.of(context);
    final bool confirmed = await askLogOut(context);
    if (!confirmed || !context.mounted) return;
    navigator.pop();
    await closeSession(control, navigator);
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final int unread = ref.watch(
      notificationCenterProvider.select((state) => state.unreadCount),
    );
    return Container(
      decoration: const BoxDecoration(
        color: HyfaeTokens.surface,
        borderRadius: BorderRadius.vertical(
          top: Radius.circular(HyfaeTokens.radiusLg),
        ),
      ),
      constraints: BoxConstraints(
        maxHeight: MediaQuery.sizeOf(context).height * 0.8,
      ),
      padding: const EdgeInsets.all(HyfaeTokens.space4),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          Row(
            children: <Widget>[
              Expanded(child: Text('hyfae', style: HyfaeText.title)),
              IconButton(
                onPressed: () => Navigator.of(context).pop(),
                icon: const Icon(
                  Icons.close,
                  size: 18,
                  color: HyfaeTokens.textSecondary,
                ),
              ),
            ],
          ),
          const SizedBox(height: HyfaeTokens.space2),
          Flexible(
            child: SingleChildScrollView(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: <Widget>[
                  _MenuTile(
                    icon: unread > 0
                        ? Icons.notifications
                        : Icons.notifications_none,
                    label: l10n.menuNotifications,
                    badgeCount: unread,
                    onTap: () => _push(
                      context,
                      const NotificationCenterScreen(),
                      name: 'notifications',
                    ),
                  ),
                  _MenuTile(
                    icon: Icons.shield_outlined,
                    label: l10n.accountTitle,
                    onTap: () =>
                        _push(context, const AccountScreen(), name: 'account'),
                  ),
                  _MenuTile(
                    icon: Icons.manage_accounts_outlined,
                    label: l10n.flaggerRosterTitle,
                    onTap: () => _push(
                      context,
                      const FlaggerRosterScreen(),
                      name: 'flagger-roster',
                    ),
                  ),
                  _MenuTile(
                    icon: Icons.timeline_outlined,
                    label: l10n.menuTrustHistory,
                    onTap: () => _push(
                      context,
                      const WoTHistoryScreen(),
                      name: 'wot-history',
                    ),
                  ),
                  _MenuTile(
                    icon: Icons.settings_outlined,
                    label: l10n.menuSettings,
                    onTap: () => _push(
                      context,
                      const SettingsScreen(),
                      name: 'settings',
                    ),
                  ),
                  _MenuTile(
                    icon: Icons.monitor_heart_outlined,
                    label: l10n.menuNetworkDiagnostics,
                    onTap: () => _push(
                      context,
                      const NetworkDiagnosticsScreen(),
                      name: 'network-diagnostics',
                    ),
                  ),
                  _MenuTile(
                    icon: Icons.hub_outlined,
                    label: l10n.menuNetworkMap,
                    onTap: () => _push(
                      context,
                      const RelayMapScreen(),
                      name: 'network-map',
                    ),
                  ),
                  _MenuTile(
                    icon: Icons.logout,
                    label: l10n.accountLogOutRow,
                    onTap: () => _logOutFromMenu(context, ref),
                  ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _MenuTile extends StatelessWidget {
  const _MenuTile({
    required this.icon,
    required this.label,
    required this.onTap,
    this.badgeCount = 0,
  });

  final IconData icon;
  final String label;
  final VoidCallback onTap;
  final int badgeCount;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: HyfaeTokens.space1),
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
        child: Container(
          constraints: const BoxConstraints(minHeight: 48),
          padding: const EdgeInsets.symmetric(
            horizontal: HyfaeTokens.space3,
            vertical: HyfaeTokens.space2,
          ),
          decoration: BoxDecoration(
            color: HyfaeTokens.surfaceHigh,
            borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
            border: Border.all(color: HyfaeTokens.outline),
          ),
          child: Row(
            children: <Widget>[
              Icon(icon, size: 18, color: HyfaeTokens.textSecondary),
              const SizedBox(width: HyfaeTokens.space3),
              Expanded(child: Text(label, style: HyfaeText.body)),
              if (badgeCount > 0) ...<Widget>[
                Badge.count(
                  count: badgeCount,
                  backgroundColor: HyfaeTokens.accent,
                  textColor: HyfaeTokens.bg,
                ),
                const SizedBox(width: HyfaeTokens.space3),
              ],
              const Icon(
                Icons.chevron_right,
                size: 16,
                color: HyfaeTokens.textTertiary,
              ),
            ],
          ),
        ),
      ),
    );
  }
}
