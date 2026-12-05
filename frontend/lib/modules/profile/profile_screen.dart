import 'dart:async';

import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine/engine_helper.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../shared/engine_provider.dart';
import 'package:frontend/src/core/ffi/hyfae_engine.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/avatar_widget.dart';
import '../../shared/widgets/copyable_error_text.dart';
import '../../shared/widgets/radar_chart.dart';
import '../settings/flagger_widgets.dart';
import '../settings/settings_screen.dart';
import '../settings/storage_scope_screen.dart';
import '../trust/rating_source.dart';
import '../trust/rating_service.dart';
import 'boosts_provider.dart';
import 'expertise_provider.dart';
import '../../shared/models/profile.dart';
import 'profile_service.dart';
import '../../shared/utils/npub.dart' as npub;
import '../../shared/utils/copy_text.dart';
import '../../shared/widgets/qr_image_safe.dart';
import '../wot_history/wot_history_screen.dart';
import '../../src/core/identity/identity_provider.dart';
import '../dm/dm_chat_screen.dart';
import 'hyfae_node_marker.dart';
import 'identity_state_section.dart';
import 'network_map_screen.dart';
import 'network_provider.dart';
import 'qr_scan_screen.dart';
import 'mutes_provider.dart';
import '../../shared/providers/participation_provider.dart';
import '../../shared/providers/standing_roles_provider.dart';
import '../../shared/providers/verdicts_provider.dart';
import '../../shared/providers/person_labels_provider.dart';
import '../feed/widgets/block_mute_sheet.dart';
import '../feed/widgets/moderation_sheet.dart';
import '../feed/feed_provider.dart';
import '../feed/friends_feed_provider.dart';
import '../feed/edition_display.dart';
import '../../shared/models/post.dart';
import '../feed/widgets/post_card.dart';
import '../feed/post_screen.dart';
import '../../shared/widgets/network_ask_consent.dart';

/// The profile screen owns its [TabController] (not a
/// [DefaultTabController]) for one reason: the expertise cloud's chip
/// tap on the Reputation tab must JUMP to the Posts tab whose list it
/// narrows — the user's report was "clicking on tags in the expertise
/// tab does nothing", and the nothing was the tap writing a filter the
/// Posts tab (off-screen, disposed) never re-queried and the user
/// never navigated to see. A widget-level controller hands the chip
/// that jump (select the tag, then animateTo the Posts tab).
class ProfileScreen extends ConsumerStatefulWidget {
  const ProfileScreen({super.key, this.authorPubkey});

  /// If set, show this author's profile instead of the local user's.
  final String? authorPubkey;

  @override
  ConsumerState<ProfileScreen> createState() => _ProfileScreenState();
}

class _ProfileScreenState extends ConsumerState<ProfileScreen>
    with SingleTickerProviderStateMixin {
  late final TabController _tabController = TabController(
    length: widget.authorPubkey == null ? 3 : 4,
    vsync: this,
  );

  @override
  void initState() {
    super.initState();
    // The author-posts family is keepAlive by design (network-pooling
    // ticket 11), so a profile opened earlier can still hold the page it
    // had then. A deliberate open must revalidate: posts that arrived
    // through the feed since that read must not stay hidden behind a
    // stale empty state.
    Future<void>.microtask(() {
      if (!mounted) return;
      ref.invalidate(
        authorPostsProvider((author: widget.authorPubkey, tag: null)),
      );
    });
    _standSurfaceLeg();
  }

  // The profile surface leg (the surface-following rendezvous): the
  // author's archive REQ, stood when the profile opens and dropped when
  // it closes. The author's outbox relays come from the relay-list
  // discovery the profile's own fetch already performed, so the planner
  // routes without extra work.
  Future<void> _standSurfaceLeg() async {
    final String? author = widget.authorPubkey;
    if (author == null || author.isEmpty) return;
    // Fire-and-forget by design (the tag feed's own rule): the leg's
    // lifetime is the screen's, and the send's return value is the
    // enqueue status (an int), not the route report — the result arrives
    // through the result event. Awaiting it would make teardown race
    // the engine's own leg teardown, and reading it as the report is
    // how this screen used to fire an "error" SnackBar on every open
    // (send resolves 0, the map read finds no 'accepted', the SnackBar
    // prints `0 / accepted: / fallback: false`).
    _engine = ref.read(engineProvider);
    unawaited(
      _engine!
          .send(
            EngineRequest(
              requestId: EngineHelper.nextRequestId(),
              module: BackendEndpoints.netModule,
              operation: BackendEndpoints.netSurfaceStand,
              type: EngineOperationType.command,
              payload: {
                'id': 'profile:$author',
                'kinds': [1],
                'authors': [author],
              },
            ),
          )
          .catchError((Object _) => 0),
    );
  }

  Future<void> _dropSurfaceLeg() async {
    final String? author = widget.authorPubkey;
    if (author == null || author.isEmpty) return;
    final HyfaeEngine? engine = _engine;
    if (engine == null) return;
    // Best-effort cleanup (the tag feed's own rule): a closed engine
    // must not crash dispose — the engine's own surface legs die with
    // the connection anyway.
    unawaited(
      engine
          .send(
            EngineRequest(
              requestId: EngineHelper.nextRequestId(),
              module: BackendEndpoints.netModule,
              operation: BackendEndpoints.netSurfaceDrop,
              type: EngineOperationType.command,
              payload: {'id': 'profile:$author'},
            ),
          )
          .catchError((Object _) => 0),
    );
  }

  Timer? _contextPoll;
  HyfaeEngine? _engine;

  @override
  void dispose() {
    _contextPoll?.cancel();
    _dropSurfaceLeg();
    _tabController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final String? authorPubkey = widget.authorPubkey;
    final AsyncValue<List<String>> followsAsync = ref.watch(followsProvider);
    final identityState = ref.watch(identityProvider);
    final bool viewingOther = authorPubkey != null;
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String? localDataPubkey =
        authorPubkey ?? identityState.value?['pubkey']?.toString();

    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.profileTitle),
        actions: <Widget>[
          // Day-zero DM entry (live-testing audit): the conversation
          // list only ever shows threads that already exist, so
          // without a profile entry a user with no conversations can
          // never start one — the empty state's own copy says "start
          // one from a profile", which was a promise nothing kept.
          // Hidden for a muted peer (review round over block-and-report
          // ticket 01): the conversation list already hides their
          // thread, and dm.send refuses a muted peer loudly — offering
          // the entry would park the user on a chat that can only
          // error. The unmute is the door.
          if (viewingOther &&
              !(ref.watch(mutesProvider).value ?? const <String>[]).contains(
                authorPubkey,
              ))
            IconButton(
              icon: const Icon(Icons.chat_bubble_outline),
              tooltip: l10n.profileMessageTooltip,
              onPressed: () {
                Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    builder: (_) => DmChatScreen(peerPubkey: authorPubkey),
                  ),
                );
              },
            ),
          // The rare, consequential person verbs (block-and-report
          // tickets 01/02) behind the kebab — the post card's own
          // idiom: a ListTile sheet with Mute behind its confirm and
          // Report opening the person report sheet. They used to be
          // the body's second and third rows (red mute hairline right
          // under Follow, Report a full row under that): the severity
          // ladder sat at the TOP of the page while the verbs a viewer
          // actually came for waited below the fold. First screenful
          // now: Follow; consequences: here.
          if (viewingOther)
            IconButton(
              icon: const Icon(Icons.more_vert),
              tooltip: l10n.profileAuthorActionsTooltip,
              onPressed: () =>
                  _AuthorActionsSheet.show(context, authorPubkey: authorPubkey),
            ),
          if (localDataPubkey != null)
            IconButton(
              icon: const Icon(Icons.storage_outlined),
              tooltip: l10n.storageProfileLocalData,
              onPressed: () {
                Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    settings: const RouteSettings(name: 'profile-local-data'),
                    builder: (_) => StorageScopeScreen.person(
                      localDataPubkey,
                      showOwnProtection: !viewingOther,
                    ),
                  ),
                );
              },
            ),
          IconButton(
            icon: const Icon(Icons.settings_outlined),
            onPressed: () {
              Navigator.of(context).push(
                MaterialPageRoute<void>(builder: (_) => const SettingsScreen()),
              );
            },
          ),
        ],
        // Tab bar pinned to the AppBar bottom.
        //
        // The label TIERS are not picked here any more — they live in
        // `ThemeData.tabBarTheme`, where the same rule is answered once
        // instead of once per screen. What this bar picked was
        // `unselectedLabelColor: textMuted` (= textTertiary, the decoration
        // tier): 2.20:1 on this bar's own app-bar fill, on the three words
        // a reader has to read in order to reach the tab at all. The only
        // thing left here is the indicator's WEIGHT, which is geometry
        // specific to this app bar's height, not a tier.
        bottom: TabBar(
          controller: _tabController,
          tabs: <Tab>[
            Tab(text: l10n.profileTabPosts),
            Tab(text: l10n.profileTabCorrections),
            Tab(text: l10n.profileTabReputation),
            if (viewingOther) Tab(text: l10n.profileTabModeration),
          ],
          indicatorWeight: 1.5,
        ),
      ),
      // The old network-graph visualization is gone (ticket 25): it
      // rendered hard-coded fake nodes, and a real graph-read API
      // stays on map's fog list. The follow list below is the
      // real data that survives.
      // The viewer's own follow list gates only the OWN profile's body:
      // its tabs consume the list (the network-map count, the follows
      // section — every other-profile use is behind a !viewingOther
      // branch). Gating a STRANGER's profile on it made viewing anyone
      // wait for a list this screen does not read for them.
      body: viewingOther
          ? _profileTabs(const <String>[], identityState, authorPubkey, ref)
          : followsAsync.when(
        loading: () => const Center(
          child: CircularProgressIndicator(color: HyfaeColors.accent),
        ),
        error: (error, stack) => Center(
          child: Text(
            l10n.profileFollowsLoadFailed(error.toString()),
            style: const TextStyle(color: HyfaeColors.red),
          ),
        ),
        data: (List<String> follows) {
          return _profileTabs(follows, identityState, authorPubkey, ref);
        },
      ),
      floatingActionButton: viewingOther
          ? null
          : FloatingActionButton.extended(
              heroTag: 'profile_fab',
              // Named for what it opens. The label here was `commonFollow` —
              // the same word the one-tap follow toggle on a person's profile
              // wears — but this button opens a sheet that asks for a stranger's
              // npub, which is the opposite direction of travel: the profile's
              // Follow button follows someone you are already looking at, this
              // one connects a node you have to know the key of. A control named
              // after a different control is copy that lies about behavior, and
              // the honest name already existed in both locales as the sheet's
              // own title. The glyph is the network map's `hub`, for the same
              // reason: it is the app's existing "network" mark.
              //
              // `Colors.white` on the accent fill went the same way as the
              // follow button's — that pairing is the one the theme already
              // forbids for an accent fill (theme_contrast_test.dart asserts
              // [HyfaeTokens.bg] on accent at ≥4.5).
              onPressed: () => _showFollowModal(context, ref, identityState),
              backgroundColor: HyfaeColors.accent,
              foregroundColor: HyfaeColors.bg,
              icon: const Icon(Icons.hub_outlined),
              label: Text(
                l10n.profileExtendNetworkTitle,
                style: const TextStyle(fontWeight: FontWeight.bold),
              ),
            ),
    );
  }

  /// The profile's three tabs (plus a followed labeler's detail when one
  /// is named). Extracted from the body's followsAsync.when so the own
  /// profile's load can gate it while a stranger's profile renders
  /// immediately — the tabs' only real consumption of the follows list
  /// sits behind the !viewingOther branches.
  Widget _profileTabs(
    List<String> follows,
    AsyncValue<Map<String, dynamic>?> identityState,
    String? authorPubkey,
    WidgetRef ref,
  ) {
    return TabBarView(
      controller: _tabController,
      children: <Widget>[
        // ── Tab 1: Posts ───────────────────────────────────────
        _PostsTab(
          follows: follows,
          identityState: identityState,
          authorPubkey: authorPubkey,
          viewingOther: authorPubkey != null,
        ),

        // ── Tab 2: Corrections ────────────────────────────────
        _CorrectionsTab(viewingOther: authorPubkey != null),

        // ── Tab 3: Reputation ─────────────────────────────────
        _ReputationTab(
          authorPubkey: authorPubkey,
          viewingOther: authorPubkey != null,
          onTagSelected: () => _tabController.animateTo(0),
        ),
        if (authorPubkey != null)
          FlaggerDetailBody(
            labeler: authorPubkey,
            profileBuilder: (pubkey) => ProfileScreen(authorPubkey: pubkey),
          ),
      ],
    );
  }

  void _showFollowModal(
    BuildContext context,
    WidgetRef ref,
    AsyncValue<Map<String, dynamic>?> identityState,
  ) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final TextEditingController npubController = TextEditingController();
    // The camera is a mobile capability (mobile_scanner's native tiers);
    // desktop and web keep the paste field, no dead scanner control.
    final bool scanAvailable =
        !kIsWeb && (Platform.isAndroid || Platform.isIOS);

    // The controller outlives the sheet's builders; dispose it once the
    // sheet is gone (the showQuoteDialog rule — a leaked
    // TextEditingController keeps its listeners and typed text alive
    // for nothing).
    unawaited(
      showModalBottomSheet<void>(
        context: context,
        isScrollControlled: true,
        backgroundColor: Colors.transparent,
        builder: (BuildContext ctx) {
          return Padding(
            padding: EdgeInsets.only(
              bottom: MediaQuery.of(ctx).viewInsets.bottom,
            ),
            child: Container(
              decoration: BoxDecoration(
                color: HyfaeColors.bg,
                borderRadius: const BorderRadius.vertical(
                  top: Radius.circular(24),
                ),
                border: Border.all(color: HyfaeColors.border, width: 0.5),
              ),
              padding: const EdgeInsets.symmetric(horizontal: 24, vertical: 32),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Text(
                    l10n.profileExtendNetworkTitle,
                    style: const TextStyle(
                      color: HyfaeColors.text,
                      fontSize: 22,
                      fontWeight: FontWeight.bold,
                    ),
                    textAlign: TextAlign.center,
                  ),
                  const SizedBox(height: 8),
                  Text(
                    l10n.profileExtendNetworkBody,
                    style: const TextStyle(
                      color: HyfaeColors.textDim,
                      fontSize: 13,
                    ),
                    textAlign: TextAlign.center,
                  ),
                  const SizedBox(height: 24),
                  TextField(
                    controller: npubController,
                    style: const TextStyle(color: HyfaeColors.text),
                    decoration: InputDecoration(
                      labelText: l10n.profileTargetNodeIdentifier,
                      labelStyle: const TextStyle(color: HyfaeColors.textDim),
                      // The scan entry (was a decorative prefix icon): the
                      // camera reads the other device's QR — or an image
                      // of one — and hands the payload to this field.
                      suffixIcon: scanAvailable
                          ? IconButton(
                              icon: const Icon(
                                Icons.qr_code_scanner,
                                color: HyfaeColors.accent,
                              ),
                              tooltip: l10n.qrScanTitle,
                              onPressed: () async {
                                final String? scanned =
                                    await Navigator.of(context).push(
                                  MaterialPageRoute<String>(
                                    settings: const RouteSettings(
                                      name: 'qr-scan',
                                    ),
                                    builder: (_) => const QrScanScreen(),
                                  ),
                                );
                                if (scanned != null && scanned.isNotEmpty) {
                                  npubController.text = scanned;
                                }
                              },
                            )
                          : null,
                      enabledBorder: OutlineInputBorder(
                        borderRadius: BorderRadius.circular(12),
                        borderSide: const BorderSide(color: HyfaeColors.border),
                      ),
                      focusedBorder: OutlineInputBorder(
                        borderRadius: BorderRadius.circular(12),
                        borderSide: const BorderSide(color: HyfaeColors.accent),
                      ),
                    ),
                  ),
                  const SizedBox(height: 24),
                  ElevatedButton(
                    onPressed: () async {
                      final targetNpub = npubController.text.trim();
                      if (targetNpub.isEmpty) return;

                      final identity = identityState.value;
                      if (identity == null) {
                        ScaffoldMessenger.of(context).showSnackBar(
                          SnackBar(
                            content: CopyableErrorText(
                              l10n.profileNoLocalIdentity,
                            ),
                          ),
                        );
                        return;
                      }

                      // The optimistic set keys on hex; the user may paste
                      // either spelling. A malformed key is a request
                      // error the user can fix, not a follow attempt.
                      final String? targetPubkey = npub.normalizePubkey(
                        targetNpub,
                      );
                      if (targetPubkey == null) {
                        ScaffoldMessenger.of(context).showSnackBar(
                          SnackBar(
                            content: CopyableErrorText(
                              l10n.profileInvalidPubkey,
                            ),
                          ),
                        );
                        return;
                      }
                      if (targetPubkey == identity['pubkey']) {
                        ScaffoldMessenger.of(context).showSnackBar(
                          SnackBar(
                            content: CopyableErrorText(
                              l10n.profileOwnKeyNotAFollow,
                            ),
                          ),
                        );
                        return;
                      }

                      try {
                        // Optimistic: the controller applies the edge
                        // immediately and reconciles on the response —
                        // a slow publish/replan on a relay-restricted
                        // host no longer freezes the modal on this await.
                        await ref
                            .read(followsProvider.notifier)
                            .follow(targetPubkey, target: targetNpub);

                        // The guard and the pop must name the SAME
                        // context: ctx is the sheet the reader tapped in,
                        // and only ctx.mounted answers "is the sheet
                        // still there?" — checking the screen's context
                        // (always mounted) then popping the sheet's threw
                        // the async-gap crash whenever the sheet was
                        // already dismissed during the await. The
                        // snackbar rides the screen's context, which
                        // survives the sheet closing either way.
                        if (ctx.mounted) Navigator.pop(ctx);
                        if (!context.mounted) return;
                        ScaffoldMessenger.of(context).showSnackBar(
                          SnackBar(
                            content: Text(
                              l10n.profileFollowedQueued,
                              style: const TextStyle(color: HyfaeColors.accent),
                            ),
                          ),
                        );
                      } catch (e) {
                        if (context.mounted) {
                          ScaffoldMessenger.of(context).showSnackBar(
                            SnackBar(
                              content: CopyableErrorText(
                                l10n.commonFollowFailed(e.toString()),
                              ),
                            ),
                          );
                        }
                      }
                    },
                    style: ElevatedButton.styleFrom(
                      backgroundColor: HyfaeColors.accent,
                      // The accent fill's label reads HyfaeColors.bg —
                      // Colors.white on accent is the one pairing the
                      // theme forbids (theme_contrast_test.dart asserts
                      // it; this button was the file's last holdout).
                      foregroundColor: HyfaeColors.bg,
                      padding: const EdgeInsets.symmetric(vertical: 16),
                      shape: RoundedRectangleBorder(
                        borderRadius: BorderRadius.circular(12),
                      ),
                    ),
                    child: Text(
                      l10n.commonFollow,
                      style: const TextStyle(
                        fontSize: 16,
                        fontWeight: FontWeight.bold,
                      ),
                    ),
                  ),
                ],
              ),
            ),
          );
        },
      ).whenComplete(npubController.dispose),
    );
  }
}

