import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/notice_subscriptions_provider.dart';
import '../../shared/providers/pinned_tags_provider.dart';
import '../../shared/providers/tag_counts_provider.dart';
import '../../shared/l10n/relative_time.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/widgets/fetch_plan_chip.dart';
import 'twitter_feed_screen.dart';
import 'twitter_post_screen.dart';

/// The tags screen (ui-redesign, grilling settled 2026-11-19; the
/// subscription-home verdict settled 2026-11-20): the drawer's Tags
/// section opens here. Tags are this network's subreddits - the census
/// over held posts, most-used first, blocked rows struck - and a tap
/// opens that tag's feed slice (the search screen's push-the-feed
/// pattern: a tag feed is a slice of the feed screen, not its own
/// route).
///
/// This is the durable subscription home (the sweep's grilling Q1):
/// notice subscriptions render in the same inventory the census feeds -
/// a tag subscribed for notices but holding no posts yet still gets its
/// row - and every subscription row carries its relay-fetch plan
/// (notify-only vs fetch-everything) as the third subscribe effect's
/// labeled state. Watched threads render in their own section: a
/// subscription visible only on the surface that created it is the
/// "really hidden" problem the grilling was settled against.
class TagsScreen extends ConsumerWidget {
  const TagsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final counts = ref.watch(tagCountsProvider(''));
    return Scaffold(
      backgroundColor: HyfaeTokens.surface,
      appBar: AppBar(
        backgroundColor: HyfaeTokens.surface,
        title: Text(l10n.drawerTags, style: HyfaeText.title),
      ),
      body: counts.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => Center(
          child: Padding(
            padding: const EdgeInsets.all(HyfaeTokens.space4),
            child: Text(
              l10n.evidencePickerLoadFailed('$error'),
              style: const TextStyle(
                color: HyfaeColors.textMuted,
                fontSize: 13,
              ),
            ),
          ),
        ),
        data: (rows) {
          // The subscription home (the sweep's grilling Q1/Q4/Q8): the
          // census gains subscription state - subscribed rows lead,
          // every row carries the subscribe toggle, the relay-fetch
          // plan, the qualitative new-since line, and the
          // provenance-labeled held count. Notice-only subscriptions
          // (tags the node hears about but holds no posts for) merge
          // into the same inventory rather than vanishing.
          final visible = rows
              .where((TagCountView row) => !row.blocked)
              .toList(growable: false);
          final pinned = ref.watch(pinnedTagsProvider);
          final newest = ref.watch(tagNewestProvider);
          final noticeRows =
              ref.watch(noticeSubscriptionsProvider).value ??
              const <NoticeSubscriptionRow>[];
          final watchedThreads = noticeRows
              .where((NoticeSubscriptionRow row) => row.kind == 'thread')
              .toList(growable: false);
          final noticeTagValues = noticeRows
              .where(
                (NoticeSubscriptionRow row) => row.kind == 'exact-tag-notice',
              )
              .map((NoticeSubscriptionRow row) => row.value)
              .toSet();
          final Map<String, NoticeSubscriptionRow> plansByTag =
              <String, NoticeSubscriptionRow>{
                for (final NoticeSubscriptionRow row in noticeRows)
                  if (row.kind == 'exact-tag-notice') row.value: row,
              };
          final censusTags = visible.map((TagCountView row) => row.tag).toSet();
          // Notice subscriptions to tags the census does not know: the
          // subscription exists, so the home must list it.
          final noticeOnlyTags = noticeTagValues
              .where((String tag) => !censusTags.contains(tag))
              .map((String tag) => TagCountView(tag: tag, count: 0))
              .toList(growable: false);
          final merged = <TagCountView>[...visible, ...noticeOnlyTags];
          bool isSubscribed(TagCountView row) =>
              pinned.contains(row.tag) || noticeTagValues.contains(row.tag);
          final subscribed = merged.where(isSubscribed).toList(growable: false);
          final rest = merged
              .where((TagCountView row) => !isSubscribed(row))
              .toList(growable: false);
          if (merged.isEmpty && watchedThreads.isEmpty) {
            return Center(
              child: Padding(
                padding: const EdgeInsets.all(HyfaeTokens.space4),
                child: Text(
                  l10n.tagsScreenEmpty,
                  textAlign: TextAlign.center,
                  style: const TextStyle(
                    color: HyfaeColors.textMuted,
                    fontSize: 13,
                  ),
                ),
              ),
            );
          }
          return RefreshIndicator(
            onRefresh: () async {
              ref.invalidate(tagCountsProvider(''));
              ref.invalidate(tagNewestProvider);
              ref.invalidate(noticeSubscriptionsProvider);
            },
            child: ListView(
              children: <Widget>[
                if (subscribed.isNotEmpty) ...<Widget>[
                  _sectionHeader(l10n.tagsSubscribedSection),
                  for (final TagCountView row in subscribed)
                    _SubscriptionRow(
                      row: row,
                      pinned: pinned.contains(row.tag),
                      plan: plansByTag[row.tag],
                      newest: newest.value?[row.tag] ?? 0,
                    ),
                  const Divider(height: 1),
                ],
                if (watchedThreads.isNotEmpty) ...<Widget>[
                  _sectionHeader(l10n.tagsWatchedThreadsSection),
                  for (final NoticeSubscriptionRow row in watchedThreads)
                    _WatchedThreadRow(row: row),
                  const Divider(height: 1),
                ],
                _sectionHeader(l10n.tagsAllSection),
                for (final TagCountView row in rest)
                  _SubscriptionRow(
                    row: row,
                    pinned: false,
                    plan: null,
                    newest: newest.value?[row.tag] ?? 0,
                  ),
              ],
            ),
          );
        },
      ),
    );
  }
}

