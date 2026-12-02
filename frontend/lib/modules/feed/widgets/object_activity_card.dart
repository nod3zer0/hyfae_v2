import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/providers/link_preview_provider.dart';
import '../../../shared/theme/app_theme.dart';
import '../objects_screen.dart' show objectDisplayName;
import '../trending_objects_provider.dart';

/// The synthetic object trend card (the objects feature), interleaved
/// into the feed like the tag activity card — honest about being a
/// synthetic card: no author, no avatar, nothing rateable. It reports
/// a link or media object being talked about IN YOUR NETWORK right now
/// (a local count over posts this node holds — never a global trending
/// claim, the node has no global view) and is the doorway into that
/// object's feed slice.
///
/// Visually the tag card's sibling: spore surface, trending icon, the
/// overline that says WHAT this is, and the absence of every post-card
/// affordance. A link card shows its host (the orientation a reader
/// needs); a media card shows its shortened hash — the thumbnail lives
/// in the slice, not on a synthetic card.
class ObjectActivityCard extends ConsumerWidget {
  const ObjectActivityCard({
    super.key,
    required this.target,
    required this.count,
    required this.subscribed,
    required this.onOpenObject,
    required this.onSubscribe,
  });

  final ObjectRef target;

  /// Recent-window held-post count for the object, straight from
  /// post.trendingObjects.
  final int count;

  /// Whether the object is already subscribed: the card's action flips
  /// between Join and Leave the same way the Objects screen's rows do
  /// — one verdict vocabulary everywhere.
  final bool subscribed;

  final ValueChanged<ObjectRef> onOpenObject;
  final ValueChanged<ObjectRef> onSubscribe;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    // The preview leg (grilling Q11/Q12): the backend's preview module
    // fetches and caches — this widget only reads. A link card shows
    // the fetched title when one came back; a failed or missing
    // preview falls back to the host, never a fake title. Media cards
    // skip the fetch entirely: their thumbnail is the slice's job.
    final LinkPreview? preview = target.kind == 'url'
        ? ref.watch(linkPreviewProvider(target.value)).value
        : null;
    final String title = (preview != null && preview.title.isNotEmpty)
        ? preview.title
        : objectDisplayName(target);
    return Semantics(
      button: true,
      label: l10n.feedActivityCardSemanticLabel(
        title,
        count,
      ),
      child: InkWell(
        onTap: () => onOpenObject(target),
        child: Container(
          margin: const EdgeInsets.symmetric(
            horizontal: HyfaeTokens.space2,
            vertical: HyfaeTokens.space1,
          ),
          padding: const EdgeInsets.all(HyfaeTokens.space3),
          decoration: BoxDecoration(
            // Spore, not surfaceHigh: the activity card must never read
            // as a post at a glance — surface separation is the
            // hierarchy, per the design system's own card idiom.
            color: HyfaeTokens.spore,
            borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
            border: Border.all(color: HyfaeTokens.outline, width: 0.5),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Row(
                children: <Widget>[
                  Icon(
                    target.kind == 'url'
                        ? Icons.link
                        : Icons.image_outlined,
                    size: 14,
                    color: HyfaeTokens.accent,
                  ),
                  const SizedBox(width: HyfaeTokens.space2),
                  // The overline says WHAT — an object being shared, not
                  // a post — so the synthetic card never masquerades.
                  Text(
                    l10n.feedObjectCardOverline,
                    style: HyfaeText.caption.copyWith(
                      color: HyfaeTokens.textPrimary,
                    ),
                  ),
                ],
              ),
              const SizedBox(height: HyfaeTokens.space2),
              Text(
                title,
                style: HyfaeText.heading.copyWith(
                  color: HyfaeTokens.textPrimary,
                ),
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
              ),
              const SizedBox(height: HyfaeTokens.space1),
              // Count and verb share a line, the tag card's own rule:
              // separate lines left a void under the 48dp button, and
              // the scope phrase ("in your network") is the count's
              // honest half — never ellipsized.
              Row(
                children: <Widget>[
                  Expanded(
                    child: Text(
                      l10n.feedObjectCardCount(count),
                      style: HyfaeText.caption.copyWith(
                        color: HyfaeTokens.textPrimary,
                      ),
                    ),
                  ),
                  TextButton(
                    // The subscribe action is the card's own verb, not
                    // the card tap (which opens the slice) — two
                    // intents, two affordances.
                    onPressed: () => onSubscribe(target),
                    child: Text(
                      subscribed
                          ? l10n.tagBrowserLeave
                          : l10n.tagBrowserJoin,
                    ),
                  ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}
