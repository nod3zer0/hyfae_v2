import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../l10n/generated/app_localizations.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/providers/relay_list_provider.dart';
import '../../shared/providers/coverage_provider.dart';
import '../../shared/providers/peer_book_provider.dart';
import '../../shared/utils/npub.dart' as npub;
import '../../shared/widgets/avatar_widget.dart';

class NodeStatusScreen extends ConsumerWidget {
  const NodeStatusScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.nodeStatusTitle)),
      body: ListView(
        padding: const EdgeInsets.all(16),
        children: [
          Text(
            l10n.nodeStatusConnectedRelays,
            style: const TextStyle(
              color: HyfaeColors.textDim,
              fontSize: 12,
              fontWeight: FontWeight.bold,
              letterSpacing: 0.5,
            ),
          ),
          const SizedBox(height: 12),
          _ActiveRelayList(),
          const SizedBox(height: 24),
          Text(
            l10n.nodeStatusRelayIntelligence,
            style: const TextStyle(
              color: HyfaeColors.textDim,
              fontSize: 12,
              fontWeight: FontWeight.bold,
              letterSpacing: 0.5,
            ),
          ),
          const SizedBox(height: 12),
          _CoverageSection(),
          const SizedBox(height: 24),
          Text(
            l10n.nodeStatusPeerPlane,
            style: HyfaeText.caption.copyWith(
              color: HyfaeTokens.textSecondary,
              fontWeight: FontWeight.w600,
              letterSpacing: 0.5,
            ),
          ),
          const SizedBox(height: 12),
          const _PeerPlaneSection(),
          const SizedBox(height: 24),
        ],
      ),
    );
  }
}

class _ActiveRelayList extends ConsumerStatefulWidget {
  @override
  ConsumerState<_ActiveRelayList> createState() => _ActiveRelayListState();
}

