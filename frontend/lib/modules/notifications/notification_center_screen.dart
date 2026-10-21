import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/backfill_status_provider.dart';
import '../../shared/providers/notification_provider.dart';
import '../../shared/providers/relay_list_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../twitter/twitter_post_screen.dart';
import '../wiki/wiki_article_screen.dart';
import '../wiki/wiki_providers.dart';

/// The notification center (lvp-finishing ticket 01): every module
/// notification this node ingested while connected, newest first,
/// unread highlighted. Semantics match the feed's — no offline history
/// is promised, only everything since the node last ran.
///
/// The follow-timeout ticket made it the network's status surface too:
/// a "fetching" section for in-flight wantlist queries (whatever the
/// frontend launched this session), a network section for relay
/// connection state (listed = planned; connected = a transport is up),
/// and action-failure rows filed by the optimistic follow/unfollow
/// rollback path.
class NotificationCenterScreen extends ConsumerWidget {
  const NotificationCenterScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final state = ref.watch(notificationCenterProvider);
    final AppLocalizations l10n = AppLocalizations.of(context);

    return Scaffold(
      backgroundColor: HyfaeColors.surface,
      appBar: AppBar(
        backgroundColor: HyfaeColors.surface,
        title: Text(l10n.notificationsTitle),
        actions: <Widget>[
          if (state.unreadCount > 0)
            TextButton(
              onPressed: () =>
                  ref.read(notificationCenterProvider.notifier).markRead(),
              child: Text(
                l10n.notificationsMarkAllRead,
                style: const TextStyle(color: HyfaeColors.accent),
              ),
            ),
        ],
      ),
      body: state.loading && state.items.isEmpty
          ? const Center(
              child: CircularProgressIndicator(color: HyfaeColors.accent),
            )
          : state.error != null && state.items.isEmpty
              ? _Message(
                  icon: Icons.error_outline,
                  text: state.error!,
                )
              : RefreshIndicator(
                  color: HyfaeColors.accent,
                  onRefresh: () async {
                    await ref
                        .read(notificationCenterProvider.notifier)
                        .markRead();
                  },
                  child: ListView(
                    children: <Widget>[
                      const _FetchingSection(),
                      const _NetworkSection(),
                      if (state.items.isEmpty)
                        _Message(
                          icon: Icons.notifications_none,
                          text: l10n.notificationsEmpty,
                        )
                      else ...<Widget>[
                        _SectionHeader(l10n.notificationsHistorySection),
                        for (final n in state.items)
                          InkWell(
                            // Tapping a mention / comment / rating / etc
                            // notification navigates to the post it names —
                            // the target named in the payload (`postId` on
                            // `post.mentioned`/`post.commented`/`post.rated`).
                            // A wiki.revised row opens the revised article.
                            onTap: _tapTarget(n) == null
                                ? null
                                : () {
                                    final Object target = _tapTarget(n)!;
                                    Navigator.of(context).push(
                                      MaterialPageRoute<void>(
                                        builder: (_) => target is String
                                            ? TwitterPostScreen(postId: target)
                                            : WikiArticleScreen(
                                                article:
                                                    target as WikiArticleRef,
                                              ),
                                      ),
                                    );
                                  },
                            child: _NotificationTile(notification: n),
                          ),
                      ],
                    ],
                  ),
                ),
    );
  }
}

/// One section heading in the center's stacked layout.
class _SectionHeader extends StatelessWidget {
  const _SectionHeader(this.title);

  final String title;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 16, 16, 4),
      child: Text(
        title,
        style: const TextStyle(
          color: HyfaeColors.textDim,
          fontSize: 11,
          fontWeight: FontWeight.w700,
          letterSpacing: 0.5,
        ),
      ),
    );
  }
}

/// "Fetching in progress" — every wantlist query the frontend launched
/// this session that has not resolved. Rows come from the backfill
/// status map: locally-launched queries are marked started by their
/// call sites (no v3 push emitter exists yet, the provider's header
/// records the gap), and any future backend transitions overwrite the
/// same key. Resolved queries (completed/timeout) show as their
/// terminal state until dismissed.
class _FetchingSection extends ConsumerWidget {
  const _FetchingSection();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final queries = ref.watch(backfillStatusProvider).values.toList()
      ..sort((a, b) => a.queryId.compareTo(b.queryId));
    final inFlight = queries
        .where((q) =>
            q.state == BackfillState.started ||
            q.state == BackfillState.receiving)
        .toList();
    if (inFlight.isEmpty) return const SizedBox.shrink();
    final AppLocalizations l10n = AppLocalizations.of(context);

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        _SectionHeader(l10n.notificationsFetchingSection),
        for (final q in inFlight)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 6),
            child: Row(
              children: <Widget>[
                const SizedBox(
                  width: 12,
                  height: 12,
                  child: CircularProgressIndicator(
                      strokeWidth: 1.5, color: HyfaeColors.accent),
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: Text(
                    _describeQuery(q.queryId, l10n),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                        color: HyfaeColors.textMuted, fontSize: 13),
                  ),
                ),
              ],
            ),
          ),
      ],
    );
  }
}

