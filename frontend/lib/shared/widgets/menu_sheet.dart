import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../modules/notifications/notification_center_screen.dart';
import '../../modules/profile/profile_screen.dart';
import '../../modules/profile/profile_service.dart';
import '../../modules/feed/saved_screen.dart';
import '../../modules/feed/feed_screen.dart';
import '../../modules/feed/objects_screen.dart';
import '../../modules/events/events_screen.dart';
import '../../modules/circles/circles_screen.dart';
import '../../modules/devices/devices_screen.dart';
import '../../modules/feed/widgets/tag_alias_sheet.dart';
import '../../modules/feed/widgets/tag_subscriptions_sheet.dart';
import '../../shared/providers/tag_aggregates_provider.dart';
import '../../modules/settings/flagger_roster_screen.dart';
import '../../modules/settings/network_diagnostics_screen.dart';
import '../../modules/profile/network_map_screen.dart';
import '../../modules/network/network_view_screen.dart';
import '../../modules/settings/settings_screen.dart';
import '../../modules/wot_history/wot_history_screen.dart';
import '../../src/app/account_screen.dart';
import '../../src/app/app_control.dart';
import '../../src/app/logout_flow.dart';
import '../../src/core/identity/identity_provider.dart';
import '../providers/notification_provider.dart';
import 'avatar_widget.dart';
import '../utils/npub.dart' as npub;
import '../../shared/engine_provider.dart';
import '../../shared/models/profile.dart';
import '../theme/app_theme.dart';
import '../feedback/report_flow.dart';

/// Compact launcher (auth-login 05/06), not a second primary
/// navigation bar: Feed/Wiki/Bazaar/Chat/Profile belong to the bottom
/// navigation alone. Each row closes this sheet and routes once; the
/// only immediate action is logout, whose existing confirmation and
/// session-close flow is unchanged.
class MenuSheet extends ConsumerWidget {
  const MenuSheet({super.key});

  static Future<void> show(BuildContext context) {
    // A cached whoami failure must not hide the identity for the rest of
    // the session. Reopening the drawer is an explicit retry; successful
    // identity state is left untouched.
    final container = ProviderScope.containerOf(context);
    if (container.read(identityProvider).hasError) {
      container.invalidate(identityProvider);
    }
    // The left slide (ui-redesign, grilling settled 2026-11-19): the
    // hamburger opens the drawer panel from the left edge - the
    // subscriptions axis (tags), the saved posts, the identity, and
    // the settings entries in one place. Scrim tap and the back
    // button both pop it.
    return Navigator.of(context).push(
      PageRouteBuilder<void>(
        opaque: false,
        transitionDuration: const Duration(milliseconds: 240),
        reverseTransitionDuration: const Duration(milliseconds: 180),
        pageBuilder: (_, _, _) => const MenuSheet(),
        transitionsBuilder: (_, animation, _, child) {
          final curved = CurvedAnimation(
            parent: animation,
            curve: Curves.easeOutCubic,
            reverseCurve: Curves.easeInCubic,
          );
          return SlideTransition(
            position: Tween<Offset>(
              begin: const Offset(-1, 0),
              end: Offset.zero,
            ).animate(curved),
            child: child,
          );
        },
      ),
    );
  }

