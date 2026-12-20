import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/backfill_status_provider.dart';
import '../../shared/providers/active_threads_provider.dart';
import '../feed/widgets/post_card.dart';
import '../../shared/providers/author_profiles_provider.dart';
import '../../shared/engine_provider.dart';
import '../../shared/providers/notification_provider.dart';
import '../../shared/providers/saved_posts_provider.dart';
import '../../shared/providers/person_flag_inbox_provider.dart';
import '../../shared/providers/relay_list_provider.dart';
import '../profile/mutes_provider.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/npub.dart' as npub;
import '../../shared/widgets/copyable_error_text.dart';
import '../../shared/widgets/relative_timestamp.dart';
import '../profile/profile_screen.dart';
import '../settings/flagger_roster_screen.dart';
import '../feed/post_screen.dart';
import '../events/event_details_screen.dart';
import '../circles/circle_detail_screen.dart';

/// The pubkey a `content.requestReady` (relays-as-trackers ticket 21)
/// profile-kind row opens — its own tiny ref, WikiArticleRef's sibling,
/// so _tapTarget's three outcomes stay one type-switch rather than a
/// bare String colliding with the post-id case.
class _ProfileRequestRef {
  const _ProfileRequestRef(this.pubkey);
  final String pubkey;
}

class _EventRequestRef {
  const _EventRequestRef(this.eventId);
  final String eventId;
}

class _CircleRequestRef {
  const _CircleRequestRef(this.circleId);
  final String circleId;
}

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
          ? _Message(icon: Icons.error_outline, text: state.error!)
          : RefreshIndicator(
              color: HyfaeColors.accent,
              onRefresh: () async {
                ref.invalidate(activeThreadsProvider);
                await ref.read(notificationCenterProvider.notifier).markRead();
              },
              child: ListView(
                // Short lists must still pull to refresh: with
                // clamping physics a list shorter than the viewport
                // never emits a drag, so the gesture died with the
                // empty state and with two notifications alike.
                physics: const AlwaysScrollableScrollPhysics(),
                children: <Widget>[
                  const _FetchingSection(),
                  const _NetworkSection(),
                  const _FlagsSection(),
                  const _ActiveThreadsSection(),
                  if (state.items.isEmpty)
                    // _Message centers itself, but a ListView child
                    // is only as tall as its content, so the center
                    // collapsed and the empty state printed at the
                    // top of a black void (the screenshot pass saw
                    // it). Give it the viewport and it centers the
                    // way the feed's empty state does.
                    SizedBox(
                      height: MediaQuery.sizeOf(context).height * 0.7,
                      child: _Message(
                        icon: Icons.notifications_none,
                        text: l10n.notificationsEmpty,
                      ),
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
                                // The tap is the read: opening the row's
                                // target is the reader's answer to the
                                // notification, and leaving it unread
                                // kept the bell's badge and the row's
                                // unread styling alive after the visit
                                // (the report: clicking a notification
                                // does not remove it). Fire-and-forget —
                                // navigation must not wait on the write.
                                unawaited(
                                  ref
                                      .read(notificationCenterProvider.notifier)
                                      .markRead(ids: [n.id]),
                                );
                                Navigator.of(context).push(
                                  MaterialPageRoute<void>(
                                    builder: (_) => switch (target) {
                                      String() => PostScreen(postId: target),
                                      _ProfileRequestRef() => ProfileScreen(
                                        authorPubkey: target.pubkey,
                                      ),
                                      _EventRequestRef() => EventDetailsScreen(
                                        eventId: target.eventId,
                                      ),
                                      _CircleRequestRef() => CircleDetailScreen(
                                        circleId: target.circleId,
                                      ),
                                      _ => const SizedBox.shrink(),
                                    },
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
class _ActiveThreadsSection extends ConsumerWidget {
  const _ActiveThreadsSection();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context);
    final threads = ref.watch(activeThreadsProvider);
    return threads.when(
      loading: () => const Padding(
        padding: EdgeInsets.all(16),
        child: Center(child: CircularProgressIndicator()),
      ),
      error: (error, _) => Padding(
        padding: const EdgeInsets.all(16),
        child: CopyableErrorText(error.toString()),
      ),
      data: (posts) {
        if (posts.isEmpty) return const SizedBox.shrink();
        return Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            _SectionHeader(l10n.notificationsActiveThreads),
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 16),
              child: Text(
                l10n.notificationsActiveThreadsScope,
                style: HyfaeText.caption,
              ),
            ),
            for (final post in posts)
              PostCard(
                post: post,
                onOpen: () => Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    builder: (_) => PostScreen(postId: post.id),
                  ),
                ),
              ),
          ],
        );
      },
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

/// Recent explicit and legacy query rows, keyed by exact query identity.
/// Stored-content readiness marks a scoped row completed. Settling a
/// bounded local wait is never evidence that content arrived.
class _FetchingSection extends ConsumerWidget {
  const _FetchingSection();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final queries = ref.watch(backfillStatusProvider).values.toList()
      ..sort((a, b) => a.queryId.compareTo(b.queryId));
    final inFlight = queries
        .where(
          (q) =>
              q.state == BackfillState.started ||
              q.state == BackfillState.receiving,
        )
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
                    strokeWidth: 1.5,
                    color: HyfaeColors.accent,
                  ),
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: Text(
                    _describeQuery(q.queryId, l10n),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: HyfaeColors.textMuted,
                      fontSize: 13,
                    ),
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
          l10n.notificationsNetworkSection(connected, relays.length),
        ),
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
                      color: HyfaeColors.textMuted,
                      fontSize: 13,
                    ),
                  ),
                ),
                if (r.disabled)
                  Text(
                    l10n.notificationsRelayOff,
                    style: const TextStyle(
                      color: HyfaeColors.red,
                      fontSize: 11,
                    ),
                  ),
                if (!r.disabled)
                  Text(
                    r.source,
                    style: const TextStyle(
                      color: HyfaeColors.textDim,
                      fontSize: 11,
                    ),
                  ),
              ],
            ),
          ),
      ],
    );
  }
}

