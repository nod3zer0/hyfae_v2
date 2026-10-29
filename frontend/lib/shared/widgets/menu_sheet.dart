import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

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
import '../../src/app/account_screen.dart';
import '../../src/app/app_control.dart';
import '../../src/app/logout_flow.dart';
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
class MenuSheet extends ConsumerWidget {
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

  void _push(BuildContext context, Widget screen, {String? name}) {
    Navigator.of(context).pop();
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        settings: name == null ? null : RouteSettings(name: name),
        builder: (_) => screen,
      ),
    );
  }

  /// The one tile that ends the session rather than routing inside it.
  ///
  /// The asks-before-it-stops copy and the stack unwind are the account
  /// screen's own (logout_flow.dart): one action, one set of sentences,
  /// however many doors lead to it. The order here matters - the sheet asks
  /// while it is still open, so a cancel leaves the reader exactly where they
  /// tapped, and only a confirm closes the sheet on the way to the gate.
  Future<void> _logOutFromMenu(BuildContext context, WidgetRef ref) async {
    // Looked up before the first await: a confirm below closes both this
    // sheet and this element's ownership of a live context, and the close
    // itself may outlive both.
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
                    onTap: () =>
                        _push(context, const WikiHomeScreen(), name: 'wiki'),
                  ),
                  _MenuTile(
                    icon: Icons.handshake_outlined,
                    label: l10n.navTabBazaar,
                    subtitle: l10n.menuBazaarSubtitle,
                    onTap: () => _push(
                      context,
                      const BazaarHomeScreen(),
                      name: 'bazaar',
                    ),
                  ),
                  _MenuTile(
                    icon: Icons.chat_bubble_outline,
                    label: l10n.navTabChat,
                    subtitle: l10n.menuChatSubtitle,
                    onTap: () =>
                        _push(context, const DmHomeScreen(), name: 'dm-home'),
                  ),
                  _MenuTile(
                    icon: Icons.notifications_none,
                    label: l10n.menuNotifications,
                    subtitle: l10n.menuNotificationsSubtitle,
                    onTap: () => _push(
                      context,
                      const NotificationCenterScreen(),
                      name: 'notifications',
                    ),
                  ),
                  _MenuTile(
                    icon: Icons.person_outline,
                    label: l10n.navTabProfile,
                    subtitle: l10n.menuProfileSubtitle,
                    onTap: () =>
                        _push(context, const ProfileScreen(), name: 'profile'),
                  ),
                  // The key, as distinct from the profile: the profile is what
                  // this identity publishes, this is the thing that signs it (and
                  // the only place a phrase is revealed or an account is closed).
                  // One row apart from the profile because the two are read
                  // together, and never for the same reason.
                  _MenuTile(
                    icon: Icons.shield_outlined,
                    label: l10n.accountTitle,
                    subtitle: l10n.menuAccountSubtitle,
                    onTap: () =>
                        _push(context, const AccountScreen(), name: 'account'),
                  ),
                  _MenuTile(
                    icon: Icons.timeline_outlined,
                    label: l10n.menuTrustHistory,
                    subtitle: l10n.menuTrustHistorySubtitle,
                    onTap: () => _push(
                      context,
                      const WoTHistoryScreen(),
                      name: 'wot-history',
                    ),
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
                    onTap: () => _push(
                      context,
                      const SettingsScreen(),
                      name: 'settings',
                    ),
                  ),
                  _MenuTile(
                    icon: Icons.monitor_heart_outlined,
                    label: l10n.menuNodeStatus,
                    subtitle: l10n.menuNodeStatusSubtitle,
                    onTap: () => _push(
                      context,
                      const NodeStatusScreen(),
                      name: 'node-status',
                    ),
                  ),
                  _MenuTile(
                    icon: Icons.hub_outlined,
                    label: l10n.menuSwarm,
                    subtitle: l10n.menuSwarmSubtitle,
                    onTap: () => _push(
                      context,
                      const SwarmSettingsScreen(),
                      name: 'swarm-settings',
                    ),
                  ),
                  // Last in the sheet, and the only tile that does not
                  // navigate: the way out of the session was three levels
                  // deep in the account screen (live report 2026-10-29), and
                  // a door the reader might want quickly is not one to bury.
                  // The label is the account screen's own - one action, one
                  // name - and the sentence that makes it safe to press is
                  // the confirm's body, not this subtitle.
                  _MenuTile(
                    icon: Icons.logout,
                    label: l10n.accountLogOutRow,
                    subtitle: l10n.menuLogOutSubtitle,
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

/// The menu tile's explanatory line: the caption style (11px) at the tier
/// that holds AA on the tile's surfaceHigh fill. A top-level `final`, not a
/// re-declaration per row: `copyWith` is not const, and a raw size literal
/// here would be the off-scale debt the guard counts.
final TextStyle _menuTileSubtitle = HyfaeText.caption.copyWith(
  color: HyfaeTokens.textPrimary,
);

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
                    // A destination name is a card title, and the tile's
                    // own subtitle is a caption: `HyfaeText.label` is 11px
                    // and `caption` is 12, so the pair shipped inverted -
                    // in the artifact "posts and wiki teasers" rendered
                    // LARGER than "feed", and the eye read the qualifier as
                    // the heading. The heading tier is the token for this
                    // slot (its own comment: "card titles, list headers");
                    // accent stays, because this is a router and the accent
                    // tier is what says "tappable" (it holds AA on the tile
                    // fill - asserted in theme_contrast_test.dart).
                    Text(
                      label,
                      style: HyfaeText.heading.copyWith(
                        color: HyfaeTokens.accent,
                      ),
                    ),
                    // The subtitle explains an unfamiliar noun ("bazaar: the
                    // marketplace", "swarm"), so it is copy the user has to
                    // read to route, not ornament - the notification
                    // preview's class. It sat in the decoration tier on a
                    // surfaceHigh tile, where even the secondary tier lands
                    // under AA (4.30, printed by the contrast test), so this
                    // fill has exactly one tier that holds; hierarchy is
                    // carried by 14/w500 over 11 instead of by dimming.
                    Text(subtitle, style: _menuTileSubtitle),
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
