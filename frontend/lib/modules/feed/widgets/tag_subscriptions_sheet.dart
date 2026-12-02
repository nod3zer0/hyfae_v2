import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/providers/blocked_tags_provider.dart';
import '../../../shared/providers/notice_subscriptions_provider.dart';
import '../../../shared/providers/pinned_tags_provider.dart';
import '../../../shared/providers/tag_aggregates_provider.dart';
import '../../../shared/providers/tag_counts_provider.dart';
import '../../../shared/providers/tag_visit_provider.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../shared/widgets/fetch_plan_chip.dart';
import 'tag_browser_sheet.dart';
import 'tag_alias_sheet.dart';

/// The subscriptions management surface (pinned-tags overhaul ticket
/// 11, change A): the one place every subscribed tag and aggregate is
/// LISTED — what the user asked for with "easily see what we are
/// subscribed to". Each row carries the tag's held count and the
/// new-content dot (census count differs from the last-visit count);
/// per-row actions live behind the trailing menu (the "right click
/// settings per tag" ask — long-press on touch, the same handler).
/// The aggregate editor lives here too: create, rename, edit members,
/// delete.
class TagSubscriptionsSheet extends ConsumerStatefulWidget {
  const TagSubscriptionsSheet({
    super.key,
    required this.onOpenTag,
    required this.onOpenAggregate,
    this.onOpenAll,
    this.onManageAliases,
  });

  /// Opens the tag's slice in the host feed screen.
  final ValueChanged<String> onOpenTag;

  /// Opens the aggregate's slice in the host feed screen.
  final ValueChanged<TagAggregate> onOpenAggregate;

  /// The Home slice's entry point (null where the host did not wire
  /// it — the sheet is also constructed from tests).
  final VoidCallback? onOpenAll;

  /// Opens the existing alias editor for this subscribed tag. Null in
  /// tests or hosts that only provide aggregated-read callbacks, so no
  /// dead aliases menu entry is offered.
  final ValueChanged<String>? onManageAliases;

  @override
  ConsumerState<TagSubscriptionsSheet> createState() =>
      _TagSubscriptionsSheetState();
}

class _TagSubscriptionsSheetState extends ConsumerState<TagSubscriptionsSheet> {
  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final List<String> pinned = ref.watch(pinnedTagsProvider);
    final List<TagAggregate> aggregates = ref.watch(tagAggregatesProvider);
    final Map<String, int> visits = ref.watch(tagVisitProvider);
    // The relay-fetch plan each subscription row renders (notification-
    // forwarding ticket 09): the same chip the subscription home uses,
    // so the state reads the same on every subscription surface.
    final Map<String, NoticeSubscriptionRow> plans =
        <String, NoticeSubscriptionRow>{
          for (final NoticeSubscriptionRow row
              in ref.watch(noticeSubscriptionsProvider).value ??
                  const <NoticeSubscriptionRow>[])
            if (row.kind == 'exact-tag-notice') row.value: row,
        };

    // The census behind the counts and the dots.
    final Map<String, int> counts = <String, int>{
      for (final TagCountView c
          in ref.watch(tagCountsProvider('')).value ?? const <TagCountView>[])
        c.tag: c.count,
    };

