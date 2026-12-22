import 'package:flutter/material.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/theme/app_theme.dart';

/// A synthetic activity card interleaved into the feed (feed
/// tailoring) — the "fake post" that is honest about being one: no
/// author, no avatar, nothing rateable. It reports that a tag is
/// being talked about IN YOUR NETWORK right now (a local count over
/// the posts this node holds — never a global trending claim, the
/// node has no global view) and is the doorway into that tag's
/// slice.
///
/// Visually distinct from a post card by construction, not by a
/// sticker: the spore surface, the trending icon with an "active
/// tag" overline, and the absence of every post-card affordance
/// (compass, reply, repost). A count is entry into the idea space,
/// never a moderation statement or a popularity verdict.
class TagActivityCard extends StatelessWidget {
  const TagActivityCard({
    super.key,
    required this.tag,
    required this.count,
    required this.followed,
    required this.onOpenTag,
    required this.onFollow,
    required this.onUnfollow,
  });

  final String tag;

  /// Recent-window held-post count for the tag, straight from
  /// post.trendingTags.
  final int count;

  /// Whether the tag is already followed (pinned): the card's action
  /// flips between Join and Leave the same way the tag browser's rows
  /// do — one verdict vocabulary everywhere.
  final bool followed;

  final ValueChanged<String> onOpenTag;
  final ValueChanged<String> onFollow;
  final ValueChanged<String> onUnfollow;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Semantics(
      button: true,
      label: l10n.feedActivityCardSemanticLabel(tag, count),
      child: InkWell(
        onTap: () => onOpenTag(tag),
        child: Container(
          margin: const EdgeInsets.symmetric(
            horizontal: HyfaeTokens.space2,
            vertical: HyfaeTokens.space1,
          ),
          padding: const EdgeInsets.all(HyfaeTokens.space3),
          decoration: BoxDecoration(
            // Spore, not surfaceHigh: the activity card must never
            // read as a post at a glance — surface separation is the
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
                  const Icon(
                    Icons.trending_up,
                    size: 14,
                    color: HyfaeTokens.accent,
                  ),
                  const SizedBox(width: HyfaeTokens.space2),
                  // The overline says WHAT this is — an active tag, not
                  // a post — so the synthetic card never masquerades.
                  // Both lines on this card's spore fill wore the secondary
                  // tier, which the contrast test measures at 3.39:1 there.
                  // For this card that is not a taste miss but a failure of
                  // its one job: the overline is what says "synthetic card,
                  // not a post", and the count line is the sentence that
                  // scopes the number to this device's network. Read at
                  // 3.39:1 they are a slightly dim post, which is precisely
                  // the masquerade the spore fill exists to prevent.
                  Text(
                    l10n.feedActivityCardOverline,
                    style: HyfaeText.caption.copyWith(
                      color: HyfaeTokens.textPrimary,
                    ),
                  ),
                ],
              ),
              const SizedBox(height: HyfaeTokens.space2),
              Text(
                '#$tag',
                style: HyfaeText.heading.copyWith(
                  color: HyfaeTokens.textPrimary,
                ),
              ),
              const SizedBox(height: HyfaeTokens.space1),
              // Count and verb share the line. On separate lines the
              // button's 48dp minimum sat under three short lines of
              // text and left a void the eye reads as unfinished (the
              // artifact showed ~90px of nothing between "7 recent posts
              // in your network" and "Join"). The count keeps its own
              // width and wraps rather than ellipsizing: "in your
              // network" is the honest scope of the number, so the
              // sentence is not allowed to be cut.
              Row(
                children: <Widget>[
                  Expanded(
                    child: Text(
                      l10n.feedActivityCardCount(count),
                      style: HyfaeText.caption.copyWith(
                        color: HyfaeTokens.textPrimary,
                      ),
                    ),
                  ),
                  if (!followed)
                    TextButton(
                      onPressed: () => onFollow(tag),
                      child: Text(l10n.tagBrowserJoin),
                    ),
                ],
              ),
              if (followed)
                Align(
                  alignment: Alignment.centerRight,
                  child: Wrap(
                    spacing: HyfaeTokens.space2,
                    children: <Widget>[
                      TextButton(
                        onPressed: () => onOpenTag(tag),
                        child: Text(l10n.tagBrowserGoTo),
                      ),
                      TextButton(
                        onPressed: () => onUnfollow(tag),
                        child: Text(l10n.tagsUnsubscribeTooltip),
                      ),
                    ],
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }
}