// ════════════════════════════════════════════════════════════════════════════
// Tab 1 – Posts (existing profile content)
// ════════════════════════════════════════════════════════════════════════════

class _PostsTab extends ConsumerWidget {
  const _PostsTab({
    required this.follows,
    required this.identityState,
    this.authorPubkey,
    this.viewingOther = false,
  });

  final List<String> follows;
  final AsyncValue<Map<String, dynamic>?> identityState;
  final String? authorPubkey;
  final bool viewingOther;

  @override
  Widget build(BuildContext context, WidgetRef watchRef) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return SingleChildScrollView(
      child: Column(
        children: <Widget>[
          // User Header
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 24.0),
            child: Column(
              children: [
                // The stored kind-0 profile when this node holds one
                // (kind-0-profiles ticket 03): the author's own avatar
                // and name, falling back to the previous person icon
                // and short-key/you text otherwise.
                _ProfileIdentityHeader(
                  authorPubkey: authorPubkey,
                  viewingOther: viewingOther,
                ),
              ],
            ),
          ),

          // Pubkey card: the VIEWED author's key, not the local identity's.
          // The old unconditional read of identityState showed your own
          // npub on other users' profiles — copying it and following it
          // followed yourself (user report: "it follows me"). Viewing
          // someone else renders their hex as an npub; the local identity
          // keeps its stored nostrNpub spelling.
          Builder(
            builder: (context) {
              String pubkeyNpub;
              if (viewingOther) {
                pubkeyNpub = npub.encodeNpub(authorPubkey ?? '') ?? '';
              } else {
                pubkeyNpub =
                    (identityState.value?['nostrNpub'] as String?) ?? '';
              }
              if (pubkeyNpub.isEmpty) return const SizedBox.shrink();
              return Padding(
                padding: const EdgeInsets.symmetric(
                  horizontal: 16,
                  vertical: 4,
                ),
                child: InkWell(
                  onTap: () => showDialog<void>(
                    context: context,
                    builder: (_) => _NpubQrDialog(npub: pubkeyNpub),
                  ),
                  borderRadius: BorderRadius.circular(8),
                  child: Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 12,
                      vertical: 8,
                    ),
                    decoration: BoxDecoration(
                      color: HyfaeColors.card,
                      borderRadius: BorderRadius.circular(8),
                      border: Border.all(color: HyfaeColors.border, width: 0.5),
                    ),
                    child: Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        const Icon(
                          Icons.key_outlined,
                          size: 14,
                          color: HyfaeColors.textDim,
                        ),
                        const SizedBox(width: 6),
                        // The content tier, not the decoration tier. This
                        // string is the one thing on the screen the user is
                        // meant to COPY and send to someone: a key read off
                        // a clipboard is unverifiable, and a key the reader
                        // cannot check before sending is how a wrong identity
                        // gets shared. Routing metadata is decoration; a
                        // credential you are handing to a stranger is not.
                        // FULL, not truncated: a truncated key cannot be
                        // verified by the person reading it, and the copy
                        // affordance next to it copies the whole thing —
                        // a visible half-key with a full-key clipboard is
                        // exactly the trap the verified handoff avoids.
                        // Flexible with a two-line wrap: a 63-character
                        // bech32 string inside a min-size row overflows at
                        // any phone width.
                        Expanded(
                          child: Text(
                            pubkeyNpub,
                            maxLines: 2,
                            softWrap: true,
                            style: const TextStyle(
                              color: HyfaeColors.textDim,
                              fontSize: 11,
                              fontFamily: 'monospace',
                            ),
                          ),
                        ),
                        const SizedBox(width: 6),
                        // The only hint that the chip does anything at all,
                        // so it is a meaningful graphic (3:1), not ornament.
                        const Icon(
                          Icons.copy,
                          size: 12,
                          color: HyfaeColors.textDim,
                        ),
                        const SizedBox(width: 6),
                        // The QR: two devices side by side is the verified
                        // handoff the copy path cannot be — the receiver
                        // scans instead of pasting, so nothing in between
                        // can swap the key.
                        const Icon(
                          Icons.qr_code_2,
                          size: 12,
                          color: HyfaeColors.textDim,
                        ),
                      ],
                    ),
                  ),
                ),
              );
            },
          ),

          // What this device knows about the key itself (key-custody ticket
          // 05): a self-signed compromise alarm, and any stated successor.
          // Above the follow action on purpose - it is a fact about the
          // key that action uses, and a warning under the button it concerns
          // is decoration.
          if (viewingOther) IdentityStateSection(authorPubkey: authorPubkey!),
          // Network-pooling ticket 10: the hyfae-node line — a published
          // capabilities document marks the profile's pubkey as a hyfae
          // node and names what it speaks.
          if (viewingOther) HyfaeNodeMarker(authorPubkey: authorPubkey!),

          // Follow/unfollow directly on the viewed author's profile
          // (user report): the npub-paste modal stays for following
          // someone by pasted key, this covers the tapped-in case.
          if (viewingOther) _FollowAuthorButton(authorPubkey: authorPubkey!),

          // The standing action row (moderation-standing ticket 06):
          // vouch / stop vouching (public) and exclude / stop
          // excluding (private), the tri-state role pair a flagger can
          // hold. Below the follow action for the same reason the
          // person-flags section is: the relationship you control
          // directly first, the judgments about whose labels count
          // after it.
          if (viewingOther) _StandingActionsRow(authorPubkey: authorPubkey!),

          // The trusted person-label surface (ticket 02): what people
          // this viewer trusts say about this person. It now follows
          // the viewer's own follow action: the verdicts of people you
          // trust, after the relationship you control directly.
          if (viewingOther) _PersonFlagsSection(authorPubkey: authorPubkey!),

          // The real-person badge (moderation-standing ticket 07+08):
          // how many of the people this viewer trusts attest this is a
          // real person. Badge only — no gate anywhere reads it.
          if (viewingOther) _RealPersonBadge(authorPubkey: authorPubkey!),

          // The peer's media participation (fix-continuation Display):
          // the seed/leech classification and exchange ratio this
          // device has observed for them, right beside the trust
          // surfaces. Renders nothing when no exchange was observed —
          // a fabricated 0 would claim a reading the ledger never
          // earned.
          if (viewingOther) _PeerParticipationLine(authorPubkey: authorPubkey!),

          // The network map (only for local user): the restore of the
          // graph that used to sit here, removed in ui-rework ticket 25
          // because it rendered hard-coded fake nodes against a
          // never-real API. network-map-v2 puts it back over the real
          // rendezvous.graph read: everyone this node knows, their
          // advertised relays, ours.
          if (!viewingOther)
            Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: 16.0,
                vertical: 8.0,
              ),
              child: _NetworkMapTile(
                peopleCount: follows.length,
                onTap: () => Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    builder: (_) => const NetworkMapScreen(),
                  ),
                ),
              ),
            ),

          // Follows section (only for local user) — the network-map
          // visualization that used to sit above it is removed, not
          // stubbed (ticket 25): it rendered hard-coded fake nodes.
          if (!viewingOther) ...[
            Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: 16.0,
                vertical: 8.0,
              ),
              child: Align(
                alignment: Alignment.centerLeft,
                child: Text(
                  l10n.profileFollowsSection,
                  style: const TextStyle(
                    color: HyfaeColors.textDim,
                    fontSize: 13,
                    fontWeight: FontWeight.w600,
                    letterSpacing: 0.5,
                  ),
                ),
              ),
            ),
          ],

          // Follows list (only for local user)
          if (!viewingOther) ...[
            if (follows.isEmpty)
              // In the slot its rows would have filled, wearing the
              // section's own alignment.
              //
              // It was `EdgeInsets.all(32)` around a `Center`: one sentence
              // floating in a 64px band, centred across the page under a
              // left-aligned header. Two defects in one widget. The band is
              // dead scroll (the activity card's void, smaller: `Follows`,
              // nothing, nothing, nothing, "No direct connections yet.",
              // nothing — the section read as unfinished). And centring is the
              // alignment of a PAGE-level message, so a reader meeting this
              // mid-page, between "Follows" and their own posts, cannot tell
              // which of the three things is empty. Left-aligned at the list's
              // own 16px inset, at the same offset a row's first line would
              // sit, the sentence answers the question the header asked.
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 12, 16, 8),
                // `Align`, not merely dropping the `Center`: this Column
                // defaults to `CrossAxisAlignment.center`, so any child that
                // sizes to its text is centred by the PARENT — which is also
                // why the header above wraps itself the same way. The rows
                // escape it only because a ListView takes the full width.
                // First attempt here dropped `Center` and the regenerated
                // shot showed the sentence in exactly the same place.
                child: Align(
                  alignment: Alignment.centerLeft,
                  child: Text(
                    l10n.profileNoConnections,
                    style: const TextStyle(color: HyfaeColors.textDim),
                  ),
                ),
              )
            else
              ListView.builder(
                shrinkWrap: true,
                physics: const NeverScrollableScrollPhysics(),
                padding: const EdgeInsets.symmetric(horizontal: 16),
                itemCount: follows.length,
                itemBuilder: (context, index) {
                  final String follow = follows[index];

                  return InkWell(
                    onTap: () {
                      Navigator.of(context).push(
                        MaterialPageRoute<void>(
                          builder: (_) => ProfileScreen(authorPubkey: follow),
                        ),
                      );
                    },
                    child: Container(
                      margin: const EdgeInsets.only(bottom: 8),
                      padding: const EdgeInsets.all(12),
                      decoration: BoxDecoration(
                        color: HyfaeColors.card,
                        borderRadius: BorderRadius.circular(10),
                        border: Border.all(
                          color: HyfaeColors.border,
                          width: 0.5,
                        ),
                      ),
                      child: Row(
                        children: <Widget>[
                          // ONE request for this row's identity, and the
                          // letter is derived from the answer.
                          //
                          // This row asked twice — two `FutureBuilder`s over
                          // the same `ProfileService.get`, one for the avatar
                          // and one for the name — and neither answer fed the
                          // other, because the letter was not derived from the
                          // answer at all: it was `follow.substring(0, 1)`, the
                          // first character of the RAW PUBKEY, while the label
                          // beside it was the kind-0 name. `profile_own.png`
                          // therefore read "A  Local node keeper". An avatar
                          // initial exists to confirm the name next to it when
                          // there is no picture to confirm it; this one
                          // confirmed a different string, in the one list where
                          // the reader is deciding whom they are connected to.
                          // (Two futures also meant the pair could disagree in
                          // TIME: the name arrives before the avatar resolves,
                          // and the row shows a letter for nobody for a frame.)
                          //
                          // The mark is the widget's to derive, from the string
                          // this row displays. The first version of this fix
                          // recomputed the initial here by hand — correct, and
                          // still the same two-line mistake waiting for the next
                          // call site to get it wrong; `AvatarWidget(name:)` is
                          // the version where glyph and label cannot disagree,
                          // because they are derived from one value.
                          Expanded(
                            child: FutureBuilder<Profile>(
                              // The cached family future: a bare
                              // ProfileService.get here re-issued the
                              // profile.get round trip on every rebuild of
                              // the parent (one profile view became N+1
                              // engine calls).
                              future: watchRef.read(
                                profileProvider(follow).future,
                              ),
                              builder: (context, snapshot) {
                                // The stored kind-0 name when this node
                                // holds one; the short npub spelling
                                // otherwise — the raw hex this row used
                                // to render read as "some long string"
                                // (user report).
                                final String stored =
                                    snapshot.data?.nickname ?? '';
                                final String label = stored.isNotEmpty
                                    ? stored
                                    : npub.shortPubkey(follow);
                                final String url =
                                    snapshot.data?.avatarUrl ?? '';
                                return Row(
                                  children: <Widget>[
                                    // `stored`, not `label`: while the name
                                    // hasn't arrived (or never will), `label`
                                    // is the short npub, and the circle would
                                    // then read "N" — a key fragment wearing
                                    // an initial's clothes, which is the
                                    // defect this row had before. The key
                                    // identifies in the text line; the glyph
                                    // says no name is known.
                                    AvatarWidget(
                                      url: url.isEmpty ? null : url,
                                      avatarCid: snapshot.data?.avatarCid,
                                      avatarSha256: snapshot.data?.avatarSha256,
                                      radius: 20,
                                      name: stored,
                                    ),
                                    const SizedBox(width: 12),
                                    Expanded(
                                      child: Text(
                                        label,
                                        style: const TextStyle(
                                          color: HyfaeColors.text,
                                          fontSize: 12,
                                        ),
                                      ),
                                    ),
                                    // The standing framing
                                    // (moderation-standing ticket 06):
                                    // 'vouched' when this viewer
                                    // publicly vouches for them,
                                    // 'listening' for the followed
                                    // rest. Derived from the role
                                    // state, never stored — a follow
                                    // list is who you read; the badge
                                    // says which of them carry your
                                    // published judgment. The
                                    // decoration tier (textMuted)
                                    // carries both: they are
                                    // annotations on a row whose
                                    // content is the name, and the
                                    // badge is the app's existing
                                    // small-chip idiom.
                                    if (!viewingOther)
                                      _FollowStandingBadge(
                                        vouched: watchRef
                                            .watch(standingRolesProvider)
                                            .isVouched(follow),
                                      ),
                                  ],
                                );
                              },
                            ),
                          ),
                          IconButton(
                            icon: const Icon(
                              Icons.link_off,
                              color: HyfaeColors.red,
                              size: 18,
                            ),
                            tooltip: l10n.commonUnfollow,
                            visualDensity: VisualDensity.compact,
                            padding: EdgeInsets.zero,
                            constraints: const BoxConstraints(),
                            onPressed: () async {
                              try {
                                // Optimistic: the row disappears
                                // immediately; a failure restores it and
                                // files a center notification.
                                await watchRef
                                    .read(followsProvider.notifier)
                                    .unfollow(follow);
                              } catch (e) {
                                if (context.mounted) {
                                  ScaffoldMessenger.of(context).showSnackBar(
                                    SnackBar(
                                      content: CopyableErrorText(
                                        l10n.commonUnfollowFailed(e.toString()),
                                      ),
                                    ),
                                  );
                                }
                              }
                            },
                          ),
                        ],
                      ),
                    ),
                  );
                },
              ),
          ],

          // Posts section (lvp-finishing ticket 04): the viewed author's
          // posts via post.feed {authors} — self for the own profile,
          // the tapped author for external ones (so profile navigation
          // from the feed/tap-on-author shows their posts too). The
          // expertise cloud's chip tap (sketch-gaps ticket 02) narrows
          // this list to one tag.
          _AuthorPostsSection(authorPubkey: authorPubkey),

          // Boosts section (feed-integrity ticket 06): the read back of
          // the repost acts, own profile first. A stranger's profile
          // shows their boosts too — the act list is public knowledge
          // (the kind:6 events ride the wire like the posts do).
          _BoostsSection(authorPubkey: authorPubkey),

          const SizedBox(height: 80), // FAB clearance
        ],
      ),
    );
  }
}