class _ActiveRelayListState extends ConsumerState<_ActiveRelayList> {
  final TextEditingController _controller = TextEditingController();

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  /// Runs a relay mutation, surfacing any rejection.
  ///
  /// The provider methods now await the engine's reply and throw on error, so
  /// a fire-and-forget call would leave the rejection as an unhandled async
  /// exception. Previously they never failed at all — the request was fired
  /// unawaited, so a backend that rejected it produced no error, no log and no
  /// visible change.
  ///
  /// The action word is a translation key, not a literal: Czech inflects the
  /// verb ("přidat relé") differently than the English gerund slot allows, so
  /// the failing action is looked up as a whole phrase (settingsRelayActionAdd
  /// etc.) and interpolated as the completed action noun phrase.
  Future<void> _mutate(
    String Function(AppLocalizations l10n) actionLabel,
    Future<void> Function(RelayListNotifier notifier) op,
  ) async {
    // Captured before the await: the error snack-bar needs both a live
    // context and the strings of the frame the action started in.
    final AppLocalizations l10n = AppLocalizations.of(context);
    try {
      await op(ref.read(relayListProvider.notifier));
    } on Object catch (e) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(l10n.nodeStatusMutateFailed(actionLabel(l10n), '$e'))),
      );
    }
  }

  Future<void> _addRelay() async {
    final url = _controller.text.trim();
    if (url.isEmpty) return;

    // Cleared only on success, so a typo can be corrected in place.
    await _mutate((l10n) => l10n.nodeStatusActionAddRelay, (n) async {
      await n.addRelay(url);
      if (mounted) _controller.clear();
    });
  }

  @override
  Widget build(BuildContext context) {
    final relaysAsync = ref.watch(relayListProvider);
    final AppLocalizations l10n = AppLocalizations.of(context);

    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: HyfaeColors.border, width: 0.5),
      ),
      child: Column(
        children: [
          relaysAsync.when(
            data: (relays) {
              if (relays.isEmpty) {
                return Padding(
                  padding: const EdgeInsets.symmetric(vertical: 8),
                  child: Text(l10n.nodeStatusNoRelays, style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 12)),
                );
              }
              return Column(
                children: relays.map((r) {
                  final enabled = !r.disabled;
                  return ListTile(
                  dense: true,
                  contentPadding: EdgeInsets.zero,
                  title: Row(
                    children: [
                      Expanded(
                        child: Text(
                          r.url,
                          style: TextStyle(
                            color: enabled ? HyfaeColors.text : HyfaeColors.textMuted,
                            fontSize: 14,
                            decoration: r.disabled ? TextDecoration.lineThrough : null,
                          ),
                        ),
                      ),
                      _RelayTypeBadge(relayType: r.relayType),
                      const SizedBox(width: 4),
                      _ProvenanceBadge(source: r.source),
                    ],
                  ),
                  subtitle: Text(
                    r.source == 'pinned'
                        ? (r.disabled ? l10n.nodeStatusPinnedDisabled : l10n.nodeStatusPinnedRelay)
                        : r.source == 'fallback'
                            ? (r.disabled ? l10n.nodeStatusFallbackDisabled : l10n.nodeStatusFallbackRelay)
                            : (r.disabled ? l10n.nodeStatusDiscoveredDisabled : l10n.nodeStatusDiscoveredRelay),
                    style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 11),
                  ),
                  trailing: PopupMenuButton<String>(
                    icon: const Icon(Icons.more_vert, color: HyfaeColors.textMuted, size: 18),
                    color: HyfaeColors.card,
                    onSelected: (value) {
                      switch (value) {
                        case 'delete':
                          _mutate((l10n) => l10n.nodeStatusActionRemoveRelay, (n) => n.removeRelay(r.url));
                        case 'toggle':
                          _mutate(
                            r.disabled ? (l10n) => l10n.nodeStatusActionEnableRelay : (l10n) => l10n.nodeStatusActionDisableRelay,
                            (n) => n.setRelayEnabled(r.url, !r.disabled),
                          );
                        default:
                          _mutate((l10n) => l10n.nodeStatusActionSetRelayType, (n) => n.setRelayType(r.url, value));
                      }
                    },
                    itemBuilder: (context) => [
                      PopupMenuItem(
                        value: 'toggle',
                        child: Text(
                          r.disabled ? l10n.nodeStatusEnable : l10n.nodeStatusDisable,
                          style: const TextStyle(color: HyfaeColors.text, fontSize: 13),
                        ),
                      ),
                      PopupMenuItem(value: 'general', child: Text(l10n.nodeStatusTypeGeneral, style: const TextStyle(color: HyfaeColors.text, fontSize: 13))),
                      PopupMenuItem(value: 'inbox', child: Text(l10n.nodeStatusTypeInbox, style: const TextStyle(color: HyfaeColors.text, fontSize: 13))),
                      PopupMenuItem(value: 'outbox', child: Text(l10n.nodeStatusTypeOutbox, style: const TextStyle(color: HyfaeColors.text, fontSize: 13))),
                      const PopupMenuDivider(),
                      PopupMenuItem(value: 'delete', child: Text(l10n.nodeStatusRemove, style: const TextStyle(color: Colors.redAccent, fontSize: 13))),
                    ],
                  ),
                );}).toList(),
              );
            },
            loading: () => const Center(child: CircularProgressIndicator(color: HyfaeColors.accent)),
            error: (err, st) => Text(l10n.nodeStatusLoadError('$err'), style: const TextStyle(color: Colors.redAccent)),
          ),
          const Divider(color: HyfaeColors.border),
          Row(
            children: [
               Expanded(
                 child: TextField(
                   controller: _controller,
                   decoration: const InputDecoration(
                     hintText: 'wss://relay.example.com',
                     isDense: true,
                     border: InputBorder.none,
                     hintStyle: TextStyle(fontSize: 13, color: HyfaeColors.textMuted),
                   ),
                   style: const TextStyle(color: HyfaeColors.text, fontSize: 13),
                   onSubmitted: (_) => _addRelay(),
                 ),
               ),
               IconButton(
                 icon: const Icon(Icons.add_circle_outline, color: HyfaeColors.accent),
                 onPressed: _addRelay,
               )
            ]
          ),
        ]
      )
    );
  }
}