/// Turns a WantQuery key ("tag-range:mytag:0:1234") into a human line.
String _describeQuery(String queryId, AppLocalizations l10n) {
  final parts = queryId.split(':');
  switch (parts) {
    case ['tag-range', ...]:
      return l10n.notificationsFetchingTagRange(parts[1]);
    case ['author-range', ...]:
      return l10n.notificationsFetchingAuthorRange;
    case ['d-tag', ...]:
      return l10n.notificationsFetchingArticleRevision;
    case ['event', ...]:
      return l10n.notificationsFetchingEvent;
    default:
      return l10n.notificationsQueryingNetwork(queryId);
  }
}

/// "Network" — relay connection state, the "subscribed / waiting"
/// surface for a network like this: every relay the node planned
/// (pinned, discovered, or bootstrap fallback), each marked with
/// whether a transport is actually up. A relay-restricted host shows
/// its unreachable seeds here as down, not silently absent.
class _NetworkSection extends ConsumerWidget {
  const _NetworkSection();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final relays = ref.watch(relayListProvider).value ?? const <RelayModel>[];
    if (relays.isEmpty) return const SizedBox.shrink();

    final AppLocalizations l10n = AppLocalizations.of(context);
    final connected = relays.where((r) => r.connected).length;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        _SectionHeader(
            l10n.notificationsNetworkSection(connected, relays.length)),
        for (final r in relays)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 5),
            child: Row(
              children: <Widget>[
                Icon(
                  r.connected
                      ? Icons.check_circle_outline
                      : Icons.hourglass_empty,
                  size: 14,
                  color: r.connected ? HyfaeColors.accent : HyfaeColors.textDim,
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: Text(
                    r.url.replaceFirst('wss://', ''),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                        color: HyfaeColors.textMuted, fontSize: 13),
                  ),
                ),
                if (r.disabled)
                  Text(
                    l10n.notificationsRelayOff,
                    style: const TextStyle(
                        color: HyfaeColors.red, fontSize: 11),
                  ),
                if (!r.disabled)
                  Text(
                    r.source,
                    style: const TextStyle(
                        color: HyfaeColors.textDim, fontSize: 11),
                  ),
              ],
            ),
          ),
      ],
    );
  }
}

class _NotificationTile extends StatelessWidget {
  const _NotificationTile({required this.notification});

  final AppNotification notification;

  @override
  Widget build(BuildContext context) {
    final spec = _specFor(notification, AppLocalizations.of(context));
    return Container(
      color: notification.read ? null : HyfaeColors.accentGlow,
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Icon(spec.icon, color: notification.read ? HyfaeColors.textMuted : HyfaeColors.accent),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(
                  spec.title,
                  style: TextStyle(
                    color: notification.read ? HyfaeColors.textMuted : HyfaeColors.text,
                    fontWeight: notification.read ? FontWeight.normal : FontWeight.w600,
                  ),
                ),
                if (spec.preview != null) ...<Widget>[
                  const SizedBox(height: 2),
                  Text(
                    spec.preview!,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 13),
                  ),
                ],
                const SizedBox(height: 4),
                Text(
                  _relativeTime(notification.createdAt),
                  style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 11),
                ),
              ],
            ),
          ),
          if (!notification.read)
            Container(
              width: 8,
              height: 8,
              margin: const EdgeInsets.only(top: 6),
              decoration: const BoxDecoration(
                color: HyfaeColors.accent,
                shape: BoxShape.circle,
              ),
            ),
        ],
      ),
    );
  }
}

/// How one notification renders: icon, human title, and a preview drawn
/// from the emitting module's own payload. Tapping through to the
/// relevant surface is deliberately a stretch goal here — the payload
/// names its targets but the navigation graph doesn't yet have routes
/// addressable by post id; ticket 01's scope is the center itself.
class _NotificationSpec {
  const _NotificationSpec(this.icon, this.title, this.preview);

  final IconData icon;
  final String title;
  final String? preview;
}

/// The post id one notification row targets, or null when the row carries
/// no navigable post. The payload keys are each emitter's own: comments
/// name the commented-on post via `rootId` (the comment itself is
/// `commentId`), while mentions and ratings use `postId`.
String? _targetPostId(AppNotification n) {
  switch (n.type) {
    case 'post.commented':
      return n.payload['rootId'] as String?;
    case 'post.mentioned':
    case 'post.rated':
      return n.payload['postId'] as String?;
    default:
      return null;
  }
}