// ════════════════════════════════════════════════════════════════════════════
// Tab 2 – Corrections
// ════════════════════════════════════════════════════════════════════════════

// _FollowAuthorButton follows/unfollows the viewed author directly from
// their profile (user report: "there should be button directly at user
// profile for following users" — the npub-paste modal was the only path).
// Reads the current follows to render Follow vs Unfollow; the toggle goes
// through the optimistic FollowsController, so the button flips instantly
// and a failure rolls back and files a center notification.
class _FollowAuthorButton extends ConsumerWidget {
  const _FollowAuthorButton({required this.authorPubkey});

  final String authorPubkey;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AsyncValue<List<String>> followsAsync = ref.watch(followsProvider);
    final bool following = followsAsync.maybeWhen(
      data: (f) => f.contains(authorPubkey),
      orElse: () => false,
    );
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
      child: SizedBox(
        width: double.infinity,
        child: ElevatedButton.icon(
          onPressed: () => _toggle(context, ref, following),
          // THE PAIRING NO GATE COULD SEE. The Follow state is an accent
          // FILL, and `theme_contrast_test.dart` already asserts what goes on
          // an accent fill — [HyfaeTokens.bg], ≥4.5, because that is what
          // FilledButton does. This button shipped the inverse: Material
          // `Colors.white` on [HyfaeColors.accent], the label of the primary
          // action on a stranger's profile, in a pairing nothing had ever
          // measured because the token files own the colours and this one
          // came from the framework. The un-Follow state is a card-colored
          // outline, so it wears a different foreground on purpose: the tier a
          // line may wear is a function of the fill it lands on, and one
          // button with two fills needs two answers.
          //
          // `Colors.redAccent` is gone with it — this file also carries
          // [HyfaeColors.red], so the same word "Unfollow" rendered in two
          // reds a few rows apart. The red stays on the glyph and the hairline
          // (graphics owe 3:1) and off the label, which owes 4.5 and cannot
          // get it from this app's red on this app's card: see the ledger in
          // docs/agents/design-doctrine.md, "the red is a palette decision".
          icon: Icon(
            following ? Icons.link_off : Icons.person_add,
            size: 18,
            color: following ? HyfaeColors.red : HyfaeColors.bg,
          ),
          label: Text(
            following ? l10n.commonUnfollow : l10n.commonFollow,
            style: TextStyle(
              color: following ? HyfaeColors.text : HyfaeColors.bg,
              fontWeight: FontWeight.bold,
            ),
          ),
          style: ElevatedButton.styleFrom(
            backgroundColor: following ? HyfaeColors.card : HyfaeColors.accent,
            foregroundColor: following ? HyfaeColors.text : HyfaeColors.bg,
            side: following ? const BorderSide(color: HyfaeColors.red) : null,
            padding: const EdgeInsets.symmetric(vertical: 12),
            shape: RoundedRectangleBorder(
              borderRadius: BorderRadius.circular(12),
            ),
          ),
        ),
      ),
    );
  }

  Future<void> _toggle(
    BuildContext context,
    WidgetRef ref,
    bool following,
  ) async {
    // Captured before the awaits below (context use after an un-awaited
    // failure is a lint); same pattern as the settings screen.
    final AppLocalizations l10n = AppLocalizations.of(context);
    try {
      final controller = ref.read(followsProvider.notifier);
      // Optimistic: the button flips immediately; a failure restores the
      // previous state and files a center notification before rethrowing.
      if (following) {
        await controller.unfollow(authorPubkey);
      } else {
        await controller.follow(authorPubkey);
      }
      if (context.mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(
              following ? l10n.profileUnfollowed : l10n.profileFollowedQueued,
              style: const TextStyle(color: HyfaeColors.accent),
            ),
          ),
        );
      }
    } catch (e) {
      if (context.mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: CopyableErrorText(
              following
                  ? l10n.commonUnfollowFailed(e.toString())
                  : l10n.commonFollowFailed(e.toString()),
            ),
          ),
        );
      }
    }
  }
}

// _ProfileIdentityHeader renders the profile's identity card from
// the stored kind-0 metadata (kind-0-profiles ticket 03): the
// author's avatar and name when this node holds them, the previous
// person-icon + short-key presentation otherwise. Self resolves
// through the identity provider (own pubkey); others through
// profile.get directly.
class _ProfileIdentityHeader extends ConsumerWidget {
  const _ProfileIdentityHeader({
    required this.authorPubkey,
    required this.viewingOther,
  });

  final String? authorPubkey;
  final bool viewingOther;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return FutureBuilder<Profile>(
      future: _load(ref),
      builder: (BuildContext context, AsyncSnapshot<Profile> snapshot) {
        final String name = snapshot.data?.nickname ?? '';
        final String avatarUrl = snapshot.data?.avatarUrl ?? '';
        final bool loaded = snapshot.connectionState == ConnectionState.done;
        final String displayName = name.isNotEmpty
            ? name
            : (viewingOther
                  ? npub.shortPubkey(authorPubkey ?? '')
                  : l10n.profileYou);
        return Column(
          children: <Widget>[
            // The header used to bypass AvatarWidget entirely: a hand-rolled
            // 72px Container with a 2px accent ring, which made it the only
            // avatar in the app drawn at hero weight — and the OTHER branch
            // passed the literal 'U' as its initials, a placeholder letter
            // shown even though `displayName` two lines below holds a name.
            // Same widget as everywhere else now; the 2px accent ring is this
            // radius's own hero rule, so the editor's preview (40) and its
            // subject (36) finally wear the same ring.
            //
            // `name`, not `displayName` — see the rule on the widget: the
            // fallback in `displayName` is a short npub for another person
            // and the word "You" for oneself, and neither is a name. A node
            // keeper who has never published a kind-0 therefore sees the
            // glyph above the title "You", which is the truth: no name yet.
            AvatarWidget(
              url: avatarUrl.isNotEmpty ? avatarUrl : null,
              avatarCid: snapshot.data?.avatarCid,
              avatarSha256: snapshot.data?.avatarSha256,
              radius: 36,
              name: name,
            ),
            const SizedBox(height: 12),
            Text(
              // While the profile loads (and forever, when nothing was
              // ever ingested) the old short-key display stands.
              loaded ? displayName : (viewingOther ? '…' : l10n.profileYou),
              style: const TextStyle(
                color: HyfaeColors.text,
                fontSize: 18,
                fontWeight: FontWeight.w600,
              ),
            ),
            const SizedBox(height: 4),
            Text(
              viewingOther ? l10n.profileExternalNode : l10n.profileLocalNode,
              style: const TextStyle(color: HyfaeColors.textDim, fontSize: 13),
            ),
          ],
        );
      },
    );
  }

  Future<Profile> _load(WidgetRef ref) async {
    final String pubkey = viewingOther
        ? (authorPubkey ?? '')
        : (await ref.read(identityProvider.future))['pubkey'] as String;
    // The cached family future: read() returns the SAME future instance
    // across rebuilds, so the FutureBuilder does not re-run and the
    // profile.get round trip happens once per pubkey per screen visit.
    return ref.read(profileProvider(pubkey).future);
  }
}

