import 'package:flutter/material.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/theme/app_theme.dart';
import '../../settings/hidden_content_log_screen.dart';
import '../hidden_feed_summary.dart';

/// The quiet end-of-feed transparency row. The first tap explains the local
/// count; the explicit log action is where either existing verdict can be
/// reversed. Nothing here implies knowledge of unheld remote posts.
class HiddenFeedAffordance extends StatefulWidget {
  const HiddenFeedAffordance({super.key, required this.hidden})
    : bannerOnly = false;

  /// The banner variant (the owner's in-feed ask): collapsed only —
  /// the one-line count, no expand affordance, no per-entry undo rows.
  /// The interleave's [FeedHiddenEntry] renders this form; the feed's
  /// bottom summary keeps the full form. Tapping a banner navigates to
  /// the log instead of expanding in place.
  const HiddenFeedAffordance.bannerOnly({super.key, required this.hidden})
    : bannerOnly = true;

  final HiddenFeedSummary hidden;

  final bool bannerOnly;

  @override
  State<HiddenFeedAffordance> createState() => _HiddenFeedAffordanceState();
}

class _HiddenFeedAffordanceState extends State<HiddenFeedAffordance> {
  bool _expanded = false;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final bool hasMuted = widget.hidden.muted > 0;
    final HiddenContentLogSection logSection =
        !hasMuted && widget.hidden.tags.isNotEmpty
        ? HiddenContentLogSection.blockedTags
        : HiddenContentLogSection.mutedAuthors;
    if (widget.bannerOnly) {
      return Padding(
        padding: const EdgeInsets.fromLTRB(
          HyfaeTokens.space4,
          HyfaeTokens.space3,
          HyfaeTokens.space4,
          0,
        ),
        child: InkWell(
          borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
          onTap: () => Navigator.of(context).push(
            MaterialPageRoute<void>(
              settings: const RouteSettings(name: 'hidden-content-log'),
              builder: (_) => HiddenContentLogScreen(
                initialSection: HiddenContentLogSection.appliedVerdicts,
              ),
            ),
          ),
          child: Container(
            decoration: BoxDecoration(
              color: HyfaeColors.card,
              borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
              border: Border.all(color: HyfaeColors.border),
            ),
            padding: const EdgeInsets.all(HyfaeTokens.space3),
            child: Row(
              children: <Widget>[
                const Icon(
                  Icons.visibility_off_outlined,
                  size: 18,
                  color: HyfaeTokens.textSecondary,
                ),
                const SizedBox(width: HyfaeTokens.space2),
                Expanded(
                  child: Text(
                    l10n.hiddenFeedCount(widget.hidden.total),
                    style: HyfaeText.bodySmall.copyWith(
                      color: HyfaeTokens.textSecondary,
                    ),
                  ),
                ),
                const Icon(
                  Icons.chevron_right,
                  color: HyfaeTokens.textSecondary,
                ),
              ],
            ),
          ),
        ),
      );
    }
    return Padding(
      padding: const EdgeInsets.fromLTRB(
        HyfaeTokens.space4,
        HyfaeTokens.space3,
        HyfaeTokens.space4,
        0,
      ),
      child: Container(
        decoration: BoxDecoration(
          color: HyfaeColors.card,
          borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
          border: Border.all(color: HyfaeColors.border),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            InkWell(
              borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
              onTap: () => setState(() => _expanded = !_expanded),
              child: Padding(
                padding: const EdgeInsets.all(HyfaeTokens.space3),
                child: Row(
                  children: <Widget>[
                    const Icon(
                      Icons.visibility_off_outlined,
                      size: 18,
                      color: HyfaeTokens.textSecondary,
                    ),
                    const SizedBox(width: HyfaeTokens.space2),
                    Expanded(
                      child: Text(
                        l10n.hiddenFeedCount(widget.hidden.total),
                        style: HyfaeText.bodySmall.copyWith(
                          color: HyfaeTokens.textSecondary,
                        ),
                      ),
                    ),
                    Icon(
                      _expanded ? Icons.expand_less : Icons.expand_more,
                      color: HyfaeTokens.textSecondary,
                    ),
                  ],
                ),
              ),
            ),
            if (_expanded)
              Padding(
                padding: const EdgeInsets.fromLTRB(
                  HyfaeTokens.space3,
                  0,
                  HyfaeTokens.space3,
                  HyfaeTokens.space2,
                ),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    if (hasMuted)
                      Text(
                        l10n.hiddenFeedMutedSummary(widget.hidden.muted),
                        style: HyfaeText.bodySmall,
                      ),
                    if (widget.hidden.verdicts > 0)
                      Text(
                        l10n.hiddenFeedVerdictsSummary(widget.hidden.verdicts),
                        style: HyfaeText.bodySmall,
                      ),
                    for (final HiddenFeedTagSummary tag in widget.hidden.tags)
                      Text(
                        l10n.hiddenFeedTagSummary(tag.tag, tag.count),
                        style: HyfaeText.bodySmall,
                      ),
                    Text(
                      l10n.hiddenFeedLocalExplanation,
                      style: HyfaeText.caption.copyWith(
                        color: HyfaeTokens.textSecondary,
                      ),
                    ),
                    TextButton.icon(
                      onPressed: () => Navigator.of(context).push(
                        MaterialPageRoute<void>(
                          settings: const RouteSettings(
                            name: 'hidden-content-log',
                          ),
                          builder: (_) => HiddenContentLogScreen(
                            initialSection: logSection,
                          ),
                        ),
                      ),
                      icon: const Icon(Icons.manage_search_outlined),
                      label: Text(l10n.hiddenFeedOpenLog),
                    ),
                  ],
                ),
              ),
          ],
        ),
      ),
    );
  }
}
