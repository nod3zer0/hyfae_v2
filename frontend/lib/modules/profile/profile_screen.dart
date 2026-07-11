import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/avatar_widget.dart';
import '../../shared/widgets/error_handler.dart';
import '../../shared/widgets/reputation_radar_chart.dart';
import '../settings/settings_screen.dart';
import '../wot_history/wot_history_screen.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/identity/identity_provider.dart';
import '../../shared/engine_provider.dart';
import '../friendship/friendship_provider.dart';
import 'network_provider.dart';
import 'widgets/network_visualization_widget.dart';

class ProfileScreen extends ConsumerWidget {
  const ProfileScreen({super.key, this.authorPubkey});

  /// If set, show this author's profile instead of the local user's.
  final String? authorPubkey;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AsyncValue<NetworkGraphData> graphAsync = ref.watch(networkGraphProvider);
    final identityState = ref.watch(identityProvider);
    final bool viewingOther = authorPubkey != null;

    return DefaultTabController(
      length: 3,
      child: Scaffold(
        appBar: AppBar(
          title: const Text('profile'),
          actions: <Widget>[
            IconButton(
              icon: const Icon(Icons.settings_outlined),
              onPressed: () {
                Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    builder: (_) => const SettingsScreen(),
                  ),
                );
              },
            ),
          ],
          // Tab bar pinned to the AppBar bottom.
          bottom: const TabBar(
            tabs: <Tab>[
              Tab(text: 'Posts'),
              Tab(text: 'Corrections'),
              Tab(text: 'Reputation'),
            ],
            labelColor: HyfaeColors.accent,
            unselectedLabelColor: HyfaeColors.textMuted,
            indicatorColor: HyfaeColors.accent,
            indicatorWeight: 1.5,
            labelStyle: TextStyle(fontSize: 12, fontWeight: FontWeight.w500),
            unselectedLabelStyle: TextStyle(fontSize: 12),
          ),
        ),
        body: graphAsync.when(
          loading: () => const Center(
            child: CircularProgressIndicator(color: HyfaeColors.accent),
          ),
          error: (error, stack) => Center(
            child: Text(
              'Failed to load network: $error',
              style: const TextStyle(color: HyfaeColors.red),
            ),
          ),
          data: (NetworkGraphData data) {
            final List<NetworkNode> follows =
                data.nodes.where((n) => n.kind == 'follow').toList();

            return TabBarView(
              children: <Widget>[
                // ── Tab 1: Posts ───────────────────────────────────────
                _PostsTab(
                  data: data,
                  follows: follows,
                  identityState: identityState,
                  authorPubkey: authorPubkey,
                  viewingOther: viewingOther,
                  ref: ref,
                ),

                // ── Tab 2: Corrections ────────────────────────────────
                const _CorrectionsTab(),

                // ── Tab 3: Reputation ─────────────────────────────────
                _ReputationTab(
                  authorPubkey: authorPubkey,
                  viewingOther: viewingOther,
                  ref: ref,
                ),
              ],
            );
          },
        ),
        floatingActionButton: viewingOther
            ? null
            : FloatingActionButton.extended(
                heroTag: 'profile_fab',
                onPressed: () => _showFollowModal(context, ref, identityState),
                backgroundColor: HyfaeColors.accent,
                foregroundColor: Colors.white,
                icon: const Icon(Icons.person_add),
                label: const Text('Follow', style: TextStyle(fontWeight: FontWeight.bold)),
              ),
      ),
    );
  }

  void _showFollowModal(
    BuildContext context,
    WidgetRef ref,
    AsyncValue<Map<String, dynamic>?> identityState,
  ) {
    final TextEditingController npubController = TextEditingController();

    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (BuildContext ctx) {
        return Padding(
          padding: EdgeInsets.only(bottom: MediaQuery.of(ctx).viewInsets.bottom),
          child: Container(
            decoration: BoxDecoration(
              color: HyfaeColors.bg,
              borderRadius: const BorderRadius.vertical(top: Radius.circular(24)),
              border: Border.all(color: HyfaeColors.border, width: 0.5),
            ),
            padding: const EdgeInsets.symmetric(horizontal: 24, vertical: 32),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                const Text(
                  'Extend the Network',
                  style: TextStyle(
                      color: HyfaeColors.text,
                      fontSize: 22,
                      fontWeight: FontWeight.bold),
                  textAlign: TextAlign.center,
                ),
                const SizedBox(height: 8),
                const Text(
                  'Connect with another node to grow your local Web of Trust. You need their public identifier (npub).',
                  style: TextStyle(color: HyfaeColors.textMuted, fontSize: 13),
                  textAlign: TextAlign.center,
                ),
                const SizedBox(height: 24),
                TextField(
                  controller: npubController,
                  style: const TextStyle(color: HyfaeColors.text),
                  decoration: InputDecoration(
                    labelText: 'Target Node Identifier (npub)',
                    labelStyle: const TextStyle(color: HyfaeColors.textDim),
                    prefixIcon: const Icon(Icons.qr_code_scanner,
                        color: HyfaeColors.accentDim),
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
                        const SnackBar(
                            content: Text('No Local Identity found')),
                      );
                      return;
                    }

                    final engine = ref.read(engineProvider);
                    final req = EngineRequest(
                      module: 'network',
                      operation: 'follow',
                      requestId: DateTime.now().millisecondsSinceEpoch,
                      type: EngineOperationType.command,
                      payload: {
                        'npub': targetNpub,
                        'activePriv': identity['nostrPriv'],
                      },
                    );

                    try {
                      await engine.send(req);
                      final response = await engine.events.firstWhere(
                        (e) => e.requestId == req.requestId &&
                            (e.type == 'result' || e.type == 'error' || e.type == 'ack'),
                      ).timeout(const Duration(seconds: 5));

                      if (!context.mounted) return;

                      if (response.type == 'error') {
                        final msg = response.payload['message'] as String? ?? 'Unknown error';
                        ScaffoldMessenger.of(context).showSnackBar(
                          SnackBar(content: Text('Follow failed: $msg',
                            style: const TextStyle(color: HyfaeColors.red))),
                        );
                        return;
                      }

                      Navigator.pop(ctx);
                      ScaffoldMessenger.of(context).showSnackBar(
                        const SnackBar(
                            content: Text(
                          'Followed. Contact list broadcast queued.',
                          style: TextStyle(color: HyfaeColors.accent),
                        )),
                      );
                      ref.invalidate(networkGraphProvider);
                    } on TimeoutException {
                      if (context.mounted) {
                        ScaffoldMessenger.of(context).showSnackBar(
                          const SnackBar(content: Text('Follow timed out — check backend logs',
                            style: TextStyle(color: HyfaeColors.red))),
                        );
                      }
                    } catch (e) {
                      if (context.mounted) {
                        ErrorHandler.showError(
                          context,
                          'Failed to extend network',
                          e,
                        );
                      }
                    }
                  },
                  style: ElevatedButton.styleFrom(
                    backgroundColor: HyfaeColors.accent,
                    foregroundColor: Colors.white,
                    padding: const EdgeInsets.symmetric(vertical: 16),
                    shape: RoundedRectangleBorder(
                        borderRadius: BorderRadius.circular(12)),
                  ),
                  child: const Text('Follow',
                      style:
                          TextStyle(fontSize: 16, fontWeight: FontWeight.bold)),
                ),
              ],
            ),
          ),
        );
      },
    );
  }
}