/// Tab 2 – Corrections. For the OWN profile this is the user's own
/// corrections: this node's rating history filtered to disagreement
/// (agreement < 0), each row the rated post's excerpt with the verdict.
/// rating.history is first-person only — for another author's profile
/// there is no per-author disagreement read, so that side shows the
/// honest empty state rather than invented sample rows (the fake-data
/// shape the live-testing audit removed).
class _CorrectionsTab extends ConsumerStatefulWidget {
  const _CorrectionsTab({this.viewingOther = false});

  final bool viewingOther;

  @override
  ConsumerState<_CorrectionsTab> createState() => _CorrectionsTabState();
}

class _CorrectionsTabState extends ConsumerState<_CorrectionsTab> {
  List<RatingHistoryItem> _corrections = const <RatingHistoryItem>[];
  bool _loading = true;
  Object? _error;

  @override
  void initState() {
    super.initState();
    if (!widget.viewingOther) _load();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final items = await RatingService.history(
        engine: ref.read(engineProvider),
      );
      if (!mounted) return;
      setState(() {
        // A correction is a stated disagreement — agreement below
        // zero on the compass's x axis.
        _corrections = items
            .where((i) => i.agreement < 0)
            .toList(growable: false);
        _loading = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _error = e;
        _loading = false;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);

    if (widget.viewingOther || _error != null) {
      // Another author's disagreements are not readable (rating
      // history is first-person only) — the honest empty state; a
      // load failure is retried, not disguised as empty.
      return _error != null
          ? Center(
              child: Column(
                mainAxisAlignment: MainAxisAlignment.center,
                children: <Widget>[
                  Text(
                    l10n.wotHistoryLoadFailed,
                    style: const TextStyle(
                      color: HyfaeColors.textDim,
                      fontSize: 16,
                    ),
                  ),
                  TextButton(onPressed: _load, child: Text(l10n.commonRetry)),
                ],
              ),
            )
          : Center(
              child: Text(
                l10n.profileNoCorrections,
                style: const TextStyle(color: HyfaeColors.textDim),
              ),
            );
    }

    if (_loading) {
      return const Center(
        child: CircularProgressIndicator(color: HyfaeColors.accent),
      );
    }

    if (_corrections.isEmpty) {
      return Center(
        child: Text(
          l10n.profileNoCorrections,
          style: const TextStyle(color: HyfaeColors.textDim),
        ),
      );
    }

    return RefreshIndicator(
      onRefresh: _load,
      child: ListView.separated(
        padding: const EdgeInsets.all(12),
        itemCount: _corrections.length,
        separatorBuilder: (_, __) => const SizedBox(height: 8),
        itemBuilder: (context, index) {
          final item = _corrections[index];
          return Container(
            // The 3px amber left bar is gone. It stated "this is a
            // disagreement" in a status hue on one edge — the kit's accent-bar
            // tell — and it stated it a THIRD time: the card already carries
            // the amber edit_note glyph and the amber word "Disagree", i.e.
            // icon + text, which is what the doctrine asks a status to be
            // wearing. A bar adds no information, and as the only coloured
            // edge on the card it was the loudest thing on it.
            //
            // The comment beside it ("cannot use borderRadius with non-uniform
            // border colors") was true and irrelevant: it explained away the
            // shape rather than the bar, so removing the bar also removes the
            // reason these cards were the only square-cornered ones in the app.
            decoration: BoxDecoration(
              color: HyfaeColors.card,
              borderRadius: BorderRadius.circular(10),
              border: Border.all(color: HyfaeColors.border, width: 0.5),
            ),
            child: Padding(
              padding: const EdgeInsets.all(12),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  // Original post snippet (the rated post's excerpt,
                  // joined server-side by rating.history).
                  Text(
                    item.excerpt,
                    style: const TextStyle(
                      color: HyfaeColors.textDim,
                      fontSize: 12,
                      fontStyle: FontStyle.italic,
                      height: 1.4,
                    ),
                  ),
                  const SizedBox(height: 8),
                  const Divider(height: 1, color: HyfaeColors.border),
                  const SizedBox(height: 8),
                  // The verdict: this node's disagreement, the tags it
                  // was stated under, and when.
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: <Widget>[
                      const Icon(
                        Icons.edit_note,
                        size: 14,
                        color: HyfaeColors.amber,
                      ),
                      const SizedBox(width: 6),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: <Widget>[
                            Text(
                              l10n.wotHistoryDisagree,
                              // 10px -> the label token (11): the word that
                              // names the verdict is under the app's own floor
                              // and feeds the ratchet instead of the scale.
                              style: HyfaeText.label.copyWith(
                                color: HyfaeColors.amber,
                              ),
                            ),
                            // The tag line, or nothing. Its old fallback was
                            // `wotHistoryDisagree` — the word it sits directly
                            // under — so an untagged rating printed "Disagree"
                            // twice, one of them a duplicate of the line above
                            // rather than information. An empty tag set has
                            // nothing to say, and a card is not obliged to
                            // fill its own height to look finished.
                            if (item.tags.isNotEmpty) ...<Widget>[
                              const SizedBox(height: 2),
                              Text(
                                // With the sigil, because a tag is written
                                // `#cultivation` everywhere else in the app —
                                // the chip above, the rail, the rating row
                                // beside it. Here it was a bare word, so the
                                // same object appeared twice on one screen
                                // family under two spellings, and the one
                                // without the `#` reads as a category label
                                // rather than a link into a tag.
                                item.tags.map((String t) => '#$t').join(', '),
                                style: const TextStyle(
                                  color: HyfaeColors.text,
                                  fontSize: 12,
                                  height: 1.4,
                                ),
                              ),
                            ],
                          ],
                        ),
                      ),
                    ],
                  ),
                ],
              ),
            ),
          );
        },
      ),
    );
  }
}

// ════════════════════════════════════════════════════════════════════════════
// Tab 3 – Reputation
// ════════════════════════════════════════════════════════════════════════════

class _ReputationTab extends ConsumerStatefulWidget {
  const _ReputationTab({
    this.authorPubkey,
    this.viewingOther = false,
    this.onTagSelected,
  });

  final String? authorPubkey;
  final bool viewingOther;

  /// Jump to the Posts tab (the expertise chip's tap target): the
  /// selection narrows a list that lives on another tab, so the tap
  /// must navigate the user there or it reads as doing nothing.
  final VoidCallback? onTagSelected;

  @override
  ConsumerState<_ReputationTab> createState() => _ReputationTabState();
}

class _ReputationTabState extends ConsumerState<_ReputationTab> {
  // For the own profile, the tab now renders the node's own rating
  // history (rating.history, lvp-finishing ticket 03) — a summary card
  // plus the five most recent evaluations, with the full list behind
  // "View My Evaluations". For other users it renders the
  // viewer-relative expertise section (ui-rework ticket 11, Q7): this
  // node's own ratings of that author's posts, aggregated per tag —
  // computed from the viewer's own trust data, never published by the
  // profile owner, never presented as objective.
  List<RatingHistoryItem> _recent = const [];
  bool _loading = true;
  Object? _error;

  @override
  void initState() {
    super.initState();
    if (!widget.viewingOther) _loadHistory();
  }

  Future<void> _loadHistory() async {
    try {
      final items = await RatingService.history(
        engine: ref.read(engineProvider),
        limit: 5,
      );
      if (!mounted) return;
      setState(() {
        _recent = items;
        _loading = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _error = e;
        _loading = false;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return SingleChildScrollView(
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 24),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              Text(
                l10n.profileTrustReputation,
                style: const TextStyle(
                  color: HyfaeColors.textDim,
                  fontSize: 13,
                  fontWeight: FontWeight.w600,
                  letterSpacing: 0.5,
                ),
              ),
              if (!widget.viewingOther)
                TextButton(
                  onPressed: () {
                    Navigator.of(context).push(
                      MaterialPageRoute<void>(
                        builder: (_) => const WoTHistoryScreen(),
                      ),
                    );
                  },
                  child: Text(l10n.profileViewMyEvaluations),
                ),
            ],
          ),
          const SizedBox(height: 4),
          Text(
            widget.viewingOther
                ? l10n.profileReputationIntroOther
                : l10n.profileReputationIntroSelf,
            style: const TextStyle(color: HyfaeColors.textDim, fontSize: 11),
          ),
          const SizedBox(height: 24),

          if (widget.viewingOther) ...<Widget>[
            // Trust radar (trust-surfacing ticket 01): the same
            // viewer-relative data as the cloud below, drawn as spokes —
            // one axis per tag the viewer has established trust in the
            // author under (rated posts feed it through the wot engine's
            // GetScore). Absent tags have no spoke, never a zero one.
            _TrustRadarCard(
              watcher: (WidgetRef ref) =>
                  ref.watch(expertiseProvider(widget.authorPubkey!)),
              axisOf: (List<ExpertiseView> rows) => <RadarAxis>[
                for (final row in rows)
                  if (row.trust != null)
                    RadarAxis(
                      label: row.tag,
                      value: row.trust!,
                      // The quiet polygon is the OTHER number behind the
                      // spoke: this viewer's own average quality under
                      // the tag, distinct from the network's fused one
                      // (ticket 09: the chart shows WHICH inputs fed it).
                      quietValue: row.count > 0 ? row.avgQuality : null,
                      peersCaption: row.count > 0
                          ? l10n.profileTagChipCount(row.count)
                          : null,
                    ),
              ],
              title: l10n.profileTrustInAuthorTitle,
              subtitle: l10n.profileTrustInAuthorSubtitle,
              valueLegend: l10n.radarLegendNetworkTrust,
              quietLegend: l10n.radarLegendOwnQuality,
            ),
            const SizedBox(height: 24),
            // Viewer-relative expertise (ui-rework ticket 11, Q7): how
            // *this viewer* has rated this author's posts, per tag. The
            // header states the frame — never presented as objective
            // reputation, and a stranger the viewer never rated reads as
            // unrated, not zero.
            _ExpertiseSection(
              authorPubkey: widget.authorPubkey!,
              onTagSelected: widget.onTagSelected,
            ),
          ] else ...<Widget>[
            // Own profile (trust-surfacing ticket 01): how the accepted
            // friends whose trust shares this node ingested report
            // trusting *self*, per tag. The user's call: show it when the
            // data exists, nothing at all when it doesn't — no
            // fabricated placeholder axes.
            _TrustRadarCard(
              watcher: (WidgetRef ref) => ref.watch(friendTrustProvider),
              axisOf: (List<FriendTrustView> rows) => <RadarAxis>[
                for (final row in rows)
                  RadarAxis(
                    label: row.tag,
                    value: row.score,
                    // Formatted here, where a localization table is
                    // reachable, and passed as text: the radar paints through
                    // a CustomPainter, and the English word `'peers'` used to
                    // live inside that painter. "friends", because that is the
                    // noun this card's own title uses.
                    peersCaption: row.peers > 0
                        ? l10n.radarAxisFriendCount(row.peers)
                        : null,
                  ),
              ],
              title: l10n.profileFriendsTrustTitle,
              subtitle: l10n.profileFriendsTrustSubtitle,
            ),
            const SizedBox(height: 24),
            if (_loading)
              const Center(
                child: Padding(
                  padding: EdgeInsets.all(24),
                  child: CircularProgressIndicator(color: HyfaeColors.accent),
                ),
              )
            else if (_error != null)
              _emptyState(l10n.profileEvaluationsLoadFailed, _error.toString())
            else if (_recent.isEmpty)
              _emptyState(
                l10n.profileNoEvaluations,
                l10n.profileNoEvaluationsHint,
              )
            else ...<Widget>[for (final item in _recent) _historyRow(item)],
          ],

          const SizedBox(height: 80), // FAB clearance
        ],
      ),
    );
  }

  Widget _emptyState(String title, String subtitle) {
    return Container(
      padding: const EdgeInsets.all(24),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: HyfaeColors.border, width: 0.5),
      ),
      child: Column(
        children: [
          Icon(Icons.shield_outlined, size: 40, color: HyfaeColors.textMuted),
          const SizedBox(height: 12),
          Text(
            title,
            style: const TextStyle(
              color: HyfaeColors.text,
              fontSize: 14,
              fontWeight: FontWeight.w600,
            ),
          ),
          const SizedBox(height: 8),
          Text(
            subtitle,
            textAlign: TextAlign.center,
            style: const TextStyle(color: HyfaeColors.textDim, fontSize: 11),
          ),
        ],
      ),
    );
  }

  Widget _historyRow(RatingHistoryItem item) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final double score = item.quality * 5.0;
    final String tag = item.tags.isNotEmpty ? item.tags.first : 'general';
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: HyfaeColors.border, width: 0.5),
      ),
      child: Row(
        children: [
          _sourceIcon(item.source, score),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                // Two lines, not one. At one line of 12px the ellipsis fired
                // on every row in the artifact, so the truncation was the
                // message: "coffee-ground b…", "beat guessw…" — a row that
                // states half a word cannot jog the memory of which post it
                // is, which is the only thing this line is for.
                //
                // Honest limit: the regenerated shot still ends mid-word
                // ("Four days from soa…", "two or th…"), one line later. A
                // clamp cannot end at a word boundary in Flutter — cutting at
                // a word boundary in code needs a character count, and a
                // character count lies the moment the font scale or the
                // language changes. What two lines buys is that the FIRST
                // line is now complete on every row in the shot, so the row
                // identifies its post before it starts abbreviating.
                Text(
                  item.excerpt.isEmpty ? l10n.profileNoContent : item.excerpt,
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(
                    color: HyfaeColors.textDim,
                    fontSize: 12,
                  ),
                ),
                const SizedBox(height: 2),
                Text(
                  '#$tag',
                  // 10px monospace, i.e. under the app's own 11px floor: the
                  // one thing identifying which topic this rating belongs to
                  // was the smallest text on the card. Monospace stays (tag
                  // identity is read as a token, and it aligns across rows).
                  style: HyfaeText.caption.copyWith(
                    color: HyfaeColors.accent,
                    fontFamily: 'monospace',
                  ),
                ),
              ],
            ),
          ),
          // Both axes, as stored: quality stars plus the agreement
          // direction shown as an arrow — one row must carry what the
          // compass actually recorded, or the left/right axis reads as
          // ignored (it was being stored all along).
          _agreementIndicator(item.agreement),
          const SizedBox(width: 6),
          Text(
            '${score.toStringAsFixed(1)}/5',
            style: const TextStyle(color: HyfaeColors.textDim, fontSize: 11),
          ),
        ],
      ),
    );
  }

  /// Source-aware leading icon for a history row (implicit-endorsement
  /// spec Q5), delegated to the shared ratingSourceIcon so both history
  /// surfaces render the same mapping. Score here is the history row's
  /// 0-5 readout; the star thresholds mirror the shared helper's 0-1
  /// quality scale.
  Widget _sourceIcon(String source, double score) {
    return ratingSourceIcon(
      source: source,
      positive: HyfaeColors.accent,
      negative: HyfaeColors.red,
      quality: score / 5.0,
    );
  }

  /// Compact agreement readout: an arrow glyph plus the value's magnitude.
  ///
  /// THE HUE MOVES ONTO THE GLYPH AND OFF THE DIGIT. Both halves used to wear
  /// the status hue, which put the number itself in [HyfaeTokens.red] at a raw
  /// `fontSize: 10`: a figure the row exists to report, at the size the app's
  /// own floor forbids, in a hue that is redundant with the arrow standing
  /// beside it (the arrow's direction is the hue's job, and a glyph only owes
  /// 3:1). The digit is data, so it wears the content tier; the arrow keeps
  /// the red/accent; the neutral case is a dot rather than an arrow, i.e. it
  /// is the neutral state's ONLY encoding, which makes it meaningful graphics
  /// rather than punctuation — it no longer sits at the decoration tier
  /// either, where it measured below the 3:1 a state marker owes.
  Widget _agreementIndicator(double agreement) {
    if (agreement.abs() < 0.05) {
      return const Text(
        '·',
        style: TextStyle(color: HyfaeColors.textDim, fontSize: 11),
      );
    }
    final bool agree = agreement > 0;
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: <Widget>[
        Icon(
          agree ? Icons.east : Icons.west,
          size: 12,
          color: agree ? HyfaeColors.accent : HyfaeColors.red,
        ),
        // A gap, not a hair of kerning: with none, "→0.8" sets as a signed
        // number and the magnitude of a disagreement reads as its negation.
        const SizedBox(width: 3),
        Text(
          agreement.abs().toStringAsFixed(1),
          style: HyfaeText.caption.copyWith(color: HyfaeColors.textDim),
        ),
      ],
    );
  }
}