/// Received person flags (moderation-ux ticket 03): one bounded decision
/// surface where the viewer sees each anchored flag and can cast the
/// 8825 verdict or make the personal mute decision. Rows are unresolved
/// first, then by trusted flagger.
class _FlagsSection extends ConsumerWidget {
  const _FlagsSection();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final inbox = ref.watch(personFlagInboxProvider);
    if (inbox.loading && inbox.items.isEmpty) {
      return const SizedBox.shrink();
    }
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Row(
          children: <Widget>[
            Expanded(child: _SectionHeader(l10n.notificationFlagsSection)),
            TextButton(
              onPressed: () => Navigator.of(context).push(
                MaterialPageRoute<void>(
                  settings: const RouteSettings(name: 'flagger-roster'),
                  builder: (_) => const FlaggerRosterScreen(),
                ),
              ),
              child: Text(l10n.flaggerManage),
            ),
          ],
        ),
        if (inbox.error != null)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
            // A LOAD failure is not a failed decision — it wears its own
            // sentence, and carries no exception text: the raw
            // "Exception: moderation.personFlagInbox returned no data —
            // is the real engine loaded?" is a diagnostics string, not
            // UI copy.
            child: Text(
              l10n.personFlagInboxLoadFailed,
              style: const TextStyle(color: HyfaeColors.textDim, fontSize: 12),
            ),
          )
        else if (inbox.items.isEmpty)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
            child: Text(
              l10n.personFlagInboxEmpty,
              style: const TextStyle(color: HyfaeColors.textDim, fontSize: 12),
            ),
          )
        else ...<Widget>[
          for (final item in (<PersonFlagInboxItem>[
            ...inbox.items,
          ]..sort(_inboxRowOrder)))
            _FlagInboxRow(item: item),
        ],
      ],
    );
  }
}

int _inboxRowOrder(PersonFlagInboxItem a, PersonFlagInboxItem b) {
  final aResolved = a.viewerVote != null;
  final bResolved = b.viewerVote != null;
  if (aResolved != bResolved) return aResolved ? 1 : -1;
  // The backend orders by the flag axis standing (ticket 16's M3);
  // the client-side sort mirrors it for already-held rows.
  if (a.flaggingTrust != b.flaggingTrust) {
    return b.flaggingTrust.compareTo(a.flaggingTrust);
  }
  return b.createdAt.compareTo(a.createdAt);
}

class _FlagInboxRow extends ConsumerWidget {
  const _FlagInboxRow({required this.item});

  final PersonFlagInboxItem item;