Widget _sectionHeader(String text) {
  return Padding(
    padding: const EdgeInsets.fromLTRB(
      HyfaeTokens.space4,
      HyfaeTokens.space2,
      HyfaeTokens.space4,
      HyfaeTokens.space1,
    ),
    child: Text(
      text,
      style: const TextStyle(color: HyfaeTokens.textSecondary, fontSize: 12),
    ),
  );
}

/// One subscription-home row (the sweep's grilling Q2/Q3/Q5/Q8): the
/// tag, the subscribe toggle (whose feedback names the three effects),
/// the relay-fetch plan chip, the qualitative new-since line against
/// the tag's last visit, and the provenance-labeled held count. The row
/// title is the tap target for the tag's feed slice.
class _SubscriptionRow extends ConsumerWidget {
  const _SubscriptionRow({
    required this.row,
    required this.pinned,
    required this.plan,
    required this.newest,
  });

  final TagCountView row;

  /// The content interest (the inventory and Home effects). A row can
  /// carry a notice plan without it - a tag subscribed for notices but
  /// holding nothing the census knows - and the toggle then handles
  /// exactly the legs that exist.
  final bool pinned;

  /// The tag's relay-fetch plan, null when the tag has no notice
  /// subscription (and then no chip renders: no plan, no state to show).
  final NoticeSubscriptionRow? plan;
  final int newest;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final int lastVisited =
        ref.watch(tagLastVisitedProvider(row.tag)).value ?? 0;
    // The qualitative new state (the sweep's Q3/Q9): the newest held
    // post newer than the last visit - "new posts since <date>", the
    // local pool only. No numeric unread: the impression seam is the
    // prerequisite and it does not exist yet.
    final String? newLine = newest > lastVisited && lastVisited > 0
        ? l10n.tagsNewSince(
            formatRelativeCompact(
              DateTime.fromMillisecondsSinceEpoch(lastVisited * 1000),
              languageCode: Localizations.localeOf(context).languageCode,
            ),
          )
        : null;
    final bool subscribed = pinned || plan != null;
    return ListTile(
      leading: const Icon(Icons.tag, color: HyfaeColors.textMuted),
      title: Text(
        row.displayTag ?? '#${row.tag}',
        style: const TextStyle(color: HyfaeColors.text, fontSize: 14),
      ),
      subtitle: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          if (plan != null)
            FetchPlanChip(
              notifyOnly: plan!.notifyOnly,
              onToggle: () => toggleFetchPlan(
                ref: ref,
                context: context,
                subject: noticeSubjectTag,
                value: row.tag,
                currentNotifyOnly: plan!.notifyOnly,
              ),
            ),
          if (newLine != null)
            Text(
              newLine,
              style: const TextStyle(color: HyfaeTokens.accent, fontSize: 12),
            ),
        ],
      ),
      trailing: Row(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          // The provenance label (the sweep's Q8): the count says HELD
          // - this node's own store - never a global trending score.
          Text(
            l10n.tagHeldPosts(row.count),
            style: const TextStyle(
              color: HyfaeTokens.textSecondary,
              fontSize: 12,
            ),
          ),
          IconButton(
            tooltip: subscribed
                ? l10n.tagsUnsubscribeTooltip
                : l10n.tagsSubscribeTooltip,
            icon: Icon(
              subscribed ? Icons.bookmark : Icons.bookmark_border,
              color: subscribed ? HyfaeColors.accent : HyfaeColors.textMuted,
            ),
            onPressed: () async {
              final AppLocalizations l10n = AppLocalizations.of(context);
              final ScaffoldMessengerState messenger = ScaffoldMessenger.of(
                context,
              );
              bool ok;
              final bool noticeOnlyUnsubscribe = !pinned && plan != null;
              if (subscribed) {
                if (pinned) {
                  ok = await ref
                      .read(pinnedTagsProvider.notifier)
                      .unpinTag(row.tag);
                } else {
                  // Notice-only: the content interest does not exist,
                  // so only the plan leg is released.
                  ok = await ref
                      .read(noticeSubscriptionsProvider.notifier)
                      .remove(subject: noticeSubjectTag, value: row.tag);
                }
                if (!context.mounted) return;
                messenger.showSnackBar(
                  SnackBar(
                    content: Text(
                      ok
                          ? (noticeOnlyUnsubscribe
                                ? l10n.tagsNoticeOnlyUnsubscribed
                                : l10n.tagsUnsubscribedEffects)
                          : l10n.tagsUnsubscribeFailed,
                    ),
                  ),
                );
              } else {
                ok = await ref
                    .read(pinnedTagsProvider.notifier)
                    .pinTag(row.tag);
                if (!context.mounted) return;
                // The three labeled effects (the sweep's Q2): the
                // snackbar says exactly what the action fired - the
                // inventory, Home, and the relay plan - and a failed
                // subscribe must not read as delivered.
                messenger.showSnackBar(
                  SnackBar(
                    content: Text(
                      ok
                          ? l10n.tagsSubscribedEffects
                          : l10n.tagsSubscribeFailed,
                    ),
                  ),
                );
              }
            },
          ),
        ],
      ),
      onTap: () {
        Navigator.of(context).push(
          MaterialPageRoute<void>(
            builder: (_) => TwitterFeedScreen(initialTag: row.tag),
            settings: const RouteSettings(name: 'tag-slice'),
          ),
        );
      },
    );
  }
}

