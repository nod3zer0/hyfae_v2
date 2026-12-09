import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/providers/tag_counts_provider.dart';
import '../../../shared/theme/app_theme.dart';

/// The subscribed-tags strip at the top of the Home feed (the owner's
/// UI rework ask): the tags the reader subscribes to, ordered by the
/// held-post count (busiest first — "ordered by new posts", the same
/// census the subscription dot compares against the visit marker),
/// each chip carrying its count 0–99+ beside the label, capped so the
/// strip stays one small block and the feed stays the point.
///
/// Why the census count and not a per-tag unread: no per-tag unread
/// exists (tag_visit's own comment records the honest approximation);
/// a count is entry into the idea space (the rail's map rule) and the
/// dot in the subscriptions sheet stays the "something changed" judge.
/// Subscriptions (the sheet) keeps the config surface; this strip is
/// the glance surface.
///
/// Capped at [maxShown]: a device that subscribes to forty tags cannot
/// turn the top of Home into a wall — the tail chip names the rest and
/// tapping it opens nothing less than the subscriptions sheet's own
/// full list (host-wired [onSubscriptions]).
class SubscribedTagsStrip extends ConsumerWidget {
  const SubscribedTagsStrip({
    super.key,
    required this.tags,
    required this.onTag,
    required this.onSubscriptions,
  });

  /// The subscribed set, from the screen's own `subscribed` read
  /// (pins + aggregate members) — one source, never a second list for
  /// this strip to drift from.
  final List<String> tags;

  /// Opens the tag's slice (the rail's own onTag).
  final ValueChanged<String> onTag;

  /// The subscriptions sheet's door (the tail chip and empty line's
  /// affordance — config lives there, as the owner pinned).
  final VoidCallback onSubscriptions;

  /// The strip's cap: the busiest [maxShown] tags render; the rest
  /// collapse into the "+N more" chip.
  static const int maxShown = 8;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    if (tags.isEmpty) {
      // The empty line: the config door named where it is going, never
      // dead silence — the same posture every cold-start state here
      // keeps.
      return Padding(
        padding: const EdgeInsets.fromLTRB(
          HyfaeTokens.space4,
          HyfaeTokens.space1,
          HyfaeTokens.space4,
          HyfaeTokens.space1,
        ),
        child: InkWell(
          onTap: onSubscriptions,
          borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
          child: Padding(
            padding: const EdgeInsets.symmetric(vertical: HyfaeTokens.space1),
            child: Text(
              l10n.feedSubscribedStripEmpty,
              style: HyfaeText.caption.copyWith(
                color: HyfaeTokens.textSecondary,
              ),
            ),
          ),
        ),
      );
    }

    // The census read the screen already holds for the rail's counts:
    // one shared read, no second query. Tags missing from it (a fresh
    // subscribe before the census lands) sort by the pinned order's
    // tail — visible immediately, count-less until the read answers.
    final Map<String, int> counts = <String, int>{
      for (final TagCountView c
          in ref.watch(tagCountsProvider('')).value ?? const <TagCountView>[])
        c.tag: c.count,
    };
    final List<String> ordered = <String>[...tags]
      ..sort((String a, String b) {
        final int byCount = (counts[b] ?? -1).compareTo(counts[a] ?? -1);
        if (byCount != 0) return byCount;
        return a.compareTo(b);
      });
    final List<String> shown = ordered.take(maxShown).toList(growable: false);
    final int more = ordered.length - shown.length;

    return Padding(
      padding: const EdgeInsets.fromLTRB(
        HyfaeTokens.space4,
        HyfaeTokens.space1,
        HyfaeTokens.space4,
        HyfaeTokens.space2,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          // The overline names the block: a chip wall without a label
          // reads as content, not wayfinding (the rail-identity rule).
          Text(
            l10n.feedSubscribedStripTitle,
            style: HyfaeText.label.copyWith(
              color: HyfaeTokens.textSecondary,
              letterSpacing: 0.8,
            ),
          ),
          const SizedBox(height: HyfaeTokens.space1),
          Wrap(
            spacing: HyfaeTokens.space2,
            runSpacing: HyfaeTokens.space2,
            children: <Widget>[
              for (final String tag in shown)
                _SubscribedTagChip(
                  tag: tag,
                  count: counts[tag],
                  onTap: () => onTag(tag),
                ),
              if (more > 0)
                _SubscribedTagChip(
                  label: l10n.feedSubscribedStripMore(more),
                  onTap: onSubscriptions,
                ),
            ],
          ),
        ],
      ),
    );
  }
}

class _SubscribedTagChip extends StatelessWidget {
  const _SubscribedTagChip({
    required this.onTap,
    this.tag,
    this.label,
    this.count,
  }) : assert(
         (tag == null) != (label == null),
         'a chip is either a tag or the tail chip',
       );

  final String? tag;
  final String? label;
  final int? count;
  final VoidCallback onTap;

  /// The count's honest cap: 0–99, then "99+" — a number a reader can
  /// compare at a glance, never a digit wall.
  String get _countText {
    final int value = count ?? 0;
    if (value > 99) return '99+';
    return '$value';
  }

  @override
  Widget build(BuildContext context) {
    final bool isTail = tag == null;
    return Semantics(
      button: true,
      label: isTail ? label : '#$tag ($_countText posts)',
      child: GestureDetector(
        onTap: onTap,
        child: Container(
          padding: const EdgeInsets.symmetric(
            horizontal: HyfaeTokens.space3,
            vertical: HyfaeTokens.space1,
          ),
          decoration: BoxDecoration(
            color: HyfaeTokens.spore,
            borderRadius: BorderRadius.circular(HyfaeTokens.radiusFull),
            border: Border.all(color: HyfaeTokens.outline, width: 0.5),
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: <Widget>[
              Text(
                isTail ? label! : '#$tag',
                style: HyfaeText.label.copyWith(
                  color: HyfaeTokens.textSecondary,
                ),
              ),
              if (!isTail) ...<Widget>[
                const SizedBox(width: HyfaeTokens.space1),
                Text(
                  _countText,
                  style: HyfaeText.label.copyWith(
                    color: HyfaeTokens.accent,
                    // The count rides in a fixed-width hand so the
                    // chips' labels do not reflow when 9 ticks to 10.
                    fontFeatures: const <FontFeature>[
                      FontFeature.tabularFigures(),
                    ],
                  ),
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}
