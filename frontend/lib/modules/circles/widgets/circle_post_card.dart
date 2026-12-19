import 'package:flutter/material.dart';

import '../../../shared/theme/app_theme.dart';
import '../../../shared/utils/npub.dart' as npub;
import '../../../shared/widgets/avatar_widget.dart';
import '../../../shared/widgets/relative_timestamp.dart';
import '../circle_models.dart';
import '../circle_service.dart';
import 'private_media.dart';

/// A decrypted circle post as the feed rows render: author key in the
/// app's npub spelling, body, tags, time, and each attachment through
/// the private-media widget. Both envelope shapes arrive here —
/// [CirclePost] for shared circles (and the local publish response)
/// and [LocalPost] for the private local feed — mapped onto one row.
class CirclePostCard extends StatelessWidget {
  const CirclePostCard({
    super.key,
    required this.circleId,
    required this.author,
    required this.body,
    required this.createdAt,
    this.tags = const [],
    this.media = const [],
    this.groupName,
    this.header,
  });

  /// The circleId media routes by: the shared circle's id, or
  /// `local:<groupId>` for a local post.
  final String circleId;
  final String author;
  final String body;
  final int createdAt;
  final List<String> tags;
  final List<CircleMediaDescriptor> media;

  /// The group's display label, shown on local rows only.
  final String? groupName;

  /// An optional overline above the author row (the detail screen's
  /// "Private posts" / "From group" section labels).
  final String? header;

  factory CirclePostCard.fromPost(CirclePost post, {String? header}) {
    return CirclePostCard(
      circleId: post.groupId,
      author: post.author,
      body: post.body,
      createdAt: post.createdAt,
      tags: post.tags,
      media: post.media,
      header: header,
    );
  }

  factory CirclePostCard.fromLocal(LocalPost post, {String? header}) {
    return CirclePostCard(
      circleId: localMediaCircleId(post.groupId),
      author: post.author,
      body: post.body,
      createdAt: post.createdAt,
      tags: post.tags,
      media: post.media,
      groupName: post.groupName,
      header: header,
    );
  }

  @override
  Widget build(BuildContext context) {
    return Card(
      margin: const EdgeInsets.symmetric(
        horizontal: HyfaeTokens.space4,
        vertical: HyfaeTokens.space2,
      ),
      color: HyfaeTokens.surfaceHigh,
      elevation: 0,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
        side: const BorderSide(color: HyfaeTokens.outline),
      ),
      child: Padding(
        padding: const EdgeInsets.all(HyfaeTokens.space3),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if (header != null) ...[
              Text(header!, style: HyfaeText.label),
              const SizedBox(height: HyfaeTokens.space1),
            ],
            Row(
              children: [
                // No name rides a circle post: the key identifies, the
                // glyph says "no name here" (avatar_widget's rule).
                const AvatarWidget(radius: 14),
                const SizedBox(width: HyfaeTokens.space2),
                Expanded(
                  child: Text(
                    npub.shortPubkey(author),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: HyfaeText.heading,
                  ),
                ),
                if (groupName != null && groupName!.isNotEmpty) ...[
                  const SizedBox(width: HyfaeTokens.space2),
                  Text(groupName!, style: HyfaeText.caption),
                  const SizedBox(width: HyfaeTokens.space2),
                ],
                RelativeTimestamp(
                  when: DateTime.fromMillisecondsSinceEpoch(createdAt * 1000),
                  compact: true,
                  style: HyfaeText.caption,
                ),
              ],
            ),
            const SizedBox(height: HyfaeTokens.space2),
            SelectableText(body, style: HyfaeText.body),
            if (tags.isNotEmpty) ...[
              const SizedBox(height: HyfaeTokens.space2),
              Wrap(
                spacing: HyfaeTokens.space2,
                runSpacing: HyfaeTokens.space1,
                children: [
                  for (final String tag in tags)
                    Text('#$tag', style: HyfaeText.label),
                ],
              ),
            ],
            if (media.isNotEmpty) ...[
              const SizedBox(height: HyfaeTokens.space2),
              for (final CircleMediaDescriptor descriptor in media)
                Padding(
                  padding: const EdgeInsets.only(top: HyfaeTokens.space1),
                  child: ClipRRect(
                    borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
                    child: CirclePrivateMedia(
                      circleId: circleId,
                      descriptor: descriptor,
                      width: double.infinity,
                      height: 180,
                    ),
                  ),
                ),
            ],
          ],
        ),
      ),
    );
  }
}