// ════════════════════════════════════════════════════════════════════════════
// Author posts (lvp-finishing ticket 04)
// ════════════════════════════════════════════════════════════════════════════

/// The viewed author's posts, rendered with the same post cards the
/// feeds use. Backed by authorPostsProvider (post.feed {authors}); when
/// the shelf-mentions track lands its post.shelf op, migrating is a
/// one-line swap inside that provider, not here.
class _AuthorPostsSection extends ConsumerStatefulWidget {
  const _AuthorPostsSection({required this.authorPubkey});

  /// The viewed profile's pubkey; null renders self's posts.
  final String? authorPubkey;

  @override
  ConsumerState<_AuthorPostsSection> createState() =>
      _AuthorPostsSectionState();
}

/// The Posts tab's own filter row (user batch: "Posts should have the
/// tag filter like Reputation tab + quick search + filters"): tag
/// chips derived from the loaded posts (tap = server-side re-query
/// through selectedProfileTagProvider, exactly the expertise cloud's
/// contract) and a quick-search field that narrows the LOADED list by
/// content substring — client-side, because the server-side fetch
/// shape has no search axis and re-querying per keystroke would fetch
/// the author's whole feed per letter.
class _AuthorPostsSectionState extends ConsumerState<_AuthorPostsSection> {
  final TextEditingController _searchController = TextEditingController();
  String _query = '';

  @override
  void dispose() {
    _searchController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String? selectedTag = ref.watch(
      selectedProfileTagProvider(widget.authorPubkey),
    );
    final FeedState posts = ref.watch(
      authorPostsProvider(
        (author: widget.authorPubkey, tag: selectedTag),
      ),
    );

    // The chip set: tags the loaded posts actually carry, most
    // frequent first, capped — a filter row, not a census.
    final Map<String, int> tagCounts = <String, int>{};
    for (final Post post in posts.posts) {
      for (final String tag in post.tags) {
        tagCounts[tag] = (tagCounts[tag] ?? 0) + 1;
      }
    }
    final List<String> chips = tagCounts.keys.toList()
      ..sort((String a, String b) => (tagCounts[b] ?? 0).compareTo(
            tagCounts[a] ?? 0,
          ));
    final List<String> visibleChips = chips.take(12).toList(growable: false);

    final String needle = _query.trim().toLowerCase();
    final List<Post> searched = needle.isEmpty
        ? posts.posts
        : posts.posts
            .where((Post post) => post.content.toLowerCase().contains(needle))
            .toList(growable: false);

    return Column(
      children: <Widget>[
        if (visibleChips.isNotEmpty)
          SizedBox(
            height: 40,
            child: ListView(
              scrollDirection: Axis.horizontal,
              padding: const EdgeInsets.symmetric(horizontal: 16),
              children: <Widget>[
                for (final String tag in visibleChips)
                  Padding(
                    padding: const EdgeInsets.only(right: 8),
                    child: FilterChip(
                      label: Text(tag),
                      selected: selectedTag == tag,
                      onSelected: (bool selectedTagNew) {
                        ref
                            .read(
                              selectedProfileTagProvider(
                                widget.authorPubkey,
                              ).notifier,
                            )
                            .select(selectedTagNew ? tag : null);
                      },
                    ),
                  ),
              ],
            ),
          ),
        TextField(
          controller: _searchController,
          onChanged: (String value) => setState(() => _query = value),
          decoration: InputDecoration(
            hintText: l10n.profilePostsSearchHint,
            prefixIcon: const Icon(Icons.search, size: 18),
            isDense: true,
            suffixIcon: _query.isEmpty
                ? null
                : IconButton(
                    icon: const Icon(Icons.close, size: 16),
                    onPressed: () {
                      _searchController.clear();
                      setState(() => _query = '');
                    },
                  ),
          ),
        ),
        _AuthorPostsList(
          authorPubkey: widget.authorPubkey,
          selectedTag: selectedTag,
          posts: posts,
          searched: searched,
        ),
      ],
    );
  }
}

class _AuthorPostsList extends ConsumerWidget {
  const _AuthorPostsList({
    required this.authorPubkey,
    required this.selectedTag,
    required this.posts,
    required this.searched,
  });

  final String? authorPubkey;
  final String? selectedTag;
  final FeedState posts;
  final List<Post> searched;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    // The expertise cloud's chip tap (sketch-gaps ticket 02): the tag
    // lives in selectedProfileTagProvider and rides the family key into
    // the fetch, so a tap re-queries with {authors, tag} and a clear
    // restores the unfiltered author feed.
    final String? selectedTag = ref.watch(
      selectedProfileTagProvider(authorPubkey),
    );
    final FeedState posts = ref.watch(
      authorPostsProvider((author: authorPubkey, tag: selectedTag)),
    );

    return Column(
      children: <Widget>[
        // The active filter, stated plainly above the narrowed list —
        // without it, a filtered list looks like the author having
        // written only posts about one topic.
        if (selectedTag != null)
          Padding(
            padding: const EdgeInsets.fromLTRB(0, 0, 0, 8),
            child: Row(
              children: <Widget>[
                const Icon(
                  Icons.filter_alt_outlined,
                  size: 13,
                  color: HyfaeColors.accent,
                ),
                const SizedBox(width: 6),
                Expanded(
                  child: Text(
                    l10n.profilePostsInTag(selectedTag),
                    style: const TextStyle(
                      color: HyfaeColors.textDim,
                      fontSize: 11,
                    ),
                  ),
                ),
                InkWell(
                  onTap: () {
                    ref
                        .read(selectedProfileTagProvider(authorPubkey).notifier)
                        .select(null);
                  },
                  borderRadius: BorderRadius.circular(10),
                  child: Padding(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 8,
                      vertical: 4,
                    ),
                    child: Text(
                      l10n.profileClearFilter,
                      style: const TextStyle(
                        color: HyfaeColors.accent,
                        fontSize: 11,
                      ),
                    ),
                  ),
                ),
              ],
            ),
          ),
        if (posts.loading)
          const Padding(
            padding: EdgeInsets.all(24.0),
            child: Center(
              child: CircularProgressIndicator(color: HyfaeColors.accent),
            ),
          )
        else if (posts.posts.isEmpty)
          Padding(
            padding: const EdgeInsets.all(24.0),
            child: Center(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: <Widget>[
                  Text(
                    selectedTag != null
                        ? l10n.profileNoPostsInTag(selectedTag)
                        : authorPubkey == null
                        ? l10n.profileNoPostsYet
                        : l10n.profileNoPostsFromNode,
                    style: const TextStyle(
                      color: HyfaeColors.textDim,
                      fontSize: 12,
                    ),
                  ),
                  // The explicit initial or trailing network retrieval is
                  // provided by _ShelfNetworkControls below, for both own and
                  // other authors and with any active tag filter preserved.
                ],
              ),
            ),
          )
        else
          // groupEditions (i18n ticket 06, seam 2's "every consumer"
          // clause): an author's profile shows one card per thought,
          // not one card per language — the same collapse the feed
          // applies, because the feed's editionRoot grouping key rides
          // every row regardless of which list rendered it. The
          // quick-search's filtered list is what renders: the child's
          // provider re-watch used to shadow the field and render the
          // unfiltered list, so the search box narrowed nothing (the
          // computed `searched` had zero readers).
          for (final post in groupEditions(searched))
            PostCard(
              post: post,
              onOpen: () => Navigator.of(context).push(
                MaterialPageRoute<void>(
                  builder: (_) => PostScreen(postId: post.id),
                ),
              ),
            ),
        _ShelfNetworkControls(
          authorPubkey: authorPubkey,
          selectedTag: selectedTag,
          posts: posts,
        ),
      ],
    );
  }
}

class _ShelfNetworkControls extends ConsumerWidget {
  const _ShelfNetworkControls({
    required this.authorPubkey,
    required this.selectedTag,
    required this.posts,
  });

  final String? authorPubkey;
  final String? selectedTag;
  final FeedState posts;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    if (posts.loading) return const SizedBox.shrink();
    final l10n = AppLocalizations.of(context);
    final identity = ref.watch(identityProvider).value;
    final signedInPubkey = identity?['pubkey'] as String?;
    final waiting = posts.shelf.phase == ShelfAskPhase.waiting;
    final canAct =
        signedInPubkey?.isNotEmpty == true && (!waiting || posts.shelf.hasMore);
    final message = switch (posts.shelf.phase) {
      ShelfAskPhase.waiting => l10n.networkAskingOlderPosts,
      // Only threads coalesce this way; a Shelf still exposes held pages while
      // its original request remains open.
      ShelfAskPhase.coalesced => null,
      ShelfAskPhase.arrived => l10n.networkShelfArrived,
      ShelfAskPhase.noResult => l10n.networkNoResultYet,
      ShelfAskPhase.failed => l10n.networkAskFailed,
      ShelfAskPhase.idle => null,
    };

