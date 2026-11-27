import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/providers/object_subscriptions_provider.dart';
import '../../shared/theme/app_theme.dart';
import 'trending_objects_provider.dart';
import 'twitter_feed_screen.dart';

/// The Objects screen (the objects feature, grilling Q8/Q14): the
/// drawer's Objects section opens here. Links and media are the
/// network's addressable things - the census over held posts,
/// busiest first, blocked rows struck - and a tap opens that object's
/// feed slice (the tag screen's push-the-feed pattern: an object feed
/// is a slice of the feed screen, not its own route).
class ObjectsScreen extends ConsumerWidget {
  const ObjectsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final rows = ref.watch(trendingObjectsProvider(20));
    return Scaffold(
      backgroundColor: HyfaeTokens.surface,
      appBar: AppBar(
        backgroundColor: HyfaeTokens.surface,
        title: Text(l10n.drawerObjects, style: HyfaeText.title),
      ),
      body: rows.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => Center(
          child: Padding(
            padding: const EdgeInsets.all(HyfaeTokens.space4),
            child: Text(
              l10n.evidencePickerLoadFailed('$error'),
              style: HyfaeText.bodySmall.copyWith(
                color: HyfaeColors.textMuted,
              ),
            ),
          ),
        ),
        data: (census) {
          // Blocked rows are struck from the census sections (grilling
          // Q10) - but they stay reachable through the blocked section
          // below, whose rows offer the undo. A strike hides the row,
          // it never erases the verdict.
          final visible =
              census.where((TrendingObjectView row) => !row.blocked).toList(
                    growable: false,
                  );
          final blocked = ref.watch(blockedObjectsProvider).value ??
              const <ObjectRef>[];
          final subscribed = ref.watch(objectSubscriptionsProvider);
          final subscribedRows = visible
              .where((TrendingObjectView row) =>
                  subscribed.contains(row.ref))
              .toList(growable: false);
          final rest = visible
              .where((TrendingObjectView row) =>
                  !subscribed.contains(row.ref))
              .toList(growable: false);
          return RefreshIndicator(
            onRefresh: () async {
              ref.invalidate(trendingObjectsProvider);
              ref.invalidate(blockedObjectsProvider);
            },
            child: ListView(
              children: <Widget>[
                if (subscribedRows.isNotEmpty) ...<Widget>[
                  _SectionHeader(label: l10n.objectsSubscribedSection),
                  for (final TrendingObjectView row in subscribedRows)
                    _ObjectRow(
                      view: row,
                      subscribed: true,
                    ),
                  const Divider(height: 1),
                ],
                _SectionHeader(label: l10n.objectsAllSection),
                if (rest.isEmpty && subscribedRows.isEmpty)
                  Padding(
                    padding: const EdgeInsets.all(HyfaeTokens.space4),
                    child: Text(
                      l10n.objectsScreenEmpty,
                      textAlign: TextAlign.center,
                      style: HyfaeText.bodySmall.copyWith(
                        color: HyfaeColors.textMuted,
                      ),
                    ),
                  ),
                for (final TrendingObjectView row in rest)
                  _ObjectRow(view: row, subscribed: false),
                if (blocked.isNotEmpty) ...<Widget>[
                  const Divider(height: 1),
                  _SectionHeader(label: l10n.objectsBlockedSection),
                  for (final ObjectRef target in blocked)
                    _BlockedObjectRow(target: target),
                ],
              ],
            ),
          );
        },
      ),
    );
  }
}

class _SectionHeader extends StatelessWidget {
  const _SectionHeader({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(
        HyfaeTokens.space4,
        HyfaeTokens.space2,
        HyfaeTokens.space4,
        HyfaeTokens.space1,
      ),
      child: Text(
        label,
        style: HyfaeText.caption.copyWith(
          color: HyfaeTokens.textSecondary,
        ),
      ),
    );
  }
}

