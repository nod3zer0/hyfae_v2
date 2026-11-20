import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/pinned_tags_provider.dart';
import '../../shared/providers/tag_counts_provider.dart';
import '../../shared/l10n/relative_time.dart';
import '../../shared/theme/app_theme.dart';
import 'twitter_feed_screen.dart';

/// The tags screen (ui-redesign, grilling settled 2026-11-19): the
/// drawer's Tags section opens here. Tags are this network's
/// subreddits - the census over held posts, most-used first, blocked
/// rows struck - and a tap opens that tag's feed slice (the search
/// screen's push-the-feed pattern: a tag feed is a slice of the feed
/// screen, not its own route).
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
          // every row carries the subscribe toggle, the qualitative
          // new-since line, and the provenance-labeled held count.
          final visible = rows
              .where((TagCountView row) => !row.blocked)
              .toList(growable: false);
          if (visible.isEmpty) {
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
          final pinned = ref.watch(pinnedTagsProvider);
          final newest = ref.watch(tagNewestProvider);
          final subscribed = visible
              .where((TagCountView row) => pinned.contains(row.tag))
              .toList(growable: false);
          final rest = visible
              .where((TagCountView row) => !pinned.contains(row.tag))
              .toList(growable: false);
          return RefreshIndicator(
            onRefresh: () async {
              ref.invalidate(tagCountsProvider(''));
              ref.invalidate(tagNewestProvider);
            },
            child: ListView(
              children: <Widget>[
                if (subscribed.isNotEmpty) ...<Widget>[
                  Padding(
                    padding: const EdgeInsets.fromLTRB(
                      HyfaeTokens.space4,
                      HyfaeTokens.space2,
                      HyfaeTokens.space4,
                      HyfaeTokens.space1,
                    ),
                    child: Text(
                      l10n.tagsSubscribedSection,
                      style: const TextStyle(
                        color: HyfaeTokens.textSecondary,
                        fontSize: 12,
                      ),
                    ),
                  ),
                  for (final TagCountView row in subscribed)
                    _SubscriptionRow(
                      row: row,
                      subscribed: true,
                      newest: newest.value?[row.tag] ?? 0,
                    ),
                  const Divider(height: 1),
                ],
                Padding(
                  padding: const EdgeInsets.fromLTRB(
                    HyfaeTokens.space4,
                    HyfaeTokens.space2,
                    HyfaeTokens.space4,
                    HyfaeTokens.space1,
                  ),
                  child: Text(
                    l10n.tagsAllSection,
                    style: const TextStyle(
                      color: HyfaeTokens.textSecondary,
                      fontSize: 12,
                    ),
                  ),
                ),
                for (final TagCountView row in rest)
                  _SubscriptionRow(
                    row: row,
                    subscribed: false,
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

/// One subscription-home row (the sweep's grilling Q2/Q3/Q5/Q8): the
/// tag, the subscribe toggle (whose feedback names the three effects),
/// the qualitative new-since line against the tag's last visit, and
/// the provenance-labeled held count. The row title is the tap target
/// for the tag's feed slice.
class _SubscriptionRow extends ConsumerWidget {
  const _SubscriptionRow({
    required this.row,
    required this.subscribed,
    required this.newest,
  });

  final TagCountView row;
  final bool subscribed;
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
    return ListTile(
      leading: const Icon(Icons.tag, color: HyfaeColors.textMuted),
      title: Text(
        row.displayTag ?? '#${row.tag}',
        style: const TextStyle(color: HyfaeColors.text, fontSize: 14),
      ),
      subtitle: newLine == null
          ? null
          : Text(
              newLine,
              style: const TextStyle(color: HyfaeTokens.accent, fontSize: 12),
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
              if (subscribed) {
                await ref.read(pinnedTagsProvider.notifier).unpinTag(row.tag);
              } else {
                await ref.read(pinnedTagsProvider.notifier).pinTag(row.tag);
              }
              if (context.mounted) {
                // The three labeled effects (the sweep's Q2): the
                // snackbar says exactly what the action fired - the
                // inventory, Home, and the relay plan.
                ScaffoldMessenger.of(context).showSnackBar(
                  SnackBar(
                    content: Text(
                      subscribed
                          ? l10n.tagsUnsubscribedEffects
                          : l10n.tagsSubscribedEffects,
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
