import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/providers/notification_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../twitter/twitter_post_screen.dart';

/// The notification center (lvp-finishing ticket 01): every module
/// notification this node ingested while connected, newest first,
/// unread highlighted. Semantics match the feed's — no offline history
/// is promised, only everything since the node last ran.
class NotificationCenterScreen extends ConsumerWidget {
  const NotificationCenterScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final state = ref.watch(notificationCenterProvider);

    return Scaffold(
      backgroundColor: HyfaeColors.surface,
      appBar: AppBar(
        backgroundColor: HyfaeColors.surface,
        title: const Text('notifications'),
        actions: <Widget>[
          if (state.unreadCount > 0)
            TextButton(
              onPressed: () =>
                  ref.read(notificationCenterProvider.notifier).markRead(),
              child: const Text(
                'mark all read',
                style: TextStyle(color: HyfaeColors.accent),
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
              : state.items.isEmpty
                  ? const _Message(
                      icon: Icons.notifications_none,
                      text: 'nothing yet — notifications for what your '
                          'node ingests appear here',
                    )
                  : RefreshIndicator(
                      color: HyfaeColors.accent,
                      onRefresh: () async {
                        await ref
                            .read(notificationCenterProvider.notifier)
                            .markRead();
                      },
                      child: ListView.separated(
                        itemCount: state.items.length,
                        separatorBuilder: (_, __) =>
                            const Divider(color: HyfaeColors.border, height: 1),
                        itemBuilder: (BuildContext context, int index) {
                          final n = state.items[index];
                          final String? targetPostId = _targetPostId(n);
                          return InkWell(
                            // Tapping a mention / comment / rating / etc
                            // notification navigates to the post it names —
                            // the target named in the payload (`postId` on
                            // `post.mentioned`/`post.commented`/`post.rated`).
                            onTap: targetPostId == null
                                ? null
                                : () {
                                    Navigator.of(context).push(
                                      MaterialPageRoute<void>(
                                        builder: (_) => TwitterPostScreen(
                                          postId: targetPostId,
                                        ),
                                      ),
                                    );
                                  },
                            child: _NotificationTile(notification: n),
                          );
                        },
                      ),
                    ),
    );
  }
}

class _NotificationTile extends StatelessWidget {
  const _NotificationTile({required this.notification});

  final AppNotification notification;

  @override
  Widget build(BuildContext context) {
    final spec = _specFor(notification);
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
/// no navigable post.
String? _targetPostId(AppNotification n) {
  switch (n.type) {
    case 'post.mentioned':
    case 'post.commented':
    case 'post.rated':
      return n.payload['postId'] as String?;
    default:
      return null;
  }
}

_NotificationSpec _specFor(AppNotification n) {
  final p = n.payload;
  switch (n.type) {
    case 'dm.message.received':
      return _NotificationSpec(
        Icons.chat_bubble_outline,
        'direct message',
        p['content'] as String?,
      );
    case 'friendship.request.received':
      return _NotificationSpec(Icons.person_add_alt, 'friend request', null);
    case 'friendship.request.accepted':
      return _NotificationSpec(Icons.person_add_alt, 'friend request accepted', null);
    case 'friendship.request.rejected':
      return _NotificationSpec(Icons.person_remove_alt_1, 'friend request rejected', null);
    case 'post.commented':
      return _NotificationSpec(
        Icons.comment_outlined,
        'comment on your post',
        p['excerpt'] as String?,
      );
    case 'post.rated':
      final q = (p['quality'] as num?)?.toDouble();
      return _NotificationSpec(
        Icons.star_outline,
        'rating on your post',
        q == null ? null : 'quality $q',
      );
    case 'post.mentioned':
      // The payload keys live on the backend's shelf-mentions ticket 04
      // notification: postId is the mentioning post, by/excerpt/onPostId
      // frame who said what about which of your posts.
      final by = (p['by'] as String?) ?? 'someone';
      final byShort = by.length > 8 ? by.substring(0, 8) : by;
      return _NotificationSpec(
        Icons.link_outlined,
        'post mentions yours',
        '$byShort: ${p['excerpt'] ?? ''}',
      );
    case 'merge.request.received':
    case 'merge.handled':
      return _NotificationSpec(Icons.call_merge, 'wiki merge handled', null);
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
