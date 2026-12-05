import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/blocked_tags_provider.dart';
import '../../shared/providers/notice_subscriptions_provider.dart';
import '../../shared/providers/pinned_tags_provider.dart';
import '../../shared/providers/tag_aggregates_provider.dart';
import '../../shared/providers/tag_counts_provider.dart';
import '../../shared/l10n/relative_time.dart';
import '../../shared/theme/app_theme.dart';
import 'feed_screen.dart';
import 'post_screen.dart';
import 'widgets/aggregate_editor.dart';
import 'widgets/tag_alias_sheet.dart';
import 'widgets/tag_browser_sheet.dart';

/// The tags screen (ui-redesign, grilling settled 2026-11-19; the
/// subscription-home verdict settled 2026-11-20; the consolidation
/// settled 2026-12-05): the drawer's Tags section opens here. Tags are
/// this network's subreddits - the census over held posts, most-used
/// first, blocked rows struck - and a tap opens that tag's feed slice
/// (the search screen's push-the-feed pattern: a tag feed is a slice of
/// the feed screen, not its own route).
///
/// This is the durable subscription home (the sweep's grilling Q1):
/// notice subscriptions render in the same inventory the census feeds -
/// a tag subscribed for notices but holding no posts yet still gets its
/// row - and every subscription row carries its relay-fetch plan
/// (notify-only vs fetch-everything). Watched threads render in their
/// own section: a subscription visible only on the surface that created
/// it is the "really hidden" problem the grilling was settled against.
///
/// The subscriptions SHEET retired into this screen (the owner's
/// duplicate-UI report: two surfaces doing similar things, the
/// subscriptions one the better): the aggregates section (create /
/// edit / delete through the shared editor), the browse-tags door, the
/// alias catalogue entry, and the per-row menu (open / aliases / unpin
/// / block) all live here now, alongside the richer rows this screen
/// already had. One surface, one job.
class TagsScreen extends ConsumerWidget {
  const TagsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final counts = ref.watch(tagCountsProvider(''));
    // The aggregates (the subscriptions sheet's section, retired into
    // this screen): named multi-tag bundles, listed under their own
    // header with the create button, edited/deleted per row.
    final List<TagAggregate> aggregates = ref.watch(tagAggregatesProvider);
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
              .where((NoticeSubscriptionRow row) => row.kind == 'thread-content')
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
          // Pinned tags the census holds nothing for ride the same rule
          // (the subscriptions sheet built its rows from the pin list
          // directly; a pinned tag with zero held posts must still get
          // its row here — the subscription exists, the inventory lists
          // it).
          final pinnedOnlyTags = pinned
              .where((String tag) => !censusTags.contains(tag))
              .where((String tag) => !noticeTagValues.contains(tag))
              .map((String tag) => TagCountView(tag: tag, count: 0))
              .toList(growable: false);
          final merged = <TagCountView>[
            ...visible,
            ...noticeOnlyTags,
            ...pinnedOnlyTags,
          ];
          bool isSubscribed(TagCountView row) =>
              pinned.contains(row.tag) || noticeTagValues.contains(row.tag);
          final subscribed = merged.where(isSubscribed).toList(growable: false);
          final rest = merged
              .where((TagCountView row) => !isSubscribed(row))
              .toList(growable: false);
          // Empty means nothing to manage, not just an empty census:
          // pinned rows and the aggregates section live here even when
          // the census answers nothing (a pinned tag holds no posts yet
          // still gets its row, and the aggregates editor is this
          // screen's own furniture). The census-only check once sent a
          // reader with pinned tags to a "no tags held yet" screen.
          if (merged.isEmpty &&
              watchedThreads.isEmpty &&
              pinned.isEmpty &&
              aggregates.isEmpty) {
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
                const Divider(height: 1),

                // Aggregates (the subscriptions sheet's section,
                // retired into this screen): named multi-tag bundles
                // with their create/edit/delete controls. Open routes
                // the aggregate's slice through the feed screen; the
                // browse-tags door next to the create button is the
                // sheet's add-a-new-tag entrance.
                Padding(
                  padding: const EdgeInsets.fromLTRB(
                    HyfaeTokens.space4,
                    HyfaeTokens.space2,
                    HyfaeTokens.space4,
                    HyfaeTokens.space1,
                  ),
                  child: Row(
                    children: <Widget>[
                      Expanded(
                        child: Text(
                          l10n.subscriptionsAggregatesHeader,
                          style: const TextStyle(
                            color: HyfaeTokens.textSecondary,
                            fontSize: 12,
                          ),
                        ),
                      ),
                      TextButton.icon(
                        onPressed: () =>
                            showAggregateEditor(context, ref, l10n),
                        icon: const Icon(Icons.add, size: 14),
                        label: Text(l10n.subscriptionsNewAggregate),
                      ),
                      TextButton.icon(
                        onPressed: () async {
                          await showModalBottomSheet<void>(
                            context: context,
                            backgroundColor: HyfaeTokens.surface,
                            isScrollControlled: true,
                            shape: const RoundedRectangleBorder(
                              borderRadius: BorderRadius.vertical(
                                top: Radius.circular(HyfaeTokens.radiusLg),
                              ),
                            ),
                            builder: (_) => TagBrowserSheet(
                              onPin: (tag) => ref
                                  .read(pinnedTagsProvider.notifier)
                                  .pinTag(tag),
                              onUnpin: (tag) => ref
                                  .read(pinnedTagsProvider.notifier)
                                  .unpinTag(tag),
                              onBlock: (tag) {
                                ref
                                    .read(pinnedTagsProvider.notifier)
                                    .unpinTag(tag);
                                ref
                                    .read(blockedTagsProvider.notifier)
                                    .blockTag(tag);
                              },
                              onUnblock: (tag) => ref
                                  .read(blockedTagsProvider.notifier)
                                  .unblockTag(tag),
                            ),
                          );
                          ref.invalidate(pinnedTagsProvider);
                          ref.invalidate(tagCountsProvider(''));
                          ref.invalidate(tagAggregatesProvider);
                        },
                        icon: const Icon(Icons.travel_explore, size: 14),
                        label: Text(l10n.subscriptionsBrowseTags),
                      ),
                    ],
                  ),
                ),
                if (aggregates.isEmpty)
                  Padding(
                    padding: const EdgeInsets.fromLTRB(
                      HyfaeTokens.space4,
                      0,
                      HyfaeTokens.space4,
                      HyfaeTokens.space2,
                    ),
                    child: Text(
                      l10n.subscriptionsAggregatesEmptyHint,
                      style: HyfaeText.caption,
                    ),
                  ),
                for (final TagAggregate aggregate in aggregates)
                  _AggregateRow(aggregate: aggregate),

                // The alias catalogue (the sheet's ordinary list
                // entry): reachable even when the user only wants to
                // see or consolidate spelling variants.
                ListTile(
                  leading: const Icon(
                    Icons.alt_route,
                    color: HyfaeTokens.textSecondary,
                  ),
                  title: Text(l10n.tagAliasAllTitle, style: HyfaeText.body),
                  trailing: const Icon(Icons.chevron_right),
                  onTap: () => TagAliasSheet.show(context, seedTag: ''),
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
          // The per-row "Subscribed" state label went with the sections
          // change: every row carrying a plan now sits inside the
          // Subscribed section whose header already names the state, so
          // the label repeated the header on every row (the live review's
          // triple-'Subscribed' screen). The row keeps only the
          // differentiating line: the qualitative new-since count.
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
          // The per-row menu (the subscriptions sheet's trailing menu,
          // retired into this screen): aliases, unpin, block — the
          // "right click settings per tag" ask, without scattering
          // more visible icons onto every row. The subscribe toggle
          // next to it stays the primary control.
          PopupMenuButton<String>(
            tooltip: l10n.subscriptionsTagSettingsTooltip,
            icon: const Icon(
              Icons.more_vert,
              size: 18,
              color: HyfaeTokens.textSecondary,
            ),
            onSelected: (String action) async {
              switch (action) {
                case 'aliases':
                  TagAliasSheet.show(context, seedTag: row.tag);
                case 'unpin':
                  await ref
                      .read(pinnedTagsProvider.notifier)
                      .unpinTag(row.tag);
                case 'block':
                  final bool? confirmed = await showDialog<bool>(
                    context: context,
                    builder: (BuildContext dialogContext) => AlertDialog(
                      title: Text(
                        l10n.subscriptionsBlockConfirmTitle(row.tag),
                      ),
                      content: Text(l10n.subscriptionsBlockConfirmBody),
                      actions: <Widget>[
                        TextButton(
                          onPressed: () =>
                              Navigator.of(dialogContext).pop(false),
                          child: Text(l10n.subscriptionsCancel),
                        ),
                        FilledButton(
                          onPressed: () =>
                              Navigator.of(dialogContext).pop(true),
                          child: Text(l10n.subscriptionsBlock),
                        ),
                      ],
                    ),
                  );
                  if (confirmed != true || !context.mounted) return;
                  final bool ok = await ref
                      .read(blockedTagsProvider.notifier)
                      .blockTag(row.tag);
                  if (ok) {
                    await ref
                        .read(pinnedTagsProvider.notifier)
                        .unpinTag(row.tag);
                  }
                  if (!context.mounted) return;
                  ScaffoldMessenger.of(context).showSnackBar(
                    SnackBar(
                      content: Text(
                        ok ? l10n.blockTagBlocked(row.tag) : l10n.feedBlockTagFailed,
                      ),
                    ),
                  );
              }
            },
            itemBuilder: (BuildContext context) => <PopupMenuEntry<String>>[
              PopupMenuItem<String>(
                value: 'aliases',
                child: Text(l10n.tagAliasManageEntry),
              ),
              if (pinned)
                PopupMenuItem<String>(
                  value: 'unpin',
                  child: Text(l10n.subscriptionsUnpin),
                ),
              PopupMenuItem<String>(
                value: 'block',
                child: Text(l10n.subscriptionsBlock),
              ),
            ],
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
            builder: (_) => FeedScreen(initialTag: row.tag),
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
      trailing: const Icon(Icons.chevron_right, color: HyfaeColors.textMuted),
      onTap: () {
        Navigator.of(context).push(
          MaterialPageRoute<void>(
            builder: (_) => PostScreen(postId: row.value),
            settings: const RouteSettings(name: 'thread'),
          ),
        );
      },
    );
  }
}

/// One aggregate row (the subscriptions sheet's row, retired into this
/// screen): the bundle's name and member list, with open / edit /
/// delete behind the trailing menu. Open routes the aggregate's slice
/// back through the host — the sheet's contract kept by pushing the
/// feed screen with the aggregate key directly.
class _AggregateRow extends ConsumerWidget {
  const _AggregateRow({required this.aggregate});