class _CoverageSection extends ConsumerWidget {
  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final coverageAsync = ref.watch(coverageProvider);
    final AppLocalizations l10n = AppLocalizations.of(context);

    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: HyfaeColors.border, width: 0.5),
      ),
      child: coverageAsync.when(
        data: (coverage) {
          if (coverage.totalFollows == 0) {
            return Text(
              l10n.nodeStatusCoverageEmpty,
              style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 12),
            );
          }
          final pct = (coverage.coverageRatio * 100).toStringAsFixed(0);
          return Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Expanded(
                    child: Text(
                      // One plural message on the total, not "x/y follows":
                      // Czech inflects the noun off the total (one/few/many/
                      // other), and the reachable/total pair reads as a
                      // fraction either way.
                      l10n.nodeStatusReachableFollows(
                          coverage.reachableFollows, coverage.totalFollows, pct),
                      style: const TextStyle(color: HyfaeColors.text, fontSize: 14),
                    ),
                  ),
                  TextButton(
                    onPressed: () => ref.invalidate(coverageProvider),
                    child: Text(l10n.nodeStatusRefresh, style: const TextStyle(fontSize: 12)),
                  ),
                ],
              ),
              const SizedBox(height: 8),
              ClipRRect(
                borderRadius: BorderRadius.circular(4),
                child: LinearProgressIndicator(
                  value: coverage.coverageRatio,
                  backgroundColor: HyfaeColors.border,
                  valueColor: AlwaysStoppedAnimation<Color>(
                    coverage.coverageRatio > 0.8 ? Colors.green : coverage.coverageRatio > 0.5 ? Colors.orange : Colors.red,
                  ),
                  minHeight: 6,
                ),
              ),
              if (coverage.perRelay.isNotEmpty) ...[
                const SizedBox(height: 12),
                ...coverage.perRelay.map((r) => Padding(
                  padding: const EdgeInsets.only(bottom: 4),
                  child: Row(
                    children: [
                      Expanded(
                        child: Text(
                          r.relayUrl,
                          style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 11),
                          overflow: TextOverflow.ellipsis,
                        ),
                      ),
                      Text(
                        l10n.nodeStatusRelayCovers(r.coveredCount, r.uniqueCount),
                        style: const TextStyle(color: HyfaeColors.textDim, fontSize: 11),
                      ),
                    ],
                  ),
                )),
              ],
            ],
          );
        },
        loading: () => const Center(child: CircularProgressIndicator(color: HyfaeColors.accent)),
        error: (err, st) => Row(
          children: [
            Expanded(
              child: Text(
                l10n.nodeStatusCoverageUnavailable('$err'),
                style: const TextStyle(color: Colors.redAccent, fontSize: 12),
              ),
            ),
            TextButton(
              onPressed: () => ref.invalidate(coverageProvider),
              child: Text(l10n.nodeStatusRetry, style: const TextStyle(fontSize: 12)),
            ),
          ],
        ),
      ),
    );
  }
}

class _ProvenanceBadge extends StatelessWidget {
  const _ProvenanceBadge({required this.source});
  final String source;

  @override
  Widget build(BuildContext context) {
    final (label, color) = switch (source) {
      'pinned' => ('PIN', HyfaeColors.accent),
      'fallback' => ('SEED', HyfaeColors.amber),
      _ => ('DSC', Colors.blueGrey),
    };

    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.15),
        borderRadius: BorderRadius.circular(4),
        border: Border.all(color: color.withValues(alpha: 0.4), width: 0.5),
      ),
      child: Text(label, style: TextStyle(color: color, fontSize: 10, fontWeight: FontWeight.bold)),
    );
  }
}

class _RelayTypeBadge extends StatelessWidget {
  const _RelayTypeBadge({required this.relayType});
  final String relayType;

  @override
  Widget build(BuildContext context) {
    final (label, color) = switch (relayType) {
      'inbox' => ('IN', Colors.green),
      'outbox' => ('OUT', Colors.orange),
      'topic' => ('TOPIC', Colors.blue),
      _ => ('GEN', HyfaeColors.textMuted),
    };

    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.15),
        borderRadius: BorderRadius.circular(4),
        border: Border.all(color: color.withValues(alpha: 0.4), width: 0.5),
      ),
      child: Text(label, style: TextStyle(color: color, fontSize: 10, fontWeight: FontWeight.bold)),
    );
  }
}