  Future<void> _run(
    BuildContext context,
    WidgetRef ref,
    Future<void> Function() action,
  ) async {
    try {
      await action();
    } catch (e) {
      if (!context.mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: CopyableErrorText(
            AppLocalizations.of(
              context,
            ).personFlagInboxActionFailed(e.toString()),
          ),
        ),
      );
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final muted = ref.watch(
      mutesProvider.select(
        (AsyncValue<List<String>> state) =>
            state.value?.contains(item.subjectPubkey) ?? false,
      ),
    );
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Row(
            children: <Widget>[
              Expanded(
                child: Text(
                  '${item.value} · ${npub.shortPubkey(item.subjectPubkey)}',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(
                    color: HyfaeColors.text,
                    fontSize: 13,
                    fontWeight: FontWeight.w600,
                  ),
                ),
              ),
              if (item.blocked)
                const Icon(
                  Icons.visibility_off,
                  size: 14,
                  color: HyfaeColors.textDim,
                ),
            ],
          ),
          if (item.reason.isNotEmpty) ...<Widget>[
            const SizedBox(height: 2),
            Text(
              item.reason,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(color: HyfaeColors.textDim, fontSize: 12),
            ),
          ],
          Text(
            '${npub.shortPubkey(item.labelerPubkey)} · '
            'trust ${item.flaggerTrust.toStringAsFixed(2)}'
            ' · flagging ${item.flaggingTrust.toStringAsFixed(2)}',
            style: HyfaeText.caption.copyWith(color: HyfaeColors.textMuted),
          ),
          if (item.agreeCount > 0 || item.disagreeCount > 0) ...<Widget>[
            const SizedBox(height: 2),
            Text(
              AppLocalizations.of(
                context,
              ).personFlagInboxVoteSplit(item.agreeCount, item.disagreeCount),
              style: HyfaeText.caption.copyWith(color: HyfaeColors.textMuted),
            ),
          ],
          if (item.viewerVote != null) ...<Widget>[
            const SizedBox(height: 2),
            Text(
              item.viewerVote!
                  ? AppLocalizations.of(context).personFlagYourVoteAgree
                  : AppLocalizations.of(context).personFlagYourVoteDisagree,
              style: HyfaeText.caption.copyWith(color: HyfaeColors.textDim),
            ),
          ],
          if (item.excluded) ...<Widget>[
            const SizedBox(height: 2),
            Semantics(
              label: AppLocalizations.of(context).personFlagInboxExcluded,
              child: Text(
                AppLocalizations.of(context).personFlagInboxExcluded,
                style: HyfaeText.caption.copyWith(color: HyfaeColors.textDim),
              ),
            ),
          ],
          const SizedBox(height: 6),
          Wrap(
            spacing: 6,
            runSpacing: 4,
            children: <Widget>[
              Tooltip(
                message: item.eventId.isEmpty
                    ? AppLocalizations.of(context).personFlagAnchorMissing
                    : '',
                child: TextButton.icon(
                  onPressed: item.eventId.isEmpty
                      ? null
                      : () => _run(
                          context,
                          ref,
                          () => ref
                              .read(personFlagInboxProvider.notifier)
                              .vote(item, true),
                        ),
                  icon: const Icon(Icons.thumb_up_outlined, size: 14),
                  label: Text(
                    AppLocalizations.of(context).postFlagAgree,
                    style: HyfaeText.label,
                  ),
                ),
              ),
              Tooltip(
                message: item.eventId.isEmpty
                    ? AppLocalizations.of(context).personFlagAnchorMissing
                    : '',
                child: TextButton.icon(
                  onPressed: item.eventId.isEmpty
                      ? null
                      : () => _run(
                          context,
                          ref,
                          () => ref
                              .read(personFlagInboxProvider.notifier)
                              .vote(item, false),
                        ),
                  icon: const Icon(Icons.thumb_down_outlined, size: 14),
                  label: Text(
                    AppLocalizations.of(context).postFlagDisagree,
                    style: HyfaeText.label,
                  ),
                ),
              ),
              TextButton.icon(
                onPressed: () => _run(
                  context,
                  ref,
                  () => ref
                      .read(personFlagInboxProvider.notifier)
                      .toggleMute(item),
                ),
                icon: Icon(muted ? Icons.visibility : Icons.block, size: 14),
                label: Text(
                  muted
                      ? AppLocalizations.of(context).profileUnmute
                      : AppLocalizations.of(context).profileMute,
                  style: HyfaeText.label,
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _NotificationTile extends ConsumerWidget {
  const _NotificationTile({required this.notification});

  final AppNotification notification;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final spec = _specFor(notification, AppLocalizations.of(context), ref);
    return Container(
      // No unread fill: the screenshot pass measured what the
      // `accentGlow` band cost. Computed over `surface` it darkens the
      // row to ~#22291D, and the preview line - the notification's
      // actual CONTENT - measures below AA on it even in `textSecondary`
      // (see theme_contrast_test.dart, which prints both numbers). The
      // highlight was also the loudest thing on screen while three of
      // four rows were unread, so most of the list looked SELECTED and
      // the one read row looked disabled. Unread is still carried by
      // three signals, two of them not color: the accent icon, the bold
      // title, the trailing dot.
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Icon(
            spec.icon,
            color: notification.read ? HyfaeColors.textDim : HyfaeColors.accent,
          ),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(
                  spec.title,
                  // A READ row is past, not disabled: `textMuted` is
                  // `textTertiary`, the decoration tier the contrast
                  // test measures below 2.5:1, and rendering a whole
                  // row's title in it made the read notification look
                  // switched off (non-negotiable 3: the disabled look
                  // belongs to disabled controls).
                  style: TextStyle(
                    color: notification.read
                        ? HyfaeColors.textDim
                        : HyfaeColors.text,
                    fontWeight: notification.read
                        ? FontWeight.normal
                        : FontWeight.w600,
                  ),
                ),
                if (spec.preview != null) ...<Widget>[
                  const SizedBox(height: 2),
                  Text(
                    spec.preview!,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    // The preview IS the notification ("Two days longer
                    // than I would have guessed..."), so it is content,
                    // and content does not wear the decoration tier:
                    // the doctrine's own ledger says textTertiary is for
                    // timestamps and routing metadata, never for text a
                    // user must read. This line was in it.
                    style: const TextStyle(
                      color: HyfaeColors.textDim,
                      fontSize: 13,
                    ),
                  ),
                ],
                // The deletion ask's actions (pins-and-saves ticket 01):
                // keep or delete the pinned note the author asked to
                // remove. Rendered only for the ask type.
                if (notification.type == 'pin.deletionAsk') ...<Widget>[
                  const SizedBox(height: 4),
                  _DeletionAskActions(notification: notification),
                ],
                const SizedBox(height: 4),
                // The app's own timestamp widget, not a hand-rolled
                // formatter: `_relativeTime` here rendered `now` / `5m` /
                // `18.10.` in EVERY language, which is precisely the
                // failure relative_time.dart exists to prevent ("text
                // that no ARB key covers and no string sweep can see"),
                // and RelativeTimestamp is the seam the suite already
                // pins for exactly this claim.
                RelativeTimestamp(
                  when: DateTime.fromMillisecondsSinceEpoch(
                    notification.createdAt * 1000,
                  ),
                  style: const TextStyle(
                    color: HyfaeColors.textMuted,
                    fontSize: 11,
                  ),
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
    case 'post.replyReceived':
      return n.payload['rootId'] as String?;
    case 'post.mentioned':
    case 'post.personMentioned':
    case 'post.quoted':
    case 'post.reposted':
    case 'post.rated':
      return n.payload['postId'] as String?;
    case 'pin.deletionAsk':
      // The pinned post the ask is about (the owner's report): the row
      // must reach the post in question, not dead-end. The post may no
      // longer be held (the ask's delete branch removed it) — the
      // PostScreen's own fetch-then-render handles the empty read the
      // same way a trimmed thread link does.
      final String noteId = n.payload['noteId']?.toString() ?? '';
      return noteId.isEmpty ? null : noteId;
    case 'notice.post':
      // The backend's subscription notice (notification-forwarding, the
      // resolve-before-notify cutover): it is only emitted after the
      // referenced post passed ordinary signature, admission and module
      // ingest, so the local event exists — the row navigates exactly
      // like the ordinary post rows.
      return n.payload['postId'] as String?;
    default:
      return null;
  }
}

/// The pinned-note deletion ask's two actions (pins-and-saves
/// ticket 01): the author of a pinned note asked for deletion, the pin
/// protection held it, and the user decides keep or delete here.
/// Answering settles the ask row (the buttons retire) and marks the
/// notification read - the question is answered, the row is history.
class _DeletionAskActions extends ConsumerStatefulWidget {
  const _DeletionAskActions({required this.notification});

  final AppNotification notification;

  @override
  ConsumerState<_DeletionAskActions> createState() =>
      _DeletionAskActionsState();
}

class _DeletionAskActionsState extends ConsumerState<_DeletionAskActions> {
  bool _answering = false;
  String? _answered;

  Future<void> _answer(String answer) async {
    if (_answering || _answered != null) return;
    setState(() => _answering = true);
    try {
      await answerDeletionAsk(
        ref.read(engineProvider),
        noteId: widget.notification.payload['noteId']?.toString() ?? '',
        answer: answer,
      );
      final noteId = widget.notification.id;
      await ref
          .read(notificationCenterProvider.notifier)
          .markRead(ids: [noteId]);
      if (mounted) setState(() => _answered = answer);
    } catch (_) {
      // The ask stays pending on a failed answer; the buttons stay
      // live for a retry. Named, never silent.
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(AppLocalizations.of(context).pinDeletionAskFailed),
          ),
        );
      }
    } finally {
      if (mounted) setState(() => _answering = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    if (_answered != null) {
      return Padding(
        padding: const EdgeInsets.only(top: 6),
        child: Text(
          _answered == 'keep'
              ? l10n.pinDeletionAskKept
              : l10n.pinDeletionAskDeleted,
          style: const TextStyle(color: HyfaeColors.textDim, fontSize: 12),
        ),
      );
    }
    return Padding(
      padding: const EdgeInsets.only(top: 6),
      child: Row(
        children: <Widget>[
          TextButton(
            // The owner's second half: the row must reach the post the
            // ask is about, not only keep/delete it. The whole row is
            // tappable too; the explicit button makes it discoverable.
            onPressed: _answering
                ? null
                : () => Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      builder: (_) => PostScreen(
                        postId:
                            widget.notification.payload['noteId']?.toString() ??
                            '',
                      ),
                    ),
                  ),
            child: Text(l10n.pinDeletionAskView),
          ),
          const SizedBox(width: 8),
          TextButton(
            onPressed: _answering ? null : () => _answer('delete'),
            child: Text(l10n.pinDeletionAskDelete),
          ),
          const SizedBox(width: 8),
          FilledButton(
            onPressed: _answering ? null : () => _answer('keep'),
            child: Text(l10n.pinDeletionAskKeep),
          ),
        ],
      ),
    );
  }
}

/// One row's tap destination: a post id (String, opens the post
/// screen) or an article ref (opens the article reader — the
/// wiki.revised row's target). Null when the row is not navigable.
Object? _tapTarget(AppNotification n) {
  final String? postId = _targetPostId(n);
  if (postId != null) return postId;
  if (n.type == 'follow.received') {
    final String pubkey = n.payload['pubkey']?.toString() ?? '';
    return pubkey.isEmpty ? null : _ProfileRequestRef(pubkey);
  }
  if (n.type == 'calendar.rsvp' || n.type == 'calendar.proximity') {
    final eventId = n.payload['eventId']?.toString() ?? '';
    return eventId.isEmpty ? null : _EventRequestRef(eventId);
  }
  if (n.type == 'circle.comment' || n.type == 'circle.mentioned') {
    final circleId = n.payload['circleId']?.toString() ?? '';
    return circleId.isEmpty ? null : _CircleRequestRef(circleId);
  }
  // (wiki.revised rows no longer navigate: the wiki module is retired.)
  if (n.type == 'search.wantAnswered') {
    // The standing search want's first answer (2026-12-09): the row's
    // "who" is the answering peer, and their profile is the tap target
    // that answers "answered from whom" — the same _ProfileRequestRef
    // follow.received rides. A peer-less payload stays inert.
    final String peer = n.payload['peer']?.toString() ?? '';
    return peer.isEmpty ? null : _ProfileRequestRef(peer);
  }
  if (n.type == 'content.requestReady') {
    // ticket 21: an on-demand ask (the "ask network" button on an empty
    // profile or thread) completed — return the user to what they asked
    // for. A "replies" row's target is the thread's own post id, so it
    // rides the existing PostScreen(postId:) path exactly like
    // post.commented/mentioned/rated; "profile" needs its own ref since
    // a bare pubkey String here would collide with the post-id case.
    final String kind = n.payload['kind']?.toString() ?? '';
    final String target = n.payload['target']?.toString() ?? '';
    if (target.isEmpty) return null;
    if (kind == 'replies') return target;
    if (kind == 'profile' || kind == 'shelf') {
      return _ProfileRequestRef(target);
    }
  }
  return null;
}

_NotificationSpec _specFor(
  AppNotification n,
  AppLocalizations l10n,
  WidgetRef ref,
) {
  final p = n.payload;
  switch (n.type) {
    case 'follow.received':
      final String pubkey = p['pubkey']?.toString() ?? '';
      final String name = p['name']?.toString().trim() ?? '';
      return _NotificationSpec(
        Icons.person_add_alt_1_outlined,
        l10n.notificationsFollowReceived,
        name.isNotEmpty ? name : npub.shortPubkey(pubkey),
      );
    case 'pin.deletionAsk':
      // The asker's KIND-0 name, not a bare npub (the owner's report):
      // the profile cache is the same read every avatar-bearing surface
      // uses; a peer with no kind-0 yet falls back to the short pubkey.
      final String asker = p['author']?.toString() ?? '';
      final AuthorProfile askerProfile = asker.isEmpty
          ? const AuthorProfile(pubkey: '')
          : ref.watch(avatarAwareAuthorProvider(asker));
      final String askerName = askerProfile.name ?? npub.shortPubkey(asker);
      return _NotificationSpec(
        Icons.bookmark_border,
        l10n.pinDeletionAskTitle(askerName),
        null,
      );
    case 'dm.message.received':
      return _NotificationSpec(
        Icons.chat_bubble_outline,
        l10n.notificationsDmTitle,
        p['content'] as String?,
      );
    case 'post.commented':
      return _NotificationSpec(
        Icons.comment_outlined,
        l10n.notificationsCommentOnYourPost,
        p['excerpt'] as String?,
      );
    case 'post.replyReceived':
      return _NotificationSpec(
        Icons.reply_outlined,
        l10n.notificationsReplyToYourComment,
        p['excerpt'] as String?,
      );
    case 'post.quoted':
      final by = npub.shortPubkey((p['by'] as String?) ?? '');
      return _NotificationSpec(
        Icons.format_quote_outlined,
        l10n.notificationsPostQuoted,
        '$by: ${p['excerpt'] ?? ''}',
      );
    case 'post.reposted':
      return _NotificationSpec(
        Icons.repeat_outlined,
        l10n.notificationsPostReposted,
        npub.shortPubkey((p['by'] as String?) ?? ''),
      );
    case 'post.rated':
      final q = (p['quality'] as num?)?.toDouble();
      return _NotificationSpec(
        Icons.star_outline,
        l10n.notificationsRatingOnYourPost,
        // The stored quality is a 0-1 fraction (the API clamps it);
        // percentages keep the row honest about the scale, and the
        // explicit locale keeps '0.8' from rendering '0,8' on a cs
        // device while the surrounding sentence is English.
        q == null ? null : l10n.notificationsQuality((q * 100).round()),
      );
    case 'post.mentioned':
      // The payload keys live on the backend's shelf-mentions ticket 04
      // notification: postId is the mentioning post, by/excerpt/onPostId
      // frame who said what about which of your posts.
      final by = (p['by'] as String?) ?? 'someone';
      // The app's own identity shortening, not a hex slice: the feed,
      // profile and thread all render `npub15sc…44pm`, while
      // `by.substring(0, 8)` rendered `a4311d4f` — raw hex reads as a
      // glitch and matches nothing else the reader sees. `shortPubkey`
      // handles both spellings (hex and already-encoded npub).
      final byShort = npub.shortPubkey(by);
      return _NotificationSpec(
        Icons.link_outlined,
        l10n.notificationsPostMentionsYours,
        '$byShort: ${p['excerpt'] ?? ''}',
      );
    case 'post.personMentioned':
      final by = (p['by'] as String?) ?? 'someone';
      final byShort = npub.shortPubkey(by);
      return _NotificationSpec(
        Icons.alternate_email,
        l10n.notificationsPersonMentionsYou,
        '$byShort: ${p['excerpt'] ?? ''}',
      );
    case 'merge.request.received':
      return _NotificationSpec(
        Icons.call_merge,
        l10n.notificationsWikiMergeRequest,
        null,
      );
    case 'notice.post':
      // The subscription notice (notification-forwarding): emitted only
      // after the referenced post passed ordinary ingest, so the row
      // navigates to held content (see _targetPostId's notice.post case).
      return _NotificationSpec(
        Icons.subscriptions_outlined,
        l10n.notificationsSubscriptionPost,
        null,
      );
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
    case 'content.requestReady':
      // ticket 21: the completion half of the "ask network" button — an
      // on-demand profile/thread backfill the reader explicitly
      // requested has landed.
      final kind = p['kind']?.toString() ?? '';
      final queryId = p['queryId']?.toString() ?? '';
      return _NotificationSpec(
        kind == 'shelf'
            ? Icons.history_edu_outlined
            : kind == 'profile'
            ? Icons.person_search
            : Icons.forum_outlined,
        kind == 'shelf'
            ? l10n.notificationsShelfReady
            : kind == 'profile'
            ? l10n.notificationsProfileReady
            : l10n.notificationsRepliesReady,
        queryId.isEmpty ? null : l10n.notificationsReadyQuery(queryId),
      );
    case 'search.wantAnswered':
      // The standing search want's first answer (the search-answer
      // notification, 2026-12-09): a peer's FIRST Have against one of
      // the user's standing search wants. The title names the ask (the
      // query text the want carried), the preview names the answering
      // peer — the same short-npub rendering every other surface uses.
      final String query = p['query']?.toString() ?? '';
      final String peer = p['peer']?.toString() ?? '';
      return _NotificationSpec(
        Icons.travel_explore,
        query.isNotEmpty
            ? l10n.notificationsSearchAnswered(query)
            : l10n.notificationsSearchAnsweredGeneric,
        peer.isEmpty ? null : npub.shortPubkey(peer),
      );
    case 'circle.comment':
      return _NotificationSpec(
        Icons.chat_bubble_outline,
        l10n.circlesNotificationComment(p['circleName']?.toString() ?? ''),
        p['excerpt']?.toString(),
      );
    case 'circle.mentioned':
      return _NotificationSpec(
        Icons.alternate_email,
        l10n.circlesNotificationMention(p['circleName']?.toString() ?? ''),
        p['excerpt']?.toString(),
      );
    case 'calendar.proximity':
      final meters = (p['distanceMeters'] as num?)?.toInt() ?? 0;
      final alertName = p['alertName']?.toString() ?? '';
      final title = p['title']?.toString() ?? '';
      return _NotificationSpec(
        Icons.near_me_outlined,
        l10n.notificationsEventNearby,
        [
          if (title.isNotEmpty) title,
          if (alertName.isNotEmpty) alertName,
          if (meters > 0)
            meters >= 1000
                ? '${(meters / 1000).toStringAsFixed(1)} km'
                : '$meters m',
        ].join(' · '),
      );
    case 'calendar.rsvp':
      final status = p['status']?.toString() ?? '';
      return _NotificationSpec(
        status == 'accepted' ? Icons.event_available : Icons.event,
        switch (status) {
          'accepted' => l10n.notificationsEventAccepted,
          'tentative' => l10n.notificationsEventTentative,
          'declined' => l10n.notificationsEventDeclined,
          _ => l10n.notificationsEventTentative,
        },
        p['title'] as String?,
      );
    case 'impact.adopted':
      final count = (p['trustedAdopters'] as num?)?.toInt() ?? 0;
      return _NotificationSpec(
        Icons.groups_outlined,
        l10n.notificationsImpactAdopted,
        count > 0 ? l10n.notificationsImpactAdopters(count) : null,
      );
    case 'contribution.served':
      // media-webrtc ticket 10: the resource-serving digest line —
      // both directions, counts only, no per-peer names. The payload
      // is local presentation data, never a public score.
      return _NotificationSpec(
        Icons.volunteer_activism,
        l10n.notificationsContributionServed,
        l10n.notificationsContributionServedLine(
          (p['servedPeers'] as num?)?.toInt() ?? 0,
          (p['servedItems'] as num?)?.toInt() ?? 0,
          (p['servedByPeers'] as num?)?.toInt() ?? 0,
          (p['servedByItems'] as num?)?.toInt() ?? 0,
        ),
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
      return _NotificationSpec(
        Icons.notifications_none,
        '${n.module}.${n.type}',
        null,
      );
  }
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
              // The message is the reason this state exists - an empty
              // state explains, an error state tells you what broke - so
              // it is content, not decoration, and the tier that measures
              // ~2.4:1 (textMuted == textTertiary) is the ledger's own
              // "never for anything a user must READ". The icon above it
              // stays dim: it repeats the words and carries no meaning on
              // its own.
              style: const TextStyle(color: HyfaeColors.textDim),
            ),
          ],
        ),
      ),
    );
  }
}