/// One row's tap destination: a post id (String, opens the post
/// screen) or an article ref (opens the article reader — the
/// wiki.revised row's target). Null when the row is not navigable.
Object? _tapTarget(AppNotification n) {
  final String? postId = _targetPostId(n);
  if (postId != null) return postId;
  if (n.type == 'wiki.revised') {
    final String author = n.payload['authorPubkey']?.toString() ?? '';
    final String dTag = n.payload['dTag']?.toString() ?? '';
    if (author.isNotEmpty && dTag.isNotEmpty) {
      return WikiArticleRef(authorPubkey: author, dTag: dTag);
    }
  }
  return null;
}

_NotificationSpec _specFor(AppNotification n, AppLocalizations l10n) {
  final p = n.payload;
  switch (n.type) {
    case 'dm.message.received':
      return _NotificationSpec(
        Icons.chat_bubble_outline,
        l10n.notificationsDmTitle,
        p['content'] as String?,
      );
    case 'friendship.request.received':
      return _NotificationSpec(
          Icons.person_add_alt, l10n.notificationsFriendRequest, null);
    case 'friendship.request.accepted':
      return _NotificationSpec(
          Icons.person_add_alt, l10n.notificationsFriendRequestAccepted, null);
    case 'friendship.request.rejected':
      return _NotificationSpec(Icons.person_remove_alt_1,
          l10n.notificationsFriendRequestRejected, null);
    case 'post.commented':
      return _NotificationSpec(
        Icons.comment_outlined,
        l10n.notificationsCommentOnYourPost,
        p['excerpt'] as String?,
      );
    case 'post.rated':
      final q = (p['quality'] as num?)?.toDouble();
      return _NotificationSpec(
        Icons.star_outline,
        l10n.notificationsRatingOnYourPost,
        q == null ? null : l10n.notificationsQuality(q),
      );
    case 'post.mentioned':
      // The payload keys live on the backend's shelf-mentions ticket 04
      // notification: postId is the mentioning post, by/excerpt/onPostId
      // frame who said what about which of your posts.
      final by = (p['by'] as String?) ?? 'someone';
      final byShort = by.length > 8 ? by.substring(0, 8) : by;
      return _NotificationSpec(
        Icons.link_outlined,
        l10n.notificationsPostMentionsYours,
        '$byShort: ${p['excerpt'] ?? ''}',
      );
    case 'merge.request.received':
      return _NotificationSpec(
          Icons.call_merge, l10n.notificationsWikiMergeRequest, null);
    case 'wiki.revised':
      // Fact-checks ticket 04: a foreign revision of an article this
      // reader has stake in (saved, attached, proposed, commented). The
      // payload names the article and the revision's title.
      return _NotificationSpec(
        Icons.update,
        l10n.notificationsWikiRevised,
        (p['title'] as String?)?.isNotEmpty == true
            ? p['title'] as String?
            : p['dTag'] as String?,
      );
    case 'action.failed':
      // Filed by the optimistic follow/unfollow rollback path
      // (ActionFailureNotifier): an engine command failed, the UI state
      // was restored, and the error landed here to survive in history.
      final action = (p['action'] as String?) ?? 'action';
      final target = (p['target'] as String?) ?? '';
      final reason = (p['reason'] as String?) ?? '';
      return _NotificationSpec(
        Icons.error_outline,
        target.isEmpty
            ? l10n.notificationsActionFailed(action)
            : l10n.notificationsActionFailedTarget(action, target),
        reason.isEmpty ? null : reason,
      );
    default:
      return _NotificationSpec(Icons.notifications_none, '${n.module}.${n.type}', null);
  }
}

String _relativeTime(int unixSeconds) {
  final dt = DateTime.fromMillisecondsSinceEpoch(unixSeconds * 1000);
  final diff = DateTime.now().difference(dt);
  if (diff.inMinutes < 1) return 'now';
  if (diff.inMinutes < 60) return '${diff.inMinutes}m';
  if (diff.inHours < 24) return '${diff.inHours}h';
  if (diff.inDays < 7) return '${diff.inDays}d';
  return '${dt.day}.${dt.month}.';
}

class _Message extends StatelessWidget {
  const _Message({required this.icon, required this.text});

  final IconData icon;
  final String text;

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(32),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            Icon(icon, size: 48, color: HyfaeColors.textMuted),
            const SizedBox(height: 12),
            Text(
              text,
              textAlign: TextAlign.center,
              style: const TextStyle(color: HyfaeColors.textMuted),
            ),
          ],
        ),
      ),
    );
  }
}