/// The peer-plane section (relays-as-trackers ticket 10's UI half): the
/// peers whose kind-11003 announcements this node still believes — the same
/// address book the peer fetcher dials from and the post cards mark by —
/// rendered so a user can check the answer to "is anyone directly fetchable
/// from me" without reading the source. Membership is announcement plus
/// freshness, nothing else; the section's lead line says so, because the
/// list must not read as a contact list (ui-ux-principles #2).
///
/// The empty and failure shapes follow the same rules as the coverage
/// section above: empty is a true statement in the content tier (never the
/// decoration tier — the empty-state sentence is the copy the state exists
/// to say), and a load error keeps the words on the text tier with the hue
/// only on the icon (the map pass's rule: a red word is unreadable; a red
/// glyph is enough).
class _PeerPlaneSection extends ConsumerWidget {
  const _PeerPlaneSection();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final bookAsync = ref.watch(peerBookProvider);
    final AppLocalizations l10n = AppLocalizations.of(context);

    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: HyfaeColors.card,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: HyfaeColors.border, width: 0.5),
      ),
      child: bookAsync.when(
        data: (peers) {
          if (peers.isEmpty) {
            return Text(
              l10n.nodeStatusPeerPlaneEmpty,
              style: HyfaeText.caption.copyWith(
                color: HyfaeTokens.textSecondary,
              ),
            );
          }
          return Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Row(
                children: <Widget>[
                  Expanded(
                    child: Text(
                      l10n.nodeStatusPeerPlaneLead,
                      style: HyfaeText.caption.copyWith(
                        color: HyfaeTokens.textSecondary,
                      ),
                    ),
                  ),
                  TextButton(
                    onPressed: () => ref.invalidate(peerBookProvider),
                    child: Text(l10n.nodeStatusRefresh),
                  ),
                ],
              ),
              const SizedBox(height: 8),
              ...peers.map((p) => _PeerBookRow(entry: p)),
            ],
          );
        },
        loading: () => const Center(
          child: CircularProgressIndicator(color: HyfaeColors.accent),
        ),
        error: (err, st) => Row(
          children: <Widget>[
            const Icon(Icons.error_outline, color: HyfaeTokens.red, size: 16),
            const SizedBox(width: 8),
            Expanded(
              child: Text(
                l10n.nodeStatusPeerPlaneError('$err'),
                style: HyfaeText.caption.copyWith(
                  color: HyfaeTokens.textSecondary,
                ),
              ),
            ),
            TextButton(
              onPressed: () => ref.invalidate(peerBookProvider),
              child: Text(l10n.nodeStatusRetry),
            ),
          ],
        ),
      ),
    );
  }
}

/// One peer row: avatar + name or the honest npub fallback (the kind-0 is an
/// enrichment, resolved per row and swallowed when absent) and the relays the
/// announcement names, in the peer's own published order.
class _PeerBookRow extends ConsumerWidget {
  const _PeerBookRow({required this.entry});

  final PeerBookEntry entry;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final name = ref.watch(peerProfileNameProvider(entry.pubkey)).value;
    return ListTile(
      dense: true,
      contentPadding: EdgeInsets.zero,
      leading: AvatarWidget(name: name, radius: 14),
      title: Text(
        name ?? npub.shortPubkey(entry.pubkey),
        style: HyfaeText.heading.copyWith(color: HyfaeTokens.textPrimary),
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
      ),
      subtitle: Text(
        entry.relays.isEmpty
            ? l10n.nodeStatusPeerAnnouncesNone
            : l10n.nodeStatusPeerAnnouncesOn(entry.relays.join(', ')),
        style: HyfaeText.caption.copyWith(color: HyfaeTokens.textSecondary),
        maxLines: 2,
        overflow: TextOverflow.ellipsis,
      ),
    );
  }
}