  final TagAggregate aggregate;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return ListTile(
      dense: true,
      visualDensity: VisualDensity.compact,
      leading: const Icon(
        Icons.workspaces_outline,
        size: 16,
        color: HyfaeColors.accent,
      ),
      title: Text(aggregate.name, style: HyfaeText.body),
      subtitle: Text(
        aggregate.tags.map((String t) => '#$t').join(' '),
        style: HyfaeText.caption,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
      ),
      trailing: PopupMenuButton<String>(
        tooltip: l10n.subscriptionsTagSettingsTooltip,
        icon: const Icon(
          Icons.more_vert,
          size: 18,
          color: HyfaeTokens.textSecondary,
        ),
        onSelected: (String action) {
          switch (action) {
            case 'open':
              _openAggregate(context);
            case 'edit':
              showAggregateEditor(context, ref, l10n, existing: aggregate);
            case 'delete':
              ref.read(tagAggregatesProvider.notifier).delete(aggregate.id);
          }
        },
        itemBuilder: (BuildContext context) => <PopupMenuEntry<String>>[
          PopupMenuItem<String>(
            value: 'open',
            child: Text(l10n.subscriptionsOpenTag),
          ),
          PopupMenuItem<String>(
            value: 'edit',
            child: Text(l10n.subscriptionsEditAggregate),
          ),
          PopupMenuItem<String>(
            value: 'delete',
            child: Text(l10n.subscriptionsDeleteAggregate),
          ),
        ],
      ),
      onTap: () => _openAggregate(context),
    );
  }

  void _openAggregate(BuildContext context) {
    if (aggregate.tags.isEmpty) return;
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => FeedScreen(
          initialAggregate: aggregate,
        ),
        settings: const RouteSettings(name: 'tag-slice'),
      ),
    );
  }
}