  void _push(BuildContext context, Widget screen, {String? name}) {
    // The ROOT navigator, captured before the drawer pops: this
    // context's element unmounts with the drawer, and any callback the
    // pushed screen fires later (the Tags page's open-tag rows) needs
    // a navigator that outlives the drawer — a defunct-context lookup
    // is the dead-tap report.
    final NavigatorState root = Navigator.of(context, rootNavigator: true);
    root.pop();
    root.push(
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
    final String? selfPubkey =
        (ref.watch(identityProvider).value?['pubkey']) as String?;
    return Stack(
      children: <Widget>[
        // The scrim: a tap out here closes the drawer; the back
        // button pops it too.
        GestureDetector(
          onTap: () => Navigator.of(context).pop(),
          child: Container(color: Colors.black54),
        ),
        Align(
          alignment: Alignment.centerLeft,
          child: Material(
            color: HyfaeTokens.surface,
            elevation: 8,
            child: SafeArea(
              right: false,
              child: SizedBox(
                width: 304,
                height: double.infinity,
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: <Widget>[
                    // The identity header: who this node is, and the
                    // profile the old tab held. Named from the stored
                    // kind-0 (profile.get for self) — the raw npub is
                    // what the row falls back to when no name was ever
                    // set — and the whole row is the tap target into
                    // the profile, like every other identity row.
                    Padding(
                      padding: const EdgeInsets.fromLTRB(
                        HyfaeTokens.space4,
                        HyfaeTokens.space4,
                        HyfaeTokens.space4,
                        HyfaeTokens.space2,
                      ),
                      child: FutureBuilder<Profile>(
                        future: selfPubkey == null
                            ? null
                            : ProfileService.get(
                                engine: ref.read(engineProvider),
                                pubkey: selfPubkey,
                              ),
                        builder: (context, snap) {
                          final String? name = snap.data?.nickname;
                          // No identity, no tap target: a dead InkWell is
                          // exactly what menu_sheet_navigation forbids.
                          final Widget row = Row(
                            children: <Widget>[
                              AvatarWidget(
                                radius: 18,
                                name: name,
                                url: snap.data?.avatarUrl,
                                avatarSha256: snap.data?.avatarSha256,
                                avatarCid: snap.data?.avatarCid,
                                authorPubkey: selfPubkey,
                              ),
                              const SizedBox(width: HyfaeTokens.space2),
                              Expanded(
                                child: Column(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: <Widget>[
                                    Text(
                                      name ??
                                          (selfPubkey == null
                                              ? 'hyfae'
                                              : npub.shortPubkey(selfPubkey)),
                                      style: HyfaeText.heading,
                                      overflow: TextOverflow.ellipsis,
                                    ),
                                    Text(
                                      l10n.drawerProfileSubtitle,
                                      style: const TextStyle(
                                        color: HyfaeTokens.textSecondary,
                                        fontSize: 12,
                                      ),
                                    ),
                                  ],
                                ),
                              ),
                            ],
                          );
                          if (selfPubkey == null) return row;
                          return InkWell(
                            onTap: () => _push(
                              context,
                              const ProfileScreen(),
                              name: 'profile',
                            ),
                            child: row,
                          );
                        },
                      ),
                    ),
                    const Divider(height: 1),
                    Flexible(
                      child: SingleChildScrollView(
                        padding: const EdgeInsets.all(HyfaeTokens.space4),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.stretch,
                          children: <Widget>[
                            // The custody section (ui-redesign): saved
                            // posts and the tag subscriptions - the
                            // drawer is where they live now.
                            _MenuTile(
                              icon: Icons.bookmark_border,
                              label: l10n.drawerSaved,
                              onTap: () => _push(
                                context,
                                const SavedScreen(),
                                name: 'saved',
                              ),
                            ),
                            _MenuTile(
                              icon: Icons.tag,
                              label: l10n.drawerTags,
                              // The tags entry PUSHES THE WHOLE PAGE
                              // (the owner's correction: the two
                              // surfaces' open behaviors were swapped —
                              // Subscriptions is the drawer from the
                              // feed's rail, Tags is the full page from
                              // the menu). Same merged sheet widget —
                              // it is a Scaffold with its own app bar,
                              // so it stands alone as a route.
                              //
                              // The sheet's deferred callbacks (open a
                              // tag, manage aliases) cannot use THIS
                              // context: _push pops the drawer first,
                              // unmounting it, so a callback that runs
                              // later finds a defunct Navigator and the
                              // tap dies silently (the user's report:
                              // menu tag chips did nothing). The ROOT
                              // navigator outlives the drawer; the
                              // pushed Tags page's own row callbacks
                              // run against it.
                              //
                              // Captured HERE, not inside the closure:
                              // a lazy `Navigator.of(context)` from the
                              // onOpenTag closure threw "Null check
                              // operator used on a null value" — by the
                              // time the row's onTap ran, the drawer's
                              // element was unmounted and the lookup
                              // was on a defunct context. Same rule as
                              // _push itself: look the navigator up
                              // before the pop.
                              onTap: () {
                                final NavigatorState root = Navigator.of(
                                  context,
                                  rootNavigator: true,
                                );
                                _push(
                                  context,
                                  TagSubscriptionsSheet(
                                    onOpenTag: (tag) => root.push(
                                      MaterialPageRoute<void>(
                                        builder: (_) =>
                                            FeedScreen(initialTag: tag),
                                      ),
                                    ),
                                    onManageAliases: (tag) =>
                                        TagAliasSheet.show(
                                          context,
                                          seedTag: tag,
                                        ),
                                    onOpenAggregate: (TagAggregate group) {
                                      if (group.tags.isNotEmpty) {
                                        TagAliasSheet.show(
                                          context,
                                          seedTag: group.tags.first,
                                        );
                                      }
                                    },
                                  ),
                                  name: 'tags',
                                );
                              },
                            ),
                            _MenuTile(
                              icon: Icons.festival_outlined,
                              label: l10n.drawerEvents,
                              onTap: () => _push(
                                context,
                                const EventsScreen(),
                                name: 'events',
                              ),
                            ),
                            // The objects section (the objects
                            // feature): links and media as
                            // addressable things, the tags section's
                            // own category shape.
                            _MenuTile(
                              icon: Icons.category_outlined,
                              label: l10n.drawerObjects,
                              onTap: () => _push(
                                context,
                                const ObjectsScreen(),
                                name: 'objects',
                              ),
                            ),
                            const Divider(height: HyfaeTokens.space4),
                            _MenuTile(
                              icon: Icons.group_outlined,
                              label: l10n.circlesTitle,
                              onTap: () => _push(
                                context,
                                const CirclesScreen(),
                                name: 'circles',
                              ),
                            ),
                            _MenuTile(
                              icon: Icons.devices_other,
                              label: l10n.devicesTitle,
                              onTap: () => _push(
                                context,
                                const DevicesScreen(),
                                name: 'devices',
                              ),
                            ),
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
                              icon: Icons.person_outline,
                              label: l10n.navTabProfile,
                              onTap: () => _push(
                                context,
                                ProfileScreen(),
                                name: 'profile',
                              ),
                            ),
                            _MenuTile(
                              icon: Icons.shield_outlined,
                              label: l10n.accountTitle,
                              onTap: () => _push(
                                context,
                                const AccountScreen(),
                                name: 'account',
                              ),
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
                                const NetworkMapScreen(),
                                name: 'network-map',
                              ),
                            ),
                            // network view (network-view ticket 11): the coverage screen —
                            // relays held, follow coverage, and the forwarding layer — its
                            // own destination next to the map, because "how am I connected"
                            // is its own mental object (the ticket's settled placement).
                            _MenuTile(
                              icon: Icons.route_outlined,
                              label: l10n.menuNetworkCoverage,
                              onTap: () => _push(
                                context,
                                const NetworkViewScreen(),
                                name: 'network-coverage',
                              ),
                            ),
                            // The report flow (product-insights
                            // ticket 02): the drawer is the one entry
                            // point, and the drawer opens from the
                            // feed - the DM surface has no report
                            // affordance, so a DM can never ride a
                            // report by accident (the grilling's Q5).
                            _MenuTile(
                              icon: Icons.report_problem_outlined,
                              label: l10n.reportTitle,
                              // The sheet, not a page: ReportIssueSheet
                              // is a bottom-sheet body with no Scaffold
                              // of its own, so a MaterialPageRoute push
                              // rendered it without a Material ancestor
                              // and every chip/field in it threw "No
                              // Material widget found" — the report
                              // screen's crash. Its show() API opens the
                              // modal bottom sheet the widget was built
                              // for.
                              onTap: () {
                                Navigator.of(context).pop();
                                ReportIssueSheet.show(context, 'feed');
                              },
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
              ),
            ),
          ),
        ),
      ],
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