    return Scaffold(
      appBar: AppBar(title: Text(l10n.subscriptionsTitle)),
      body: ListView(
        children: <Widget>[
          // Subscribed tags: one row each, count + dot + menu.
          Padding(
            padding: const EdgeInsets.fromLTRB(
              HyfaeTokens.space4,
              HyfaeTokens.space3,
              HyfaeTokens.space4,
              HyfaeTokens.space1,
            ),
            child: Text(l10n.subscriptionsTagsHeader, style: HyfaeText.label),
          ),
          if (pinned.isEmpty)
            Padding(
              padding: const EdgeInsets.all(HyfaeTokens.space4),
              // An empty-state line is the only copy standing between "this
              // feature is broken" and "nothing here yet", so it is read,
              // not scanned as ornament - and this screen's own caption
              // tier (the style's default) is AA on the page it sits on.
              child: Text(
                l10n.subscriptionsEmptyHint,
                style: HyfaeText.caption,
              ),
            ),
          for (final String tag in pinned)
            _tagRow(l10n, tag, counts[tag], visits[tag], plans[tag]),

          // Aggregates: named multi-tag bundles.
          Padding(
            padding: const EdgeInsets.fromLTRB(
              HyfaeTokens.space4,
              HyfaeTokens.space3,
              HyfaeTokens.space4,
              HyfaeTokens.space1,
            ),
            child: Row(
              children: <Widget>[
                Expanded(
                  child: Text(
                    l10n.subscriptionsAggregatesHeader,
                    style: HyfaeText.label,
                  ),
                ),
                TextButton.icon(
                  onPressed: () => _editAggregate(l10n, null),
                  icon: const Icon(Icons.add, size: 14),
                  label: Text(l10n.subscriptionsNewAggregate),
                ),
                TextButton.icon(
                  onPressed: () async {
                    // Browse tags: the feed's "+" browser (the sheet with
                    // search, recents, active-now and free-text pinning —
                    // the add-a-new-tag door), not the census list. Pins
                    // made inside stay; the sheet's feeds are invalidated
                    // on return so a new subscription shows up here.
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
                        onPin: (tag) =>
                            ref.read(pinnedTagsProvider.notifier).pinTag(tag),
                        onUnpin: (tag) =>
                            ref.read(pinnedTagsProvider.notifier).unpinTag(tag),
                        onBlock: (tag) {
                          ref.read(pinnedTagsProvider.notifier).unpinTag(tag);
                          ref.read(blockedTagsProvider.notifier).blockTag(tag);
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
            // The tags section above answers "nothing pinned" in words;
            // this one used to answer it with a stretch of empty screen
            // under a heading, which reads as a section that failed to
            // load rather than a feature not used yet.
            Padding(
              padding: const EdgeInsets.fromLTRB(
                HyfaeTokens.space4,
                0,
                HyfaeTokens.space4,
                HyfaeTokens.space4,
              ),
              child: Text(
                l10n.subscriptionsAggregatesEmptyHint,
                style: HyfaeText.caption,
              ),
            ),
          for (final TagAggregate aggregate in aggregates)
            _aggregateRow(l10n, aggregate),
          const Divider(height: 1),
          // The alias catalogue used to be reachable only via
          // seed-specific long presses. This ordinary list entry exposes
          // it even when the user only wants to see or consolidate
          // spelling variants.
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
  }

  /// The dot's rule: the census count now differs from the count
  /// recorded at the last visit (or the tag was never visited).
  bool _hasNew(String tag, int? lastVisited, int? nowHeld) {
    if (lastVisited == null || nowHeld == null) return lastVisited == null;
    return lastVisited != nowHeld;
  }

  Widget _tagRow(
    AppLocalizations l10n,
    String tag,
    int? count,
    int? lastVisited,
    NoticeSubscriptionRow? plan,
  ) {
    return ListTile(
      dense: true,
      visualDensity: VisualDensity.compact,
      leading: _hasNew(tag, lastVisited, count)
          ? _NewDot(label: l10n.subscriptionsNewDot)
          : const Icon(Icons.tag, size: 16, color: HyfaeTokens.textSecondary),
      title: Text('#$tag', style: HyfaeText.body),
      // The held count is the row's fact - how much of this tag the node
      // carries, which with the dot is what tells the user whether opening
      // it is worth a tap. Counts are entry into the idea space (the census
      // rule), and an entry point has to be readable: the caption style's
      // own tier, AA on this page, not the decoration tier.
      //
      // The relay-fetch plan chip rides under the count when the
      // subscription has one, so the third subscribe effect is labeled
      // here exactly as on the subscription home - one widget, one
      // wording, every subscription surface.
      subtitle: count == null && plan == null
          ? null
          : Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                if (count != null)
                  Text(
                    l10n.subscriptionsPostCount(count),
                    style: HyfaeText.caption,
                  ),
                if (plan != null)
                  FetchPlanChip(
                    notifyOnly: plan.notifyOnly,
                    onToggle: () => toggleFetchPlan(
                      ref: ref,
                      context: context,
                      subject: noticeSubjectTag,
                      value: tag,
                      currentNotifyOnly: plan.notifyOnly,
                    ),
                  ),
              ],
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
              widget.onOpenTag(tag);
            case 'aliases':
              widget.onManageAliases?.call(tag);
            case 'unpin':
              ref.read(pinnedTagsProvider.notifier).unpinTag(tag);
            case 'block':
              _confirmBlock(l10n, tag);
          }
        },
        itemBuilder: (BuildContext context) => <PopupMenuEntry<String>>[
          PopupMenuItem<String>(
            value: 'open',
            child: Text(l10n.subscriptionsOpenTag),
          ),
          if (widget.onManageAliases != null)
            PopupMenuItem<String>(
              value: 'aliases',
              child: Text(l10n.tagAliasManageEntry),
            ),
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
      onTap: () => widget.onOpenTag(tag),
    );
  }

  Widget _aggregateRow(AppLocalizations l10n, TagAggregate aggregate) {
    return ListTile(
      dense: true,
      visualDensity: VisualDensity.compact,
      leading: const Icon(
        Icons.workspaces_outline,
        size: 16,
        color: HyfaeTokens.accent,
      ),
      title: Text(aggregate.name, style: HyfaeText.body),
      // The member list is the aggregate's definition - which tags this
      // name stands for - so it is read, not glanced at, and it is the only
      // place that answer appears on this screen.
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
              widget.onOpenAggregate(aggregate);
            case 'edit':
              _editAggregate(l10n, aggregate);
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
      onTap: () => widget.onOpenAggregate(aggregate),
    );
  }

  /// The aggregate editor (create when [existing] is null, edit
  /// otherwise): a name field and member tags as removable chips plus
  /// a validated add field — the understood-languages editor's shape
  /// (a list, an add field, removal), because it is the same
  /// interaction problem.
  Future<void> _editAggregate(
    AppLocalizations l10n,
    TagAggregate? existing,
  ) async {
    final TextEditingController nameController = TextEditingController(
      text: existing?.name ?? '',
    );
    final TextEditingController tagController = TextEditingController();
    final List<String> members = <String>[...?existing?.tags];
    bool invalidTag = false;

    await showDialog<void>(
      context: context,
      builder: (BuildContext dialogContext) => StatefulBuilder(
        builder:
            (BuildContext context, void Function(void Function()) setState) {
              return AlertDialog(
                title: Text(
                  existing == null
                      ? l10n.subscriptionsNewAggregate
                      : l10n.subscriptionsEditAggregate,
                ),
                content: SizedBox(
                  width: 400,
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: <Widget>[
                      TextField(
                        controller: nameController,
                        decoration: InputDecoration(
                          labelText: l10n.subscriptionsAggregateNameHint,
                          isDense: true,
                        ),
                      ),
                      const SizedBox(height: HyfaeTokens.space2),
                      if (members.isNotEmpty) ...<Widget>[
                        Wrap(
                          spacing: HyfaeTokens.space2,
                          runSpacing: HyfaeTokens.space1,
                          children: <Widget>[
                            for (final String tag in members)
                              InputChip(
                                label: Text('#$tag'),
                                onDeleted: () =>
                                    setState(() => members.remove(tag)),
                              ),
                          ],
                        ),
                        const SizedBox(height: HyfaeTokens.space2),
                      ],
                      Row(
                        children: <Widget>[
                          Expanded(
                            child: TextField(
                              controller: tagController,
                              decoration: InputDecoration(
                                hintText: l10n.subscriptionsAddTagHint,
                                errorText: invalidTag
                                    ? l10n.subscriptionsInvalidTag
                                    : null,
                                isDense: true,
                              ),
                              onSubmitted: (String raw) {
                                final String normalized = raw
                                    .trim()
                                    .toLowerCase()
                                    .replaceAll('#', '');
                                if (normalized.isEmpty ||
                                    members.contains(normalized)) {
                                  setState(() => invalidTag = true);
                                  return;
                                }
                                setState(() {
                                  members.add(normalized);
                                  tagController.clear();
                                  invalidTag = false;
                                });
                              },
                            ),
                          ),
                          const SizedBox(width: HyfaeTokens.space2),
                          OutlinedButton(
                            onPressed: () {
                              final String raw = tagController.text;
                              final String normalized = raw
                                  .trim()
                                  .toLowerCase()
                                  .replaceAll('#', '');
                              if (normalized.isEmpty ||
                                  members.contains(normalized)) {
                                setState(() => invalidTag = true);
                                return;
                              }
                              setState(() {
                                members.add(normalized);
                                tagController.clear();
                                invalidTag = false;
                              });
                            },
                            child: Text(l10n.filterLanguagesAdd),
                          ),
                        ],
                      ),
                    ],
                  ),
                ),
                actions: <Widget>[
                  TextButton(
                    onPressed: () => Navigator.of(dialogContext).pop(),
                    child: Text(l10n.subscriptionsCancel),
                  ),
                  FilledButton(
                    onPressed: () async {
                      if (existing == null) {
                        await ref
                            .read(tagAggregatesProvider.notifier)
                            .create(nameController.text, members);
                      } else {
                        await ref
                            .read(tagAggregatesProvider.notifier)
                            .update(
                              existing.id,
                              name: nameController.text,
                              tags: members,
                            );
                      }
                      if (dialogContext.mounted) {
                        Navigator.of(dialogContext).pop();
                      }
                    },
                    child: Text(l10n.subscriptionsSave),
                  ),
                ],
              );
            },
      ),
    );

    nameController.dispose();
    tagController.dispose();
  }

  Future<void> _confirmBlock(AppLocalizations l10n, String tag) async {
    final bool? confirmed = await showDialog<bool>(
      context: context,
      builder: (BuildContext context) => AlertDialog(
        title: Text(l10n.subscriptionsBlockConfirmTitle(tag)),
        content: Text(l10n.subscriptionsBlockConfirmBody),
        actions: <Widget>[
          TextButton(
            onPressed: () => Navigator.of(context).pop(false),
            child: Text(l10n.subscriptionsCancel),
          ),
          FilledButton(
            onPressed: () => Navigator.of(context).pop(true),
            child: Text(l10n.subscriptionsBlock),
          ),
        ],
      ),
    );
    if (confirmed != true) return;
    final bool ok = await ref.read(blockedTagsProvider.notifier).blockTag(tag);
    if (ok) {
      await ref.read(pinnedTagsProvider.notifier).unpinTag(tag);
    }
    if (!mounted) return;
    if (!ok) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(l10n.feedBlockTagFailed),
          backgroundColor: HyfaeColors.red,
        ),
      );
    }
  }
}

/// The new-content dot (ticket 11, change A): a small accent circle
/// where a row's leading icon would be. Deliberately not a badge with
/// a number — "something changed since you looked" is the honest
/// claim; a count would promise "new posts" and the census cannot
/// tell new from deleted.
class _NewDot extends StatelessWidget {
  const _NewDot({required this.label});

  /// The dot in words. Status by color alone is what the doctrine calls
  /// the color-only tell, and a screen reader reads an undecorated
  /// circle as nothing at all - so the meaning ships as a semantics
  /// label and a tooltip alongside the shape.
  final String label;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: label,
      child: Semantics(
        label: label,
        child: const SizedBox(
          width: 16,
          height: 16,
          child: Center(
            child: SizedBox(
              width: 8,
              height: 8,
              child: DecoratedBox(
                decoration: BoxDecoration(
                  color: HyfaeColors.accent,
                  shape: BoxShape.circle,
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