/// One watched-thread row in the subscription home: the thread's root
/// post as the label (resolved from the node's own store; the honest
/// "not held" line when it is not), the same relay-fetch plan chip the
/// tag rows carry, and a tap that opens the thread itself. Unwatching
/// happens on the thread, where the watch was made - the home lists
/// state, it does not scatter a second unsubscribe control per surface.
class _WatchedThreadRow extends ConsumerWidget {
  const _WatchedThreadRow({required this.row});

  final NoticeSubscriptionRow row;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final String? label = ref.watch(threadRootLabelProvider(row.value)).value;
    return ListTile(
      leading: const Icon(Icons.forum_outlined, color: HyfaeColors.textMuted),
      title: Text(
        // Loading and not-held share the one honest line: a label that
        // has not resolved yet must not borrow a post's words it has
        // not read.
        label == null || label.isEmpty ? l10n.tagsThreadRootNotHeld : label,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: const TextStyle(color: HyfaeColors.text, fontSize: 14),
      ),
      trailing: FetchPlanChip(
        notifyOnly: row.notifyOnly,
        onToggle: () => toggleFetchPlan(
          ref: ref,
          context: context,
          subject: noticeSubjectThread,
          value: row.value,
          currentNotifyOnly: row.notifyOnly,
        ),
      ),
      onTap: () {
        Navigator.of(context).push(
          MaterialPageRoute<void>(
            builder: (_) => TwitterPostScreen(postId: row.value),
            settings: const RouteSettings(name: 'thread'),
          ),
        );
      },
    );
  }
}