    return Padding(
      padding: const EdgeInsets.only(top: 8),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          if (message != null)
            Padding(
              padding: const EdgeInsets.only(bottom: 4),
              child: Text(
                message,
                style: HyfaeText.bodySmall.copyWith(
                  color: HyfaeTokens.textSecondary,
                ),
              ),
            ),
          Align(
            alignment: Alignment.centerLeft,
            child: TextButton.icon(
              style: TextButton.styleFrom(minimumSize: const Size(48, 48)),
              onPressed: canAct
                  ? () => ref
                        .read(
                          authorPostsProvider((
                            author: authorPubkey,
                            tag: selectedTag,
                          )).notifier,
                        )
                        .loadMore(
                          signedInPubkey: signedInPubkey!,
                          confirm: () => confirmNetworkAsk(
                            context,
                            ref,
                            action: NetworkAskAction.shelf,
                          ),
                        )
                  : null,
              icon: const Icon(Icons.expand_more, size: 18),
              label: Text(
                posts.shelf.phase == ShelfAskPhase.failed ||
                        posts.shelf.phase == ShelfAskPhase.noResult
                    ? l10n.networkAskRetry
                    : l10n.networkLoadOlderPosts,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

// ════════════════════════════════════════════════════════════════════════════
// Boosts (feed-integrity ticket 06)
// ════════════════════════════════════════════════════════════════════════════

/// The viewed profile's boosts: the read back of the repost acts
/// (`post.boosts`), rendered with the same cards the posts section
/// uses. Null pubkey renders self's boosts (the backend resolves the
/// empty key), so the own profile needs no whoami round trip first.
/// The section renders nothing at all while empty-and-loaded — a
/// profile with no boosts shows no empty-state block; the posts above
/// are the page's substance.
class _BoostsSection extends ConsumerWidget {
  const _BoostsSection({required this.authorPubkey});

  final String? authorPubkey;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final BoostsState boosts = ref.watch(boostsProvider(authorPubkey));

    // Load failure: one honest sentence, not a stack trace. The act
    // list is a nice-to-have beside the posts section; a failed read
    // must not take the tab down with it.
    if (boosts.error != null) {
      return _BoostsShell(
        title: l10n.profileBoostsTitle,
        child: Text(
          l10n.profileBoostsLoadFailed,
          style: HyfaeText.bodySmall.copyWith(color: HyfaeTokens.textSecondary),
        ),
      );
    }
    if (boosts.loading && boosts.posts.isEmpty) {
      return _BoostsShell(
        title: l10n.profileBoostsTitle,
        child: const Center(
          child: SizedBox(
            width: 18,
            height: 18,
            child: CircularProgressIndicator(
              strokeWidth: 2,
              color: HyfaeColors.textDim,
            ),
          ),
        ),
      );
    }
    if (boosts.posts.isEmpty) return const SizedBox.shrink();

    return _BoostsShell(
      title: l10n.profileBoostsTitle,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          for (final post in boosts.posts)
            Padding(
              padding: const EdgeInsets.only(bottom: 8),
              child: PostCard(
                post: post,
                onOpen: () => Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    builder: (_) => PostScreen(postId: post.id),
                  ),
                ),
              ),
            ),
          if (boosts.hasMore)
            Align(
              alignment: Alignment.centerLeft,
              child: TextButton(
                onPressed: boosts.loadingMore
                    ? null
                    : () => ref.read(boostsProvider(authorPubkey).notifier).loadMore(),
                child: Text(
                  boosts.loadingMore
                      ? l10n.profileBoostsLoadingOlder
                      : l10n.networkLoadOlderPosts,
                  style: HyfaeText.bodySmall,
                ),
              ),
            ),
        ],
      ),
    );
  }
}

/// The section's shared chrome: the header row and the card fill every
/// state renders inside of, so the four states differ only in body.
class _BoostsShell extends StatelessWidget {
  const _BoostsShell({required this.title, required this.child});

  final String title;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(top: 24),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16),
            child: Text(
              title,
              style: HyfaeText.title,
            ),
          ),
          const SizedBox(height: 8),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16),
            child: child,
          ),
        ],
      ),
    );
  }
}

// ════════════════════════════════════════════════════════════════════════════
// Trust radar (trust-surfacing ticket 01)
// ════════════════════════════════════════════════════════════════════════════

/// A card drawing one [RadarChart] over a provider's rows. The card
/// disappears entirely while loading, on error, or when the rows yield
/// no axes: an absent radar reads as "no data yet", never as a
/// zero-trust polygon — the same absence-over-zero stance as the rest
/// of the trust UI. (The user's own instruction for the own-profile
/// variant: show it when the data exists, otherwise don't put it
/// there.)
class _TrustRadarCard<T> extends ConsumerWidget {
  const _TrustRadarCard({
    required this.watcher,
    required this.axisOf,
    required this.title,
    required this.subtitle,
    this.valueLegend,
    this.quietLegend,
  });

  /// How to read this card's provider instance from [WidgetRef] —
  /// typically `ref.watch(family(arg))` as a closure. Typed over the
  /// provider's row type so the same card serves both expertise rows
  /// and friend-trust rows.
  final AsyncValue<T> Function(WidgetRef ref) watcher;
  final List<RadarAxis> Function(T rows) axisOf;
  final String title;
  final String subtitle;

  /// Finished legend words for the radar's two polygons, passed through
  /// [RadarChart]; null wherever caller has no quiet series (the
  /// legend then draws nothing, and the radar expects none either).
  final String? valueLegend;
  final String? quietLegend;

  /// The most axes the polygon draws before it collides into an
  /// unreadable star. Not a data cap: the expertise cloud under this
  /// card lists every tag, and the drawn-count caption names the slice.
  static const int _radarMaxAxes = 5;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AsyncValue<T> state = watcher(ref);
    return state.when(
      // Absent, not zero: while loading or on error the radar is simply
      // not there — the sections around it carry the screen.
      loading: () => const SizedBox.shrink(),
      error: (Object _, StackTrace _) => const SizedBox.shrink(),
      data: (T rows) {
        final List<RadarAxis> axes = axisOf(rows);
        if (axes.isEmpty) return const SizedBox.shrink();
        // The radar is a shape over the top spokes, not the whole dataset:
        // a tag-heavy author's full axis set collides into an unreadable
        // star. The cloud below carries every tag, so the caption names the
        // slice instead of letting the polygon lie about coverage.
        final List<RadarAxis> drawn = axes.length <= _radarMaxAxes
            ? axes
            : axes.take(_radarMaxAxes).toList(growable: false);
        final AppLocalizations l10n = AppLocalizations.of(context);
        return Container(
          padding: const EdgeInsets.all(16),
          decoration: BoxDecoration(
            color: HyfaeColors.card,
            borderRadius: BorderRadius.circular(12),
            border: Border.all(color: HyfaeColors.border, width: 0.5),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Text(
                title,
                style: const TextStyle(
                  color: HyfaeColors.text,
                  fontSize: 14,
                  fontWeight: FontWeight.w600,
                ),
              ),
              const SizedBox(height: 4),
              Text(
                subtitle,
                style: const TextStyle(
                  color: HyfaeColors.textDim,
                  fontSize: 11,
                ),
              ),
              const SizedBox(height: 16),
              Center(
                child: RadarChart(
                  axes: drawn,
                  valueLegend: valueLegend,
                  quietLegend: quietLegend,
                ),
              ),
              if (drawn.length < axes.length) ...<Widget>[
                const SizedBox(height: 8),
                Text(
                  l10n.profileRadarTopTags(drawn.length, axes.length),
                  style: HyfaeText.caption.copyWith(color: HyfaeColors.textDim),
                ),
              ],
            ],
          ),
        );
      },
    );
  }
}

/// The author-actions sheet (block-and-report tickets 01/02, re-homed
/// from two body rows to the AppBar kebab when the page's verbs were
/// re-ordered): the rare, consequential person verbs. Mute asks for a
/// confirmation dialog first — reversible, but feed-changing: every
/// list this device reads stops carrying the author's posts and DMs
/// the moment it lands. Unmuting is immediate (nothing was deleted,
/// so there is nothing to restore — held notes simply reappear on the
/// next feed query). Report opens the person variant of the report
/// sheet, routed to moderation.flagPerson — the social, WoT-weighted
/// verdict, sitting one click deeper than the private boundary.
///
/// The shape is the post card's own: a sheet of ListTiles, so the
/// gesture is learned once. [parentContext] is the SCREEN's context,
/// kept for everything that must outlive the sheet — the sheet's own
/// context dies on pop, and the confirm dialog, the report sheet and
/// the snack-bars all come after the pop.
class _AuthorActionsSheet extends ConsumerWidget {
  const _AuthorActionsSheet({
    required this.authorPubkey,
    required this.parentContext,
  });

  final String authorPubkey;
  final BuildContext parentContext;

  static void show(BuildContext context, {required String authorPubkey}) {
    showModalBottomSheet<void>(
      context: context,
      builder: (_) => _AuthorActionsSheet(
        authorPubkey: authorPubkey,
        parentContext: context,
      ),
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final bool muted = ref
        .watch(mutesProvider)
        .maybeWhen(data: (m) => m.contains(authorPubkey), orElse: () => false);
    return SafeArea(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          ListTile(
            // The rule the body row carried, restated for a tile: one
            // red, worn by the glyph, the WORD in the text tier. The
            // muted state is the affirmative one (content comes back),
            // so its glyph keeps the accent.
            leading: Icon(
              muted ? Icons.visibility : Icons.visibility_off,
              color: muted ? HyfaeColors.accent : HyfaeColors.red,
            ),
            title: Text(
              muted ? l10n.profileUnmute : l10n.profileMute,
              style: HyfaeText.body,
            ),
            onTap: () {
              final MutesController controller = ref.read(
                mutesProvider.notifier,
              );
              Navigator.of(context).pop();
              if (muted) {
                // Unmute needs no dialog: it only makes content reappear.
                _apply(controller, false);
              } else {
                _confirm(controller);
              }
            },
          ),
          ListTile(
            leading: const Icon(
              Icons.flag_outlined,
              color: HyfaeColors.textMuted,
            ),
            title: Text(l10n.profileReportPerson, style: HyfaeText.body),
            onTap: () async {
              final engine = ref.read(engineProvider);
              Navigator.of(context).pop();
              // The nickname the intro addresses: the profile's display
              // name when this node holds it (the same profile.get read
              // the identity header renders from), falling back to the
              // short pubkey the header falls back to — a raw npub or
              // hex key in prose reads as noise.
              String nickname = npub.shortPubkey(authorPubkey);
              try {
                final profile = await ProfileService.get(
                  engine: engine,
                  pubkey: authorPubkey,
                );
                if ((profile.nickname ?? '').isNotEmpty) {
                  nickname = profile.nickname!;
                }
              } on Exception {
                // fall back to the short key above
              }
              if (!parentContext.mounted) return;
              ModerationSheet.show(
                parentContext,
                subjectPubkey: authorPubkey,
                authorNickname: nickname,
              );
            },
          ),
        ],
      ),
    );
  }

  Future<void> _confirm(MutesController controller) async {
    final AppLocalizations l10n = AppLocalizations.of(parentContext);
    final bool? ok = await showDialog<bool>(
      context: parentContext,
      builder: (BuildContext context) => AlertDialog(
        title: Text(l10n.profileMuteConfirmTitle),
        content: Text(l10n.profileMuteConfirmBody),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(false),
            child: Text(l10n.commonCancel),
          ),
          // The destructive verb keeps its red, but on the GLYPH rather than
          // on the word: this app's red measures in the 3.3-3.4 range on the
          // fills dialogs and snack bars use (theme_contrast_test.dart prints
          // it), which clears the 3:1 a graphic owes and not the 4.5 a word
          // does. `Colors.redAccent` passed only because it is a different,
          // brighter red that the palette does not own.
          TextButton.icon(
            onPressed: () => Navigator.of(context).pop(true),
            icon: const Icon(Icons.visibility_off, color: HyfaeColors.red),
            label: Text(
              l10n.profileMuteConfirmAction,
              style: const TextStyle(color: HyfaeColors.text),
            ),
          ),
        ],
      ),
    );
    if (ok != true || !parentContext.mounted) {
      return; // cancelled, or the screen went away mid-dialog
    }
    _apply(controller, true);
  }

  Future<void> _apply(MutesController controller, bool mute) async {
    final AppLocalizations l10n = AppLocalizations.of(parentContext);
    try {
      if (mute) {
        await controller.mute(authorPubkey);
      } else {
        await controller.unmute(authorPubkey);
      }
      if (parentContext.mounted) {
        ScaffoldMessenger.of(parentContext).showSnackBar(
          SnackBar(
            content: Text(
              mute ? l10n.profileMuted : l10n.profileUnmuted,
              style: const TextStyle(color: HyfaeColors.accent),
            ),
          ),
        );
      }
    } catch (e) {
      if (parentContext.mounted) {
        ScaffoldMessenger.of(parentContext).showSnackBar(
          // CopyableErrorText keeps the theme's own `contentTextStyle`
          // (textPrimary on [HyfaeTokens.surfaceHigh]). The former override
          // said the failure in red instead — and a failure message is the one
          // sentence on screen that must be readable, since it is the only
          // thing telling the user the mute did NOT happen. The words carry
          // the failure; the hue cannot carry it legibly on this fill.
          SnackBar(
            content: CopyableErrorText(l10n.profileMuteFailed(e.toString())),
          ),
        );
      }
    }
  }
}

/// The standing action row (moderation-standing ticket 06): the
/// tri-state role pair for one flagger — vouch / stop vouching, exclude
/// / stop excluding. Vouch is the published judgment
/// (moderation.setVouches, a signed kind:11005 edition); exclude is the
/// device-local switch (moderation.flaggerPolicy.set). Both read back
/// through [standingRolesProvider].
///
/// The copy says what each act does TO THE VIEWER — 'their flags will
/// always count for you', 'their labels count for nothing here' — and
/// never what it does to the target: vouching is not a gift, exclusion
/// is not a punishment, both are this reader's counting rule.
class _StandingActionsRow extends ConsumerStatefulWidget {
  const _StandingActionsRow({required this.authorPubkey});

