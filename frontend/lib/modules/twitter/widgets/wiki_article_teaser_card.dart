import 'package:flutter/material.dart';

import '../../../shared/theme/app_theme.dart';
import '../../../shared/widgets/relative_timestamp.dart';
import '../../wiki/wiki_providers.dart';

/// A wiki-article teaser rendered inline in the home feed (ui-rework
/// ticket 03: content-generic feed cards). Deliberately lighter than
/// TwitterPostCard — an article teaser is an invitation to read, not a
/// surface to act on; rating and discussion live on the article screen
/// itself (its own compass entry arrives with ticket 04).
class WikiArticleTeaserCard extends StatelessWidget {
  const WikiArticleTeaserCard({
    super.key,
    required this.article,
    required this.onOpen,
  });

  final WikiArticleSummary article;

  /// Opens the article reader for this article's current revision.
  final VoidCallback onOpen;

  @override
  Widget build(BuildContext context) {
    final WikiRevision rev = article.revision;

    return InkWell(
      onTap: onOpen,
      child: Container(
        margin: const EdgeInsets.symmetric(
          horizontal: HyfaeTokens.space2,
          vertical: HyfaeTokens.space1,
        ),
        padding: const EdgeInsets.all(HyfaeTokens.space3),
        decoration: BoxDecoration(
          color: HyfaeTokens.surfaceHigh,
          borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
          border: Border.all(color: HyfaeTokens.outline, width: 0.5),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(
              children: <Widget>[
                Icon(
                  Icons.article_outlined,
                  size: 14,
                  color: HyfaeTokens.textSecondary,
                ),
                const SizedBox(width: HyfaeTokens.space2),
                Expanded(
                  child: Text(
                    rev.title,
                    style: HyfaeText.heading,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
                ),
                // The gap the narrow widths need: at 280dp the ellipsized
                // title ran straight into the timestamp - "Substrate
                // pasteuri…258d ago", an ellipsis fused to a date, which
                // reads as one garbled string rather than two fields.
                const SizedBox(width: HyfaeTokens.space3),
                RelativeTimestamp(
                  when: rev.createdAt,
                  style: HyfaeText.caption,
                  compact: true,
                ),
              ],
            ),
            const SizedBox(height: HyfaeTokens.space1),
            Text(
              _plainExcerpt(rev.content),
              // The excerpt is the article's own prose, and this card's only
              // content - the file's header calls the card "an invitation to
              // read". It was styled as metadata (bodySmall, i.e. the
              // secondary tier) on the card's surfaceHigh fill, where that
              // tier measures 4.30:1 (printed by theme_contrast_test.dart),
              // so the artifact showed the teaser's body copy dimmer than a
              // post's body copy three cards below it. Reading material on a
              // card wears the reading tier.
              style: HyfaeText.body,
              maxLines: 3,
              overflow: TextOverflow.ellipsis,
            ),
            const SizedBox(height: HyfaeTokens.space2),
            if (rev.tags.isNotEmpty)
              Wrap(
                spacing: HyfaeTokens.space1,
                runSpacing: HyfaeTokens.space1,
                children: <Widget>[
                  for (final String tag in rev.tags.take(4))
                    Text('#$tag', style: HyfaeText.label),
                ],
              ),
          ],
        ),
      ),
    );
  }

  /// Strips markdown syntax for the excerpt — a teaser shows plain text;
  /// rendering markdown is the article screen's job.
  static String _plainExcerpt(String content) {
    return content
        .replaceAll(RegExp(r'^#{1,6}\s+', multiLine: true), '')
        .replaceAll(RegExp(r'[*_`>]'), '')
        .replaceAll('\n', ' ')
        .trim();
  }
}