/// What an object row shows as its title. A link shows its host plus
/// whatever path fits - the reader's orientation is the origin, the
/// census already carries the count. A media hash shows its shortened
/// hex: hashes are not human names, and the row's thumbnail card in
/// the feed is how this object is actually recognized.
String objectDisplayName(ObjectRef target) {
  if (target.kind == 'url') {
    final Uri? parsed = Uri.tryParse(target.value);
    final String host = parsed?.host ?? target.value;
    final String path = parsed?.path ?? '';
    if (path.isEmpty || path == '/') {
      return host;
    }
    return '$host$path';
  }
  if (target.value.length <= 12) {
    return target.value;
  }
  return '${target.value.substring(0, 10)}…';
}

class _ObjectRow extends ConsumerWidget {
  const _ObjectRow({
    required this.view,
    required this.subscribed,
  });

  final TrendingObjectView view;
  final bool subscribed;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final ObjectRef target = view.ref;
    return ListTile(
      leading: Icon(
        target.kind == 'url' ? Icons.link : Icons.image_outlined,
        color: HyfaeColors.textMuted,
      ),
      title: Text(
        objectDisplayName(target),
        style: HyfaeText.heading.copyWith(color: HyfaeColors.text),
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
      ),
      trailing: Row(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          // The provenance label (the tag row's rule): the count says
          // HELD - this node's own store - never a global trending
          // score.
          Text(
            l10n.objectHeldPosts(view.count),
            style: HyfaeText.caption.copyWith(
              color: HyfaeTokens.textSecondary,
            ),
          ),
          IconButton(
            tooltip: subscribed
                ? l10n.objectsUnsubscribeTooltip
                : l10n.objectsSubscribeTooltip,
            icon: Icon(
              subscribed ? Icons.bookmark : Icons.bookmark_border,
              color: subscribed ? HyfaeColors.accent : HyfaeColors.textMuted,
            ),
            onPressed: () async {
              if (subscribed) {
                await ref
                    .read(objectSubscriptionsProvider.notifier)
                    .unsubscribe(target);
              } else {
                await ref
                    .read(objectSubscriptionsProvider.notifier)
                    .subscribe(target);
              }
              if (context.mounted) {
                // The labeled effects (the tags row's rule): the
                // snackbar names exactly what the action fired. No
                // relay leg - no object query exists, the copy says so
                // by omission.
                ScaffoldMessenger.of(context).showSnackBar(
                  SnackBar(
                    content: Text(
                      subscribed
                          ? l10n.objectsUnsubscribedEffects
                          : l10n.objectsSubscribedEffects,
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
            builder: (_) => TwitterFeedScreen(initialObject: target),
            settings: const RouteSettings(name: 'object-slice'),
          ),
        );
      },
    );
  }
}

/// One blocked object's row: the verdict, when it was taken, and the
/// undo. Struck from the census, not erased.
class _BlockedObjectRow extends ConsumerWidget {
  const _BlockedObjectRow({required this.target});

  final ObjectRef target;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return ListTile(
      leading: Icon(
        target.kind == 'url' ? Icons.link_off : Icons.image_not_supported_outlined,
        color: HyfaeColors.textMuted,
      ),
      title: Text(
        objectDisplayName(target),
        style: HyfaeText.heading.copyWith(
          color: HyfaeColors.textMuted,
          decoration: TextDecoration.lineThrough,
        ),
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
      ),
      trailing: IconButton(
        tooltip: l10n.objectsUnsubscribeTooltip,
        icon: const Icon(Icons.block, color: HyfaeColors.textMuted),
        onPressed: () async {
          final AppLocalizations l10n = AppLocalizations.of(context);
          final ScaffoldMessengerState messenger =
              ScaffoldMessenger.of(context);
          await unblockObject(ref, target);
          messenger.showSnackBar(
            SnackBar(content: Text(l10n.objectUnblockedEffects)),
          );
        },
      ),
    );
  }
}