  final String authorPubkey;

  @override
  ConsumerState<_StandingActionsRow> createState() =>
      _StandingActionsRowState();
}

class _StandingActionsRowState extends ConsumerState<_StandingActionsRow> {
  bool _busyVouch = false;
  bool _busyExclude = false;
  bool _busyBlock = false;

  /// The author's current person-block state, read from the blocked
  /// authors provider the feeds already watch — one read, no second
  /// store, and the row's undo label tracks it the way the vouch and
  /// exclude labels track theirs.
  bool get _blockedAuthor => ref.watch(
    blockedAuthorsProvider,
  ).contains(widget.authorPubkey);

  Future<void> _setVouch(bool vouched) async {
    if (_busyVouch) return;
    setState(() => _busyVouch = true);
    final ScaffoldMessengerState messenger = ScaffoldMessenger.of(context);
    final AppLocalizations l10n = AppLocalizations.of(context);
    try {
      await ref
          .read(standingRolesProvider.notifier)
          .setVouch(widget.authorPubkey, vouched);
    } catch (error) {
      if (!mounted) return;
      messenger.showSnackBar(
        SnackBar(
          content: CopyableErrorText(l10n.standingActionFailed('$error')),
        ),
      );
    } finally {
      if (mounted) setState(() => _busyVouch = false);
    }
  }

  Future<void> _setExclude(bool excluded) async {
    if (_busyExclude) return;
    setState(() => _busyExclude = true);
    final ScaffoldMessengerState messenger = ScaffoldMessenger.of(context);
    final AppLocalizations l10n = AppLocalizations.of(context);
    try {
      await ref
          .read(standingRolesProvider.notifier)
          .setExcluded(widget.authorPubkey, excluded);
    } catch (error) {
      if (!mounted) return;
      messenger.showSnackBar(
        SnackBar(
          content: CopyableErrorText(l10n.standingActionFailed('$error')),
        ),
      );
    } finally {
      if (mounted) setState(() => _busyExclude = false);
    }
  }

  /// The verdict half: opening the same person-scoped sheet the post
  /// options use keeps one flow for the destructive verdict — the
  /// confirm dialog inside it is the guard, and undo lives where the
  /// verdict lives (this row's label flips to unblock from the same
  /// provider the feeds watch).
  Future<void> _openBlockSheet(BuildContext context) async {
    final AppLocalizations l10n = AppLocalizations.of(context);
    if (_blockedAuthor) {
      if (_busyBlock) return;
      setState(() => _busyBlock = true);
      final ScaffoldMessengerState messenger = ScaffoldMessenger.of(context);
      try {
        await ref
            .read(blockedAuthorsProvider.notifier)
            .unblockAuthor(widget.authorPubkey);
      } catch (error) {
        if (!mounted) return;
        messenger.showSnackBar(
          SnackBar(
            content: CopyableErrorText(l10n.standingActionFailed('$error')),
          ),
        );
      } finally {
        if (mounted) setState(() => _busyBlock = false);
      }
      return;
    }
    await showVerdictScopeSheet(
      context,
      tier: VerdictTier.blocked,
      authorPubkey: widget.authorPubkey,
      authorLabel: npub.shortPubkey(widget.authorPubkey),
      postTags: const <String>[],
      // No post the verdict hangs off: a profile-surface block has no
      // placeholder card to render, so the callback is absent — the
      // verdict still lands (the sheet's own contract for null).
      postId: '',
    );
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final StandingRoles roles = ref.watch(standingRolesProvider);
    final FlaggerRole role = roles.roleOf(widget.authorPubkey);
    return SizedBox(
      width: double.infinity,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(16, 4, 16, 0),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Wrap(
              spacing: 8,
              runSpacing: 0,
              children: <Widget>[
                // The vouch half: offered to a standard or excluded
                // flagger; the affirmative state offers the retraction.
                TextButton.icon(
                  onPressed: _busyVouch
                      ? null
                      : () => _setVouch(role != FlaggerRole.vouched),
                  icon: Icon(
                    role == FlaggerRole.vouched
                        ? Icons.how_to_reg
                        : Icons.how_to_reg_outlined,
                    size: 16,
                    color: role == FlaggerRole.vouched
                        ? HyfaeColors.accent
                        : HyfaeColors.textDim,
                  ),
                  label: Text(
                    role == FlaggerRole.vouched
                        ? l10n.standingStopVouching
                        : l10n.standingVouchAction,
                  ),
                ),
                // The exclude half, the same shape: offered when not
                // already excluded, the retraction offered when it is.
                TextButton.icon(
                  onPressed: _busyExclude
                      ? null
                      : () => _setExclude(role != FlaggerRole.excluded),
                  icon: Icon(
                    role == FlaggerRole.excluded
                        ? Icons.visibility_off
                        : Icons.visibility_off_outlined,
                    size: 16,
                    color: role == FlaggerRole.excluded
                        ? HyfaeColors.amber
                        : HyfaeColors.textDim,
                  ),
                  label: Text(
                    role == FlaggerRole.excluded
                        ? l10n.standingStopExcluding
                        : l10n.standingExcludeAction,
                  ),
                ),
                // The verdict half (ADR 0052's layering: block is a
                // verdict about storage, never a role): routes through
                // the same person-scoped sheet the post options use,
                // confirm dialog included — one tap on a destructive
                // row stays one slip from a purge, on every surface.
                TextButton.icon(
                  onPressed: _busyBlock
                      ? null
                      : () => _openBlockSheet(context),
                  icon: const Icon(
                    Icons.block_outlined,
                    size: 16,
                    color: HyfaeColors.textDim,
                  ),
                  label: Text(
                    _blockedAuthor
                        ? l10n.standingUnblockAction
                        : l10n.standingBlockAction,
                  ),
                ),
              ],
            ),
            // The one sentence that names the consequence to the reader
            // — the rule THIS device will apply — not a judgment about
            // the person it is being set on.
            Text(
              role == FlaggerRole.vouched
                  ? l10n.standingVouchNote
                  : role == FlaggerRole.excluded
                  ? l10n.standingExcludeNote
                  : l10n.standingStandardNote,
              style: HyfaeText.bodySmall.copyWith(color: HyfaeColors.textDim),
            ),
          ],
        ),
      ),
    );
  }
}

/// The real-person badge (moderation-standing ticket 07+08): 'attested
/// by N of M people you trust', read from moderation.realPersonStanding.
/// Badge only — nothing gates on it. It renders only when the
/// denominator is positive AND the numerator is: a zero numerator is a
/// non-event ('nobody attested' describes almost every pubkey), and the
/// denominator alone would claim a verdict shape the tally never had.
class _RealPersonBadge extends ConsumerWidget {
  const _RealPersonBadge({required this.authorPubkey});

  final String authorPubkey;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AsyncValue<RealPersonStanding> standingAsync = ref.watch(
      realPersonStandingProvider(authorPubkey),
    );
    return standingAsync.maybeWhen(
      data: (RealPersonStanding standing) {
        if (standing.trustedCount <= 0 || standing.attestedCount <= 0) {
          return const SizedBox.shrink();
        }
        final AppLocalizations l10n = AppLocalizations.of(context);
        return SizedBox(
          width: double.infinity,
          child: Padding(
            padding: const EdgeInsets.fromLTRB(16, 4, 16, 0),
            child: Row(
              children: <Widget>[
                Icon(
                  Icons.verified_user_outlined,
                  size: 16,
                  color: HyfaeColors.accent,
                ),
                const SizedBox(width: 6),
                Expanded(
                  child: Text(
                    l10n.standingRealPersonBadge(
                      standing.attestedCount,
                      standing.trustedCount,
                    ),
                    style: HyfaeText.bodySmall.copyWith(
                      color: HyfaeColors.textDim,
                    ),
                  ),
                ),
              ],
            ),
          ),
        );
      },
      orElse: () => const SizedBox.shrink(),
    );
  }
}

/// The follow-list standing badge (moderation-standing ticket 06):
/// 'vouched' on a followed person this viewer publicly vouches for,
/// 'listening' on the followed rest. Pure display over the role state —
/// the list stores only the follow; the badge derives.
class _FollowStandingBadge extends StatelessWidget {
  const _FollowStandingBadge({required this.vouched});

  final bool vouched;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Text(
      vouched
          ? l10n.profileFollowBadgeVouched
          : l10n.settingsFollowListListening,
      style: HyfaeText.caption.copyWith(
        color: HyfaeColors.textMuted,
      ),
    );
  }
}

/// The trusted person-label surface (block-and-report ticket 02): what
/// people this viewer trusts say about this person — the same
/// trust-weighted surfacing rule the post card's badge row runs (a
/// stranger's report about a person never surfaces here). Rendered as
/// a wrap of small badges; empty means nothing to show and the section
/// renders nothing at all.
class _PersonFlagsSection extends ConsumerWidget {
  const _PersonFlagsSection({required this.authorPubkey});

  final String authorPubkey;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AsyncValue<PersonFlagsView> flagsAsync = ref.watch(
      personFlagsProvider(authorPubkey),
    );
    return flagsAsync.maybeWhen(
      data: (PersonFlagsView view) {
        if (view.trusted.isEmpty) {
          return const SizedBox.shrink();
        }
        final AppLocalizations l10n = AppLocalizations.of(context);
        // `width: double.infinity` is load-bearing, not a wrap for its own
        // sake: the profile body's Column declares no crossAxisAlignment, so
        // its default `center` makes every child shrink-wrap and float to the
        // middle. Sections that reach the page margins do it because they
        // stretch themselves; this one used to rely on its own padding, which
        // is INSIDE the shrunk box — so the heading and its badges, perfectly
        // aligned with each other, started ~70px to the right of every card
        // above and below them. A screen's left edge is one line, and a section
        // that misses it reads as content belonging to something else.
        return SizedBox(
          width: double.infinity,
          child: Padding(
            padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(
                  l10n.personFlagsTrustedHeading,
                  style: const TextStyle(
                    color: HyfaeColors.textDim,
                    fontSize: 12,
                    fontWeight: FontWeight.bold,
                  ),
                ),
                const SizedBox(height: 4),
                Wrap(
                  spacing: 6,
                  runSpacing: 4,
                  children: <Widget>[
                    for (final PersonLabelView label in view.trusted)
                      _personFlagBadge(label),
                  ],
                ),
              ],
            ),
          ),
        );
      },
      orElse: () => const SizedBox.shrink(),
    );
  }

  /// One trusted person's label.
  ///
  /// The `color` below used to do three jobs at once: the fill tint, the
  /// border, and the WORD. The third is the one that broke. A neutral label
  /// (neither a warning nor an appreciation) fell through to
  /// [HyfaeColors.textMuted], so a word in the decoration tier was printed on
  /// a 12% tint of the same decoration color over a card — a composite, not a
  /// token, which is the pair the compass pass wrote a rule about:
  /// **measure the pair against the composite the user sees**. The arithmetic
  /// is printed by `theme_contrast_test.dart`: 1.94:1, i.e. the sentence "here
  /// is what people you trust say about this person" rendered its actual
  /// content below every threshold in the app.
  ///
  /// Now: the hue stays on the graphics (the tint, the border) and the word
  /// wears the primary tier, which clears 9:1 on all three composites. And
  /// `Colors.orangeAccent` is [HyfaeColors.amber] — the palette's own warning
  /// hue, so a warning is the same amber everywhere else in the app.
  Widget _personFlagBadge(PersonLabelView label) {
    final Color color = label.isWarning
        ? HyfaeColors.amber
        : label.isPositive
        ? HyfaeColors.accent
        : HyfaeColors.borderActive;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: color.withValues(alpha: 0.4)),
      ),
      child: Text(
        label.value,
        style: const TextStyle(color: HyfaeColors.text, fontSize: 11),
      ),
    );
  }
}

// ════════════════════════════════════════════════════════════════════════════
// Viewer-relative expertise (ui-rework ticket 11, Q7)
// ════════════════════════════════════════════════════════════════════════════

/// The expertise section of another user's profile (ui-rework ticket
/// 11, reshaped per the sketch in sketch-gaps ticket 02): a tag cloud
/// of the viewer's own per-tag ratings — the top tags rendered large
/// (more expertise = bigger), the rest as a smaller pile. Tapping a chip
/// filters the profile's posts list to that tag. Viewer-relative by
/// construction — the header says so in plain words, and no global
/// reputation score is rendered anywhere (the ui-ux principle).
class _ExpertiseSection extends ConsumerWidget {
  const _ExpertiseSection({required this.authorPubkey, this.onTagSelected});

  final String authorPubkey;

  /// Jump to the Posts tab after a chip selects a tag: the narrowed
  /// list lives there, and a filter written from another tab reads as
  /// a dead tap if the user is left staring at the cloud.
  final VoidCallback? onTagSelected;

  /// How many tags render in the large top row before the rest fall
  /// into the "rest of tags" pile. The cloud is a ranking of the
  /// viewer's own rating volume (expertiseProvider sorts count desc),
  /// so a fixed top slice keeps the chart readable for tag-heavy
  /// authors without hiding the tail.
  static const int _topTags = 5;

