import 'package:flutter/material.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../modules/bazaar/bazaar_home_screen.dart';
import '../../modules/dm/dm_home_screen.dart';
import '../../modules/notifications/notification_center_screen.dart';
import '../../modules/profile/profile_screen.dart';
import '../../modules/settings/settings_screen.dart';
import '../../modules/settings/node_status_screen.dart';
import '../../modules/settings/swarm_settings_screen.dart';
import '../../modules/wiki/wiki_home_screen.dart';
import '../../modules/wot_history/wot_history_screen.dart';
import '../theme/app_theme.dart';

/// The hamburger sheet (ui-rework ticket 11, the sketch's menu): the
/// destination list + settings entries. The 5-destination bottom bar
/// survives underneath (Q2: the sketch is authority for covered
/// surfaces) — this sheet maps the sketch's menu onto destinations the
/// app already has, plus the notification center, which had no shell
/// entry point before this.
///
/// Destinations push a screen on top of the current stack; the bottom
/// bar's own tabs are not switched from here (the sheet is a router, not
/// a second navigation system).
class MenuSheet extends StatelessWidget {
  const MenuSheet({super.key});

  static Future<void> show(BuildContext context) {
    return showModalBottomSheet<void>(
      context: context,
      backgroundColor: Colors.transparent,
      // This menu is a fixed, tall list: ten destinations plus three
      // settings. At a default bottom sheet's cap (9/16 of the screen)
      // the Column overflowed by 231px at phone height — the whole
      // settings section was content no one could see or tap, with the
      // overflow stripes painted across it (the screenshot pass caught
      // it). Scroll-controlled + a capped, scrollable body is this
      // app's sheet idiom (the tag browser's Flexible list).
      isScrollControlled: true,
      builder: (_) => const MenuSheet(),
    );
  }

  void _push(BuildContext context, Widget screen) {
    Navigator.of(context).pop();
    Navigator.of(context).push(MaterialPageRoute<void>(builder: (_) => screen));
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Container(
      decoration: const BoxDecoration(
        color: HyfaeTokens.surface,
        borderRadius: BorderRadius.vertical(
          top: Radius.circular(HyfaeTokens.radiusLg),
        ),
      ),
      // Most of the screen, never all of it: the scrim has to stay
      // visible so "tap outside to dismiss" reads as possible.
      constraints: BoxConstraints(
        maxHeight: MediaQuery.sizeOf(context).height * 0.8,
      ),
      padding: const EdgeInsets.all(HyfaeTokens.space4),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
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
          SizedBox(height: HyfaeTokens.space2),
          // Below the header, the list scrolls; the header (and its
          // close button) stays put, so dismissal is always one tap
          // away whatever the scroll position.
          Flexible(
            child: SingleChildScrollView(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(
                    l10n.menuSectionDestinations,
                    style: HyfaeText.label.copyWith(
                      color: HyfaeTokens.textTertiary,
                    ),
                  ),
                  SizedBox(height: HyfaeTokens.space2),
                  _MenuTile(
                    icon: Icons.dynamic_feed_outlined,
                    label: l10n.navTabFeed,
                    subtitle: l10n.menuFeedSubtitle,
                    onTap: () => Navigator.of(context).pop(),
                  ),
                  _MenuTile(
                    icon: Icons.menu_book_outlined,
                    label: l10n.navTabWiki,
                    subtitle: l10n.menuWikiSubtitle,
                    onTap: () => _push(context, const WikiHomeScreen()),
                  ),
                  _MenuTile(
                    icon: Icons.handshake_outlined,
                    label: l10n.navTabBazaar,
                    subtitle: l10n.menuBazaarSubtitle,
                    onTap: () => _push(context, const BazaarHomeScreen()),
                  ),
                  _MenuTile(
                    icon: Icons.chat_bubble_outline,
                    label: l10n.navTabChat,
                    subtitle: l10n.menuChatSubtitle,
                    onTap: () => _push(context, const DmHomeScreen()),
                  ),
                  _MenuTile(
                    icon: Icons.notifications_none,
                    label: l10n.menuNotifications,
                    subtitle: l10n.menuNotificationsSubtitle,
                    onTap: () =>
                        _push(context, const NotificationCenterScreen()),
                  ),
                  _MenuTile(
                    icon: Icons.person_outline,
                    label: l10n.navTabProfile,
                    subtitle: l10n.menuProfileSubtitle,
                    onTap: () => _push(context, const ProfileScreen()),
                  ),
                  _MenuTile(
                    icon: Icons.timeline_outlined,
                    label: l10n.menuTrustHistory,
                    subtitle: l10n.menuTrustHistorySubtitle,
                    onTap: () => _push(context, const WoTHistoryScreen()),
                  ),
                  SizedBox(height: HyfaeTokens.space3),
                  Text(
                    l10n.menuSectionSettings,
                    style: HyfaeText.label.copyWith(
                      color: HyfaeTokens.textTertiary,
                    ),
                  ),
                  SizedBox(height: HyfaeTokens.space2),
                  _MenuTile(
                    icon: Icons.settings_outlined,
                    label: l10n.menuSettings,
                    subtitle: l10n.menuSettingsSubtitle,
                    onTap: () => _push(context, const SettingsScreen()),
                  ),
                  _MenuTile(
                    icon: Icons.monitor_heart_outlined,
                    label: l10n.menuNodeStatus,
                    subtitle: l10n.menuNodeStatusSubtitle,
                    onTap: () => _push(context, const NodeStatusScreen()),
                  ),
                  _MenuTile(
                    icon: Icons.hub_outlined,
                    label: l10n.menuSwarm,
                    subtitle: l10n.menuSwarmSubtitle,
                    onTap: () => _push(context, const SwarmSettingsScreen()),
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
    required this.subtitle,
    required this.onTap,
  });

  final IconData icon;
  final String label;
  final String subtitle;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: HyfaeTokens.space1),
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
        child: Container(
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
              SizedBox(width: HyfaeTokens.space3),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Text(label, style: HyfaeText.label),
                    Text(
                      subtitle,
                      style: HyfaeText.caption.copyWith(
                        color: HyfaeTokens.textTertiary,
                      ),
                    ),
                  ],
                ),
              ),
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