// ════════════════════════════════════════════════════════════════════════════
// Tab 1 – Posts (existing profile content)
// ════════════════════════════════════════════════════════════════════════════

class _PostsTab extends ConsumerWidget {
  const _PostsTab({
    required this.data,
    required this.follows,
    required this.identityState,
    this.authorPubkey,
    this.viewingOther = false,
    required this.ref,
  });

  final NetworkGraphData data;
  final List<NetworkNode> follows;
  final AsyncValue<Map<String, dynamic>?> identityState;
  final String? authorPubkey;
  final bool viewingOther;
  final WidgetRef ref;

  @override
  Widget build(BuildContext context, WidgetRef watchRef) {
    return SingleChildScrollView(
      child: Column(
        children: <Widget>[
          // User Header
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 24.0),
            child: Column(
              children: [
                Container(
                  width: 72,
                  height: 72,
                  decoration: BoxDecoration(
                    shape: BoxShape.circle,
                    color: HyfaeColors.spore,
                    border: Border.all(color: HyfaeColors.accent, width: 2),
                  ),
                  child: const Icon(Icons.person, size: 36, color: HyfaeColors.accent),
                ),
                const SizedBox(height: 12),
                Text(
                  viewingOther ? (authorPubkey!.substring(0, 8)) : 'you',
                  style: const TextStyle(
                      color: HyfaeColors.text,
                      fontSize: 18,
                      fontWeight: FontWeight.w600),
                ),
                const SizedBox(height: 4),
                Text(
                  viewingOther ? 'external node' : 'local node',
                  style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 13),
                ),
              ],
            ),
          ),

          // Pubkey card
          identityState.when(
            data: (identity) {
              final npub = identity?['nostrNpub'] as String? ?? '';
              if (npub.isEmpty) return const SizedBox.shrink();
              final short =
                  '${npub.substring(0, 10)}...${npub.substring(npub.length - 6)}';
              return Padding(
                padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
                child: InkWell(
                  onTap: () {
                    Clipboard.setData(ClipboardData(text: npub));
                    ScaffoldMessenger.of(context).showSnackBar(
                      const SnackBar(
                        content: Text('Public key copied to clipboard'),
                        duration: Duration(seconds: 2),
                      ),
                    );
                  },
                  borderRadius: BorderRadius.circular(8),
                  child: Container(
                    padding: const EdgeInsets.symmetric(
                        horizontal: 12, vertical: 8),
                    decoration: BoxDecoration(
                      color: HyfaeColors.card,
                      borderRadius: BorderRadius.circular(8),
                      border: Border.all(color: HyfaeColors.border, width: 0.5),
                    ),
                    child: Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        const Icon(Icons.key_outlined,
                            size: 14, color: HyfaeColors.textMuted),
                        const SizedBox(width: 6),
                        Text(
                          short,
                          style: const TextStyle(
                            color: HyfaeColors.textDim,
                            fontSize: 12,
                            fontFamily: 'monospace',
                          ),
                        ),
                        const SizedBox(width: 6),
                        const Icon(Icons.copy_outlined,
                            size: 12, color: HyfaeColors.accent),
                      ],
                    ),
                  ),
                ),
              );
            },
            loading: () => const SizedBox.shrink(),
            error: (_, __) => const SizedBox.shrink(),
          ),

          // Network Visualization (only for local user)
          if (!viewingOther) ...[
            const Padding(
              padding: EdgeInsets.symmetric(horizontal: 16.0, vertical: 8.0),
              child: Align(
                alignment: Alignment.centerLeft,
                child: Text(
                  'Network Map',
                  style: TextStyle(
                    color: HyfaeColors.textDim,
                    fontSize: 13,
                    fontWeight: FontWeight.w600,
                    letterSpacing: 0.5,
                  ),
                ),
              ),
            ),
            Container(
              height: 320,
              width: double.infinity,
              margin: const EdgeInsets.symmetric(horizontal: 16),
              clipBehavior: Clip.antiAlias,
              decoration: BoxDecoration(
                borderRadius: BorderRadius.circular(12),
                border: Border.all(color: HyfaeColors.border, width: 0.5),
              ),
              child: NetworkVisualizationWidget(
                initialNodes: data.nodes,
                initialEdges: data.edges,
              ),
            ),

            const SizedBox(height: 24),

            // Friends list
            const Padding(
              padding: EdgeInsets.symmetric(horizontal: 16.0, vertical: 8.0),
              child: Align(
                alignment: Alignment.centerLeft,
                child: Text(
                  'Follows',
                  style: TextStyle(
                    color: HyfaeColors.textDim,
                    fontSize: 13,
                    fontWeight: FontWeight.w600,
                    letterSpacing: 0.5,
                  ),
                ),
              ),
            ),
          ],

          // Pending friend requests (only for local user)
          if (!viewingOther)
            _PendingFriendRequests(identityState: identityState),

          // Follows list (only for local user)
          if (!viewingOther) ...[
            if (follows.isEmpty)
              const Padding(
                padding: EdgeInsets.all(32.0),
                child: Center(
                  child: Text(
                    'No direct connections yet.',
                    style: TextStyle(color: HyfaeColors.textMuted),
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
                  final follow = follows[index];
                  final String initial =
                      follow.label.substring(0, 1).toUpperCase();
                  final bool trusted = follow.trusted;

                  return InkWell(
                    onTap: () {
                      Navigator.of(context).push(
                        MaterialPageRoute<void>(
                          builder: (_) => ProfileScreen(authorPubkey: follow.id),
                        ),
                      );
                    },
                    child: Container(
                      margin: const EdgeInsets.only(bottom: 8),
                      padding: const EdgeInsets.all(12),
                      decoration: BoxDecoration(
                        color: HyfaeColors.card,
                        borderRadius: BorderRadius.circular(10),
                        border: Border.all(color: HyfaeColors.border, width: 0.5),
                      ),
                      child: Row(
                        children: <Widget>[
                          AvatarWidget(radius: 20, initials: initial),
                        const SizedBox(width: 12),
                        Expanded(
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: <Widget>[
                              Text(
                                follow.label,
                                style: const TextStyle(
                                  color: HyfaeColors.text,
                                  fontSize: 14,
                                  fontWeight: FontWeight.w500,
                                ),
                              ),
                              const SizedBox(height: 3),
                              Text(
                                follow.sub,
                                style: const TextStyle(
                                  color: HyfaeColors.textMuted,
                                  fontSize: 11,
                                ),
                              ),
                            ],
                          ),
                        ),
                        Container(
                          padding: const EdgeInsets.symmetric(
                              horizontal: 6, vertical: 2),
                          decoration: BoxDecoration(
                            color: trusted
                                ? HyfaeColors.accentGlow
                                : HyfaeColors.spore,
                            borderRadius: BorderRadius.circular(4),
                            border: Border.all(
                              color: trusted
                                  ? HyfaeColors.accentDim
                                  : HyfaeColors.border,
                              width: 0.5,
                            ),
                          ),
                          child: Text(
                            trusted ? 'trusted' : 'verifying',
                            style: TextStyle(
                              color: trusted
                                  ? HyfaeColors.accent
                                  : HyfaeColors.textDim,
                              fontSize: 9,
                              fontWeight: FontWeight.w500,
                            ),
                          ),
                        ),
                        const SizedBox(width: 4),
                        IconButton(
                          icon: const Icon(Icons.link_off,
                              color: Colors.redAccent, size: 18),
                          tooltip: 'Unfollow',
                          visualDensity: VisualDensity.compact,
                          padding: EdgeInsets.zero,
                          constraints: const BoxConstraints(),
                          onPressed: () async {
                            final identity = identityState.value;
                            if (identity == null) return;

                            final engine = watchRef.read(engineProvider);
                            final req = EngineRequest(
                              module: 'network',
                              operation: 'unfollow',
                              requestId: DateTime.now().millisecondsSinceEpoch,
                              type: EngineOperationType.command,
                              payload: {
                                'npub': follow.id,
                                'activePriv': identity['nostrPriv'],
                              },
                            );

                            try {
                              await engine.send(req);
                              Future.delayed(const Duration(milliseconds: 300), () {
                                watchRef.invalidate(networkGraphProvider);
                              });
                            } catch (e) {
                              if (context.mounted) {
                                ScaffoldMessenger.of(context).showSnackBar(
                                  SnackBar(
                                      content: Text('Failed: $e',
                                          style: const TextStyle(
                                              color: HyfaeColors.red))),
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

          // Posts section (only for local user for now)
          // TODO: Backend hook - fetch posts by authorPubkey for external users
          if (!viewingOther)
            const Padding(
              padding: EdgeInsets.all(24.0),
              child: Center(
                child: Text(
                  '— your posts will appear here —',
                  style: TextStyle(color: HyfaeColors.textMuted, fontSize: 12),
                ),
              ),
            ),

          // Send Friend Request button (when viewing another user)
          if (viewingOther)
            _SendFriendRequestButton(
              targetPub: authorPubkey!,
              identityState: identityState,
            ),

          const SizedBox(height: 80), // FAB clearance
        ],
      ),
    );
  }
}

// ════════════════════════════════════════════════════════════════════════════
// Tab 2 – Corrections
// ════════════════════════════════════════════════════════════════════════════

class _CorrectionsTab extends StatelessWidget {
  const _CorrectionsTab();

  @override
  Widget build(BuildContext context) {
    // TODO: fetch posts the user has shared with y < 0 from your backend.
    // Backend hook: GET /wot/evaluations?userId=<localNpub>&maxY=0
    //   → render each post with its TrustCompassResult.contextNote shown
    //     prominently in an amber border box.

    // Sample correction items for UI demonstration.
    final List<Map<String, String>> samples = [
      {
        'post': 'Breaking: Scientists confirm that chocolate cures all diseases.',
        'correction': 'This study was retracted. The sample size was 3 people.',
        'author': 'fact_checker',
      },
      {
        'post': 'Government announces unlimited free energy by 2025.',
        'correction': 'No such announcement was made. Source is satirical.',
        'author': 'network_auditor',
      },
    ];

    if (samples.isEmpty) {
      return const Center(
        child: Text(
          'No corrections shared yet.',
          style: TextStyle(color: HyfaeColors.textMuted),
        ),
      );
    }

    return ListView.separated(
      padding: const EdgeInsets.all(12),
      itemCount: samples.length,
      separatorBuilder: (_, __) => const SizedBox(height: 8),
      itemBuilder: (context, index) {
        final item = samples[index];
        return Container(
          decoration: BoxDecoration(
            color: HyfaeColors.card,
            // Cannot use borderRadius with non-uniform border colors
            border: Border(
              left: const BorderSide(color: HyfaeColors.amber, width: 3),
              top: const BorderSide(color: HyfaeColors.border, width: 0.5),
              right: const BorderSide(color: HyfaeColors.border, width: 0.5),
              bottom: const BorderSide(color: HyfaeColors.border, width: 0.5),
            ),
          ),
          child: Padding(
            padding: const EdgeInsets.all(12),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                // Original post snippet
                Text(
                  item['post'] ?? '',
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
                // Debunking note
                Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    const Icon(Icons.edit_note,
                        size: 14, color: HyfaeColors.amber),
                    const SizedBox(width: 6),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: <Widget>[
                          Text(
                            item['author'] ?? '',
                            style: const TextStyle(
                                color: HyfaeColors.amber,
                                fontSize: 10,
                                fontWeight: FontWeight.w600),
                          ),
                          const SizedBox(height: 2),
                          Text(
                            item['correction'] ?? '',
                            style: const TextStyle(
                                color: HyfaeColors.text,
                                fontSize: 12,
                                height: 1.4),
                          ),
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
    required this.ref,
  });

  final String? authorPubkey;
  final bool viewingOther;
  final WidgetRef ref;

  @override
  ConsumerState<_ReputationTab> createState() => _ReputationTabState();
}

class _ReputationTabState extends ConsumerState<_ReputationTab> {
  Map<String, dynamic>? _wotData;
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    _fetchWoTData();
  }

  Future<void> _fetchWoTData() async {
    setState(() => _loading = true);

    try {
      final engine = widget.ref.read(engineProvider);
      final subscription = engine.events.listen(_onEvent);

      await engine.send(EngineRequest(
        requestId: DateTime.now().millisecondsSinceEpoch,
        module: 'network',
        operation: 'trust.get_profile',
        type: EngineOperationType.query,
        payload: {'subjectPub': widget.authorPubkey ?? ''},
      ));

      await Future.delayed(const Duration(seconds: 2));
      subscription.cancel();

      if (mounted && _loading) {
        setState(() => _loading = false);
      }
    } catch (e) {
      debugPrint('Failed to fetch WoT data: $e');
      setState(() => _loading = false);
    }
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'network') return;
    if (event.operation != 'trust.get_profile') return;

    if (event.type == 'result') {
      setState(() {
        _wotData = event.payload;
        _loading = false;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    if (_loading) {
      return const Center(
        child: CircularProgressIndicator(color: HyfaeColors.accent),
      );
    }

    final double overallScore = ((_wotData?['overallScore'] as num?)?.toDouble() ?? 2.5);
    final List<dynamic> tags = _wotData?['tags'] as List<dynamic>? ?? [];

    // Convert tags to RadarAxis for the chart
    final List<RadarAxis> axes = tags
        .take(5)
        .map((t) {
          final tag = t as Map<String, dynamic>;
          return RadarAxis(
            label: (tag['tag']?.toString() ?? 'unknown').toUpperCase(),
            value: (tag['weight'] as num?)?.toDouble() ?? 0.5,
          );
        })
        .toList();

    // If no tags, show default axes
    final List<RadarAxis> displayAxes = axes.isEmpty
        ? [
            RadarAxis(label: 'General', value: overallScore / 5.0),
          ]
        : axes;

    return SingleChildScrollView(
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 24),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              const Text(
                'Trust Reputation',
                style: TextStyle(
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
                  child: const Text('View My Evaluations'),
                ),
            ],
          ),
          const SizedBox(height: 4),
          Text(
            widget.viewingOther
                ? 'Trust breakdown for this user across topics.'
                : 'Your trust evaluations across different topics.',
            style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 11),
          ),
          const SizedBox(height: 24),

          // Overall score card
          Container(
            padding: const EdgeInsets.all(20),
            decoration: BoxDecoration(
              color: HyfaeColors.card,
              borderRadius: BorderRadius.circular(12),
              border: Border.all(color: HyfaeColors.border, width: 0.5),
            ),
            child: Column(
              children: [
                const Text(
                  'Overall Trust Score',
                  style: TextStyle(
                    color: HyfaeColors.textMuted,
                    fontSize: 12,
                  ),
                ),
                const SizedBox(height: 8),
                Row(
                  mainAxisAlignment: MainAxisAlignment.center,
                  children: [
                    Icon(
                      Icons.star,
                      size: 32,
                      color: overallScore >= 4.0
                          ? HyfaeColors.accent
                          : overallScore >= 2.5
                              ? HyfaeColors.amber
                              : HyfaeColors.red,
                    ),
                    const SizedBox(width: 8),
                    Text(
                      '${overallScore.toStringAsFixed(1)} / 5.0',
                      style: const TextStyle(
                        color: HyfaeColors.text,
                        fontSize: 24,
                        fontWeight: FontWeight.bold,
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 4),
                Text(
                  '${tags.length} topic${tags.length != 1 ? 's' : ''} evaluated',
                  style: const TextStyle(
                    color: HyfaeColors.textMuted,
                    fontSize: 11,
                  ),
                ),
              ],
            ),
          ),

          const SizedBox(height: 24),

          // Radar chart if we have enough axes (need at least 3 for radar)
          if (displayAxes.length >= 3) ...[
            const Text(
              'Trust by Topic',
              style: TextStyle(
                color: HyfaeColors.textDim,
                fontSize: 12,
                fontWeight: FontWeight.w600,
              ),
            ),
            const SizedBox(height: 12),
            Center(
              child: Container(
                padding: const EdgeInsets.all(16),
                decoration: BoxDecoration(
                  color: HyfaeColors.card,
                  borderRadius: BorderRadius.circular(12),
                  border: Border.all(color: HyfaeColors.border, width: 0.5),
                ),
                child: ReputationRadarChart(axes: displayAxes, size: 200),
              ),
            ),
            const SizedBox(height: 24),
          ],

          // Per-tag breakdown
          const Text(
            'Topic Breakdown',
            style: TextStyle(
              color: HyfaeColors.textDim,
              fontSize: 12,
              fontWeight: FontWeight.w600,
            ),
          ),
          const SizedBox(height: 12),

          if (tags.isEmpty)
            const Padding(
              padding: EdgeInsets.all(24.0),
              child: Center(
                child: Text(
                  'No trust evaluations yet.',
                  style: TextStyle(color: HyfaeColors.textMuted, fontSize: 12),
                ),
              ),
            )
          else
            ...tags.map(
              (t) {
                final tag = t as Map<String, dynamic>;
                final double weight = (tag['weight'] as num?)?.toDouble() ?? 0.5;
                final double score = weight * 5.0;
                final String tagName = tag['tag']?.toString() ?? 'general';

                return Padding(
                  padding: const EdgeInsets.only(bottom: 12),
                  child: Container(
                    padding: const EdgeInsets.all(12),
                    decoration: BoxDecoration(
                      color: HyfaeColors.card,
                      borderRadius: BorderRadius.circular(8),
                      border: Border.all(color: HyfaeColors.border, width: 0.5),
                    ),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Row(
                          mainAxisAlignment: MainAxisAlignment.spaceBetween,
                          children: [
                            Container(
                              padding: const EdgeInsets.symmetric(
                                horizontal: 8,
                                vertical: 2,
                              ),
                              decoration: BoxDecoration(
                                color: HyfaeColors.spore,
                                borderRadius: BorderRadius.circular(4),
                              ),
                              child: Text(
                                '#$tagName',
                                style: const TextStyle(
                                  color: HyfaeColors.accent,
                                  fontSize: 10,
                                  fontFamily: 'monospace',
                                ),
                              ),
                            ),
                            Row(
                              children: [
                                Icon(
                                  Icons.star,
                                  size: 14,
                                  color: score >= 4.0
                                      ? HyfaeColors.accent
                                      : score >= 2.5
                                          ? HyfaeColors.amber
                                          : HyfaeColors.red,
                                ),
                                const SizedBox(width: 4),
                                Text(
                                  '${score.toStringAsFixed(1)}',
                                  style: const TextStyle(
                                    color: HyfaeColors.text,
                                    fontSize: 13,
                                    fontWeight: FontWeight.w600,
                                  ),
                                ),
                              ],
                            ),
                          ],
                        ),
                        const SizedBox(height: 8),
                        ClipRRect(
                          borderRadius: BorderRadius.circular(4),
                          child: LinearProgressIndicator(
                            value: weight,
                            backgroundColor: HyfaeColors.spore,
                            valueColor: AlwaysStoppedAnimation<Color>(
                              score >= 4.0
                                  ? HyfaeColors.accent
                                  : score >= 2.5
                                      ? HyfaeColors.amber
                                      : HyfaeColors.red,
                            ),
                            minHeight: 6,
                          ),
                        ),
                        if (tag['note'] != null && (tag['note'] as String).isNotEmpty) ...[
                          const SizedBox(height: 8),
                          Text(
                            tag['note'] as String,
                            style: const TextStyle(
                              color: HyfaeColors.textDim,
                              fontSize: 10,
                              fontStyle: FontStyle.italic,
                            ),
                          ),
                        ],
                      ],
                    ),
                  ),
                );
              },
            ),

          const SizedBox(height: 80), // FAB clearance
        ],
      ),
    );
  }
}

// ════════════════════════════════════════════════════════════════════════════
// Pending Friend Requests
// ════════════════════════════════════════════════════════════════════════════

class _PendingFriendRequests extends ConsumerWidget {
  const _PendingFriendRequests({required this.identityState});

  final AsyncValue<Map<String, dynamic>?> identityState;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final state = ref.watch(friendshipProvider);
    final pending = state.pendingIncoming;

    if (pending.isEmpty) return const SizedBox.shrink();

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const Padding(
          padding: EdgeInsets.fromLTRB(16, 16, 16, 8),
          child: Row(
            children: [
              Icon(Icons.person_add, color: HyfaeColors.accent, size: 16),
              SizedBox(width: 8),
              Text(
                'Friend Requests',
                style: TextStyle(
                  color: HyfaeColors.accent,
                  fontSize: 13,
                  fontWeight: FontWeight.w600,
                ),
              ),
            ],
          ),
        ),
        ListView.builder(
          shrinkWrap: true,
          physics: const NeverScrollableScrollPhysics(),
          padding: const EdgeInsets.symmetric(horizontal: 16),
          itemCount: pending.length,
          itemBuilder: (context, index) {
            final request = pending[index];
            final shortPub = '${request.counterpartPub.substring(0, 8)}...';

            return Card(
              color: HyfaeColors.surface,
              margin: const EdgeInsets.only(bottom: 8),
              child: ListTile(
                leading: CircleAvatar(
                  backgroundColor: HyfaeColors.accent.withValues(alpha: 0.2),
                  child: const Icon(Icons.person, color: HyfaeColors.accent, size: 20),
                ),
                title: Text(shortPub, style: const TextStyle(color: HyfaeColors.text, fontSize: 14)),
                subtitle: const Text('wants to be friends', style: TextStyle(color: HyfaeColors.textMuted, fontSize: 12)),
                trailing: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    IconButton(
                      icon: const Icon(Icons.check_circle, color: HyfaeColors.accent),
                      onPressed: () async {
                        final identity = identityState.value;
                        if (identity == null) return;
                        await ref.read(friendshipProvider.notifier).acceptRequest(
                          request.counterpartPub,
                          identity['nostrPriv'] as String,
                        );
                        if (context.mounted) {
                          ScaffoldMessenger.of(context).showSnackBar(
                            const SnackBar(content: Text('Friend request accepted!')),
                          );
                        }
                      },
                    ),
                    IconButton(
                      icon: const Icon(Icons.cancel, color: Colors.redAccent),
                      onPressed: () async {
                        await ref.read(friendshipProvider.notifier).rejectRequest(
                          request.counterpartPub,
                        );
                      },
                    ),
                  ],
                ),
              ),
            );
          },
        ),
      ],
    );
  }
}

// ════════════════════════════════════════════════════════════════════════════
// Send Friend Request Button (shown on other users' profiles)
// ════════════════════════════════════════════════════════════════════════════

class _SendFriendRequestButton extends ConsumerWidget {
  const _SendFriendRequestButton({
    required this.targetPub,
    required this.identityState,
  });

  final String targetPub;
  final AsyncValue<Map<String, dynamic>?> identityState;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final state = ref.watch(friendshipProvider);
    final existing = state.requests.where((r) => r.counterpartPub == targetPub).toList();

    if (existing.isNotEmpty) {
      final req = existing.first;
      if (req.status == 'accepted') {
        return const Padding(
          padding: EdgeInsets.all(16),
          child: Chip(
            avatar: Icon(Icons.handshake, color: HyfaeColors.accent, size: 18),
            label: Text('Friends', style: TextStyle(color: HyfaeColors.accent)),
            backgroundColor: HyfaeColors.surface,
          ),
        );
      }
      return const Padding(
        padding: EdgeInsets.all(16),
        child: Chip(
          avatar: Icon(Icons.hourglass_top, color: HyfaeColors.textMuted, size: 18),
          label: Text('Request Pending', style: TextStyle(color: HyfaeColors.textMuted)),
          backgroundColor: HyfaeColors.surface,
        ),
      );
    }

    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
      child: OutlinedButton.icon(
        icon: const Icon(Icons.handshake, size: 18),
        label: const Text('Send Friend Request'),
        style: OutlinedButton.styleFrom(
          foregroundColor: HyfaeColors.accent,
          side: const BorderSide(color: HyfaeColors.accent),
          padding: const EdgeInsets.symmetric(vertical: 12, horizontal: 16),
        ),
        onPressed: () async {
          final identity = identityState.value;
          if (identity == null) {
            ScaffoldMessenger.of(context).showSnackBar(
              const SnackBar(content: Text('No identity found')),
            );
            return;
          }
          try {
            await ref.read(friendshipProvider.notifier).sendRequest(
              targetPub,
              identity['nostrPriv'] as String,
            );
            if (context.mounted) {
              ScaffoldMessenger.of(context).showSnackBar(
                const SnackBar(content: Text('Friend request sent!')),
              );
            }
          } catch (e) {
            if (context.mounted) {
              ScaffoldMessenger.of(context).showSnackBar(
                SnackBar(content: Text('Failed: $e')),
              );
            }
          }
        },
      ),
    );
  }
}