  /// The size ramp of the top row, one entry per rank: steps down the app's
  /// own type scale (HyfaeText is 11/12/13/14/16/22) rather than the
  /// arithmetic ladder it used to compute, which landed on 16.5/15/13.5 —
  /// three sizes that exist nowhere else in the app.
  static const List<double> _rankSizes = <double>[16, 14, 14, 13, 12];

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AsyncValue<List<ExpertiseView>> expertise = ref.watch(
      expertiseProvider(authorPubkey),
    );
    final AppLocalizations l10n = AppLocalizations.of(context);
    return expertise.when(
      loading: () => const Center(
        child: Padding(
          padding: EdgeInsets.all(24),
          child: CircularProgressIndicator(color: HyfaeColors.accent),
        ),
      ),
      error: (Object e, StackTrace _) => Container(
        padding: const EdgeInsets.all(24),
        decoration: BoxDecoration(
          color: HyfaeColors.card,
          borderRadius: BorderRadius.circular(12),
          border: Border.all(color: HyfaeColors.border, width: 0.5),
        ),
        child: Text(
          l10n.profileRatingsLoadFailed(e.toString()),
          style: const TextStyle(color: HyfaeColors.textDim, fontSize: 12),
        ),
      ),
      data: (List<ExpertiseView> rows) {
        if (rows.isEmpty) {
          return Container(
            padding: const EdgeInsets.all(24),
            decoration: BoxDecoration(
              color: HyfaeColors.card,
              borderRadius: BorderRadius.circular(12),
              border: Border.all(color: HyfaeColors.border, width: 0.5),
            ),
            child: Column(
              children: <Widget>[
                const Icon(
                  Icons.shield_outlined,
                  size: 40,
                  color: HyfaeColors.textMuted,
                ),
                const SizedBox(height: 12),
                Text(
                  l10n.profileNotRatedYet,
                  style: const TextStyle(
                    color: HyfaeColors.text,
                    fontSize: 14,
                    fontWeight: FontWeight.w600,
                  ),
                ),
                const SizedBox(height: 8),
                Text(
                  l10n.profileNotRatedYetHint,
                  textAlign: TextAlign.center,
                  style: const TextStyle(
                    color: HyfaeColors.textDim,
                    fontSize: 11,
                  ),
                ),
              ],
            ),
          );
        }

        final String? selectedTag = ref.watch(
          selectedProfileTagProvider(authorPubkey),
        );
        final List<ExpertiseView> top = rows.take(_topTags).toList();
        final List<ExpertiseView> rest = rows.skip(_topTags).toList();

        Widget chip(ExpertiseView row, {required bool large}) {
          final bool selected = row.tag == selectedTag;
          return InkWell(
            onTap: () {
              // Tap-to-toggle: tapping the active tag clears the filter
              // again, so the way back out is the same gesture as the
              // way in.
              ref
                  .read(selectedProfileTagProvider(authorPubkey).notifier)
                  .select(selected ? null : row.tag);
              // The narrowed list lives on the Posts tab — take the
              // user there (the clear path stays put: the banner on the
              // Posts tab owns that gesture, and tapping the active
              // chip to clear from here is fine to leave on this tab).
              if (!selected && onTagSelected != null) {
                onTagSelected!();
              }
            },
            borderRadius: BorderRadius.circular(large ? 14 : 10),
            child: Container(
              padding: EdgeInsets.symmetric(
                horizontal: large ? 14 : 10,
                vertical: large ? 8 : 5,
              ),
              decoration: BoxDecoration(
                color: selected ? HyfaeColors.accent : HyfaeColors.card,
                borderRadius: BorderRadius.circular(large ? 14 : 10),
                border: Border.all(
                  color: selected ? HyfaeColors.accent : HyfaeColors.border,
                  width: 0.5,
                ),
              ),
              child: Row(
                // The ranking used to be SIZE ALONE: 18px down to 12 by rank,
                // with the count it ranks by parked in a semanticsLabel one
                // long-press away. A reader who cannot compare 15.0px with
                // 13.5px — which is most readers, since that difference is
                // about the height of a lowercase letter — got a cloud that
                // looks ranked and says nothing, while the number that IS the
                // rank was on the device and not on the screen.
                //
                // So the large chips state it. The size ramp stays (it is the
                // cloud's shape, and emphasis is a legitimate second signal),
                // but it is no longer the only one, and the tail pile keeps
                // nothing added: those chips are flat by design, and printing
                // a number that encodes no ranking there would be ornament.
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.baseline,
                textBaseline: TextBaseline.alphabetic,
                children: <Widget>[
                  Text(
                    '#${row.tag}',
                    // The viewer's own mean quality and count — the numbers
                    // the old text rows carried. The count is now on the large
                    // chips as well as here; the mean quality stays one
                    // long-press away, still labeled as the viewer's view.
                    semanticsLabel: l10n.profileTagChipSemantics(
                      row.tag,
                      (row.avgQuality * 5).toStringAsFixed(1),
                      row.count,
                    ),
                    style: TextStyle(
                      // More expertise = bigger: the top tags scale up with
                      // their rank within the top slice (the count-desc sort
                      // is the rank), the pile stays small and flat.
                      //
                      // The ramp walks the app's own type scale
                      // (16/14/14/13/12) instead of the old
                      // `18.0 - rank * 1.5`, which produced 16.5/15/13.5 —
                      // sizes no token defines, in a widget whose ranking is
                      // now carried by a number anyway, so the only thing the
                      // off-scale values were achieving was being off-scale.
                      fontSize: large
                          ? _rankSizes[top.indexOf(row) % _rankSizes.length]
                          : 11.0,
                      fontWeight: large ? FontWeight.w600 : FontWeight.w400,
                      // `Colors.white` on the SELECTED chip — an accent fill —
                      // is the third instance of that pairing in this screen
                      // and the reason it is now measured in the contrast test
                      // rather than assumed.
                      color: selected ? HyfaeColors.bg : HyfaeColors.text,
                    ),
                  ),
                  if (large) ...<Widget>[
                    const SizedBox(width: 6),
                    Text(
                      l10n.profileTagChipCount(row.count),
                      style: HyfaeText.caption.copyWith(
                        color: selected ? HyfaeColors.bg : HyfaeColors.textDim,
                        height: 1.2,
                      ),
                    ),
                  ],
                ],
              ),
            ),
          );
        }

        return Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            // The cloud: top tags at rank-scaled sizes.
            Wrap(
              spacing: 8,
              runSpacing: 8,
              children: <Widget>[
                for (final ExpertiseView row in top) chip(row, large: true),
              ],
            ),
            if (rest.isNotEmpty) ...<Widget>[
              const SizedBox(height: 12),
              // 10px -> the label token: a heading, at the size the app's own
              // floor forbids, above the tags it is the only thing naming.
              Text(
                l10n.profileRestOfTags,
                style: HyfaeText.label.copyWith(
                  color: HyfaeColors.textDim,
                  fontWeight: FontWeight.w600,
                  letterSpacing: 0.5,
                ),
              ),
              const SizedBox(height: 6),
              Wrap(
                spacing: 6,
                runSpacing: 6,
                children: <Widget>[
                  for (final ExpertiseView row in rest) chip(row, large: false),
                ],
              ),
            ],
          ],
        );
      },
    );
  }
}

/// The own-profile entry to the network map (network-map-v2 ticket
/// 02): where the old graph used to live, a compact tile that names
/// the surface and counts the known people. Only on the own profile —
/// the graph read is self-perspective only.
class _NetworkMapTile extends StatelessWidget {
  const _NetworkMapTile({required this.peopleCount, required this.onTap});

  final int peopleCount;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return InkWell(
      onTap: onTap,
      borderRadius: BorderRadius.circular(10),
      child: Container(
        padding: const EdgeInsets.all(14),
        decoration: BoxDecoration(
          color: HyfaeColors.card,
          borderRadius: BorderRadius.circular(10),
          border: Border.all(color: HyfaeColors.border, width: 0.5),
        ),
        child: Row(
          children: <Widget>[
            const Icon(Icons.hub_outlined, color: HyfaeColors.accent, size: 22),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(
                    l10n.profileNetworkMapEntry,
                    style: const TextStyle(
                      color: HyfaeColors.text,
                      fontSize: 13,
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                  const SizedBox(height: 2),
                  Text(
                    l10n.networkMapPeopleCount(peopleCount),
                    style: const TextStyle(
                      color: HyfaeColors.textDim,
                      fontSize: 11,
                    ),
                  ),
                ],
              ),
            ),
            const Icon(
              Icons.chevron_right,
              color: HyfaeColors.textMuted,
              size: 20,
            ),
          ],
        ),
      ),
    );
  }
}

/// The viewed peer's media participation, one line (fix-continuation's
/// Display section: participation shows on the profile, not only
/// diagnostics). The line is the same wire shape the diagnostics
/// section renders — classification word, exchange ratio, byte
/// volumes — so the two surfaces cannot disagree about the same peer.
/// Absent when the ledger holds no exchange with this pubkey: an
/// empty row would be a fabricated reading, and the section header
/// would promise a fact the ledger cannot answer.
class _PeerParticipationLine extends ConsumerWidget {
  const _PeerParticipationLine({required this.authorPubkey});

  final String authorPubkey;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final ParticipationPeer? peer = ref.watch(
      peerParticipationProvider(authorPubkey),
    );
    if (peer == null) {
      return const SizedBox.shrink();
    }
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String classification = switch (peer.classification) {
      'seed' => l10n.diagnosticsNetworkClassificationSeed,
      'leech' => l10n.diagnosticsNetworkClassificationLeech,
      'balanced' => l10n.diagnosticsNetworkClassificationBalanced,
      _ => '',
    };
    final ParticipationWindow week = peer.week;
    return Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: 16.0,
        vertical: 8.0,
      ),
      child: Container(
        padding: const EdgeInsets.all(12),
        decoration: BoxDecoration(
          color: HyfaeColors.card,
          borderRadius: BorderRadius.circular(10),
          border: Border.all(color: HyfaeColors.border, width: 0.5),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(
              l10n.diagnosticsNetworkParticipation,
              style: const TextStyle(
                color: HyfaeColors.textDim,
                fontSize: 13,
                fontWeight: FontWeight.w600,
                letterSpacing: 0.5,
              ),
            ),
            const SizedBox(height: 4),
            Text(
              l10n.diagnosticsNetworkParticipationPeer(
                npub.shortPubkey(peer.pubkey),
                week.out.items,
                _byteWord(week.out.bytes),
                week.inbound.items,
                _byteWord(week.inbound.bytes),
                week.servedRatio < 0
                    ? '-'
                    : '${(week.exchangeRatio * 100).round()}%',
                // The template's trailing ", {classification}" leaves a
                // dangling comma when the blended verdict is empty (the
                // little-evidence default); the suffix carries its own
                // separator so an empty verdict renders no punctuation.
                classification.isEmpty ? '' : ' · $classification',
              ),
              style: const TextStyle(
                color: HyfaeColors.text,
                fontSize: 12,
              ),
            ),
          ],
        ),
      ),
    );
  }

  String _byteWord(int bytes) {
    if (bytes <= 0) {
      return '0 B';
    }
    if (bytes < 1024) {
      return '$bytes B';
    }
    if (bytes < 1024 * 1024) {
      return '${(bytes / 1024).round()} KiB';
    }
    return '${(bytes / (1024 * 1024)).round()} MiB';
  }
}


/// The pubkey's QR: the share surface for two devices in one room. The
/// full npub rides in the dialog (selectable, copyable) so the scan and
/// the read stay the same fact.
class _NpubQrDialog extends StatelessWidget {
  const _NpubQrDialog({required this.npub});

  final String npub;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return AlertDialog(
      title: Text(l10n.profileNpubQrTitle),
      content: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            // The QR size: FittedBox, not LayoutBuilder. The AlertDialog
            // sizes its content by INTRINSIC dimensions, and Flutter's
            // LayoutBuilder forbids intrinsic callbacks — in debug it
            // asserts, in release the assertion is stripped and the
            // speculative layout mutates the live tree, leaving the
            // dialog's boxes never-sized: the freeze, the invisible QR,
            // and the dead copy button were one layout bug. FittedBox
            // renders a fixed 280px module matrix and scales it into
            // whatever the dialog's width turns out to be, so phones
            // keep their fit without speculative layout.
            FittedBox(
              fit: BoxFit.contain,
              child: Container(
                padding: const EdgeInsets.all(HyfaeTokens.space3),
                color: Colors.white,
                child: QrImageSafe(data: npub, size: 280),
              ),
            ),
            const SizedBox(height: HyfaeTokens.space2),
            SelectableText(
              npub,
              style: const TextStyle(
                color: HyfaeColors.textDim,
                fontSize: 11,
                fontFamily: 'monospace',
              ),
            ),
          ],
        ),
      ),
      actions: <Widget>[
        TextButton(
          onPressed: () async {
            // The boolean answer: the browser clipboard is unavailable in
            // insecure contexts and the failure is silent otherwise — the
            // fallback path covers a LAN-served WASM build, and the
            // snackbar reports the truth instead of the wish.
            final bool copied = await copyText(npub);
            if (!context.mounted) return;
            ScaffoldMessenger.of(context).showSnackBar(
              SnackBar(
                content: Text(
                  copied
                      ? l10n.profileKeyCopied
                      : l10n.commonCopyFailed,
                ),
                duration: const Duration(seconds: 2),
              ),
            );
          },
          child: Text(l10n.commonCopy),
        ),
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(l10n.commonCancel),
        ),
      ],
    );
  }
}
