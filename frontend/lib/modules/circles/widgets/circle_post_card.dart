import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../l10n/generated/app_localizations.dart';
import '../../../shared/providers/author_profiles_provider.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../shared/utils/npub.dart' as npub;
import '../../../shared/widgets/avatar_widget.dart';
import '../../../shared/widgets/feed_card_header.dart';
import '../../../shared/widgets/feed_card_surface.dart';
import '../../../shared/widgets/action_button.dart';
import '../../../shared/widgets/compass_grid.dart';
import '../../events/event_mention_card.dart';
import '../circle_models.dart';
import '../circle_providers.dart';
import 'private_media.dart';

/// One decrypted circle post, including rich metadata and private interactions.
class CirclePostCard extends ConsumerStatefulWidget {
  const CirclePostCard({
    super.key,
    required this.circleId,
    required this.author,
    required this.body,
    required this.createdAt,
    this.tags = const [],
    this.media = const [],
    this.header,
    this.lang = '',
    this.translations = const [],
    this.mentionPubkeys = const [],
    this.geohash = '',
    this.eventCoordinate = '',
    this.post,
    this.quotedPost,
    this.replies = const [],
    this.onReply,
    this.onBoost,
    this.onQuote,
    this.onShare,
    this.canRate = true,
    this.isPublic = false,
  });

  final String circleId;
  final String author;
  final String body;
  final int createdAt;
  final List<String> tags;
  final List<CircleMediaDescriptor> media;
  final String? header;
  final String lang;
  final List<CircleTranslation> translations;
  final List<String> mentionPubkeys;
  final String geohash;
  final String eventCoordinate;
  final CirclePost? post;
  final CirclePost? quotedPost;
  final List<CirclePost> replies;
  final ValueChanged<CirclePost>? onReply;
  final ValueChanged<CirclePost>? onBoost;
  final ValueChanged<CirclePost>? onQuote;
  final ValueChanged<CirclePost>? onShare;
  final bool canRate;
  final bool isPublic;

  factory CirclePostCard.fromPost(
    CirclePost post, {
    String? header,
    CirclePost? quotedPost,
    List<CirclePost> replies = const [],
    ValueChanged<CirclePost>? onReply,
    ValueChanged<CirclePost>? onBoost,
    ValueChanged<CirclePost>? onQuote,
    ValueChanged<CirclePost>? onShare,
    bool canRate = true,
    bool isPublic = false,
  }) {
    return CirclePostCard(
      circleId: post.groupId,
      author: post.author,
      body: post.body,
      createdAt: post.createdAt,
      tags: post.tags,
      media: post.media,
      header: header,
      lang: post.lang,
      translations: post.translations,
      mentionPubkeys: post.mentionPubkeys,
      geohash: post.geohash,
      eventCoordinate: post.eventCoordinate,
      post: post,
      quotedPost: quotedPost,
      replies: replies,
      onReply: onReply,
      onBoost: onBoost,
      onQuote: onQuote,
      onShare: onShare,
      canRate: canRate,
      isPublic: isPublic,
    );
  }

  @override
  ConsumerState<CirclePostCard> createState() => _CirclePostCardState();
}

class _CirclePostCardState extends ConsumerState<CirclePostCard> {
  String? _translationLang;
  bool _rating = false;

  Future<void> _rate() async {
    final post = widget.post;
    if (post == null || _rating) return;
    var x = 0.5;
    var y = 0.5;
    final l10n = AppLocalizations.of(context);
    final accepted = await showDialog<bool>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        title: Text(l10n.circlesRate),
        content: SizedBox(
          width: 260,
          height: 260,
          child: CompassGrid(
            x: x,
            y: y,
            axisLabels: CompassAxisLabels(
              highQuality: l10n.compassAxisHighQuality,
              lowQuality: l10n.compassAxisLowQuality,
              disagree: l10n.compassAxisDisagree,
              agree: l10n.compassAxisAgree,
            ),
            onPositionChanged: (nextX, nextY) {
              x = nextX;
              y = nextY;
            },
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(false),
            child: Text(l10n.commonCancel),
          ),
          FilledButton(
            onPressed: () => Navigator.of(dialogContext).pop(true),
            child: Text(l10n.circlesRate),
          ),
        ],
      ),
    );
    if (accepted != true || !mounted) return;
    setState(() => _rating = true);
    try {
      await ref
          .read(circleServiceProvider)
          .rate(
            circleId: post.groupId,
            postId: post.id,
            agreement: (x - 0.5) * 2,
            quality: 1 - y,
          );
      ref.invalidate(circleFeedProvider(post.groupId));
    } catch (error) {
      if (mounted) {
        ScaffoldMessenger.of(
          context,
        ).showSnackBar(SnackBar(content: Text(error.toString())));
      }
    } finally {
      if (mounted) setState(() => _rating = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final profile = ref.watch(avatarAwareAuthorProvider(widget.author));
    final name = profile.name ?? '';
    final translation = _translationLang == null
        ? null
        : widget.translations
              .where((row) => row.lang == _translationLang)
              .firstOrNull;
    final body = translation?.content ?? widget.body;
    final post = widget.post;
    return FeedCardSurface(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (widget.header != null) ...[
            Text(widget.header!, style: HyfaeText.label),
            const SizedBox(height: HyfaeTokens.space1),
          ],
          if (post != null && post.repostOf.isNotEmpty)
            Text(l10n.circlesBoosted, style: HyfaeText.caption),
          if (post != null && post.quoteId.isNotEmpty)
            Text(l10n.circlesQuoted, style: HyfaeText.caption),
          FeedCardHeader(
            avatar: AvatarWidget(
              radius: 14,
              url: profile.avatarUrl,
              avatarCid: profile.avatarCid,
              avatarSha256: profile.avatarSha256,
              authorPubkey: widget.author,
              name: name,
            ),
            name: Text(
              name.isEmpty ? npub.shortPubkey(widget.author) : name,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: HyfaeText.heading,
            ),
            timestamp: DateTime.fromMillisecondsSinceEpoch(
              widget.createdAt * 1000,
            ),
            language: widget.lang.isEmpty ? null : widget.lang,
            trailing: [
              Icon(
                widget.isPublic ? Icons.public : Icons.lock_outline,
                size: 16,
                color: HyfaeTokens.textSecondary,
              ),
            ],
          ),
          const SizedBox(height: HyfaeTokens.space2),
          if (post == null || post.repostOf.isEmpty)
            SelectableText(body, style: HyfaeText.body),
          if (widget.lang.isNotEmpty || widget.translations.isNotEmpty) ...[
            const SizedBox(height: HyfaeTokens.space2),
            Wrap(
              spacing: HyfaeTokens.space2,
              children: [
                if (widget.lang.isNotEmpty)
                  Chip(
                    visualDensity: VisualDensity.compact,
                    label: Text(widget.lang),
                  ),
                for (final row in widget.translations)
                  ChoiceChip(
                    label: Text(row.lang),
                    selected: _translationLang == row.lang,
                    onSelected: (selected) => setState(
                      () => _translationLang = selected ? row.lang : null,
                    ),
                  ),
              ],
            ),
          ],
          if (widget.quotedPost != null) ...[
            const SizedBox(height: HyfaeTokens.space2),
            Container(
              width: double.infinity,
              padding: const EdgeInsets.all(HyfaeTokens.space3),
              decoration: BoxDecoration(
                color: HyfaeTokens.surface,
                borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
              ),
              child: Text(
                widget.quotedPost!.body,
                maxLines: 5,
                overflow: TextOverflow.ellipsis,
                style: HyfaeText.bodySmall,
              ),
            ),
          ],
          if (widget.eventCoordinate.isNotEmpty)
            EventMentionCard(coordinate: widget.eventCoordinate),
          if (widget.geohash.isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(top: HyfaeTokens.space2),
              child: Text(
                l10n.geohashLabel(widget.geohash),
                style: HyfaeText.caption,
              ),
            ),
          if (widget.mentionPubkeys.isNotEmpty) ...[
            const SizedBox(height: HyfaeTokens.space2),
            Wrap(
              spacing: HyfaeTokens.space2,
              children: [
                for (final pubkey in widget.mentionPubkeys)
                  Text(
                    '@${npub.shortPubkey(pubkey)}',
                    style: HyfaeText.caption,
                  ),
              ],
            ),
          ],
          if (widget.tags.isNotEmpty) ...[
            const SizedBox(height: HyfaeTokens.space2),
            Wrap(
              spacing: HyfaeTokens.space2,
              runSpacing: HyfaeTokens.space1,
              children: [
                for (final tag in widget.tags)
                  Text('#$tag', style: HyfaeText.label),
              ],
            ),
          ],
          if (widget.media.isNotEmpty) ...[
            const SizedBox(height: HyfaeTokens.space2),
            for (final descriptor in widget.media)
              Padding(
                padding: const EdgeInsets.only(top: HyfaeTokens.space1),
                child: ClipRRect(
                  borderRadius: BorderRadius.circular(HyfaeTokens.radiusSm),
                  child: CirclePrivateMedia(
                    circleId: widget.circleId,
                    descriptor: descriptor,
                    width: double.infinity,
                    height: 180,
                  ),
                ),
              ),
          ],
          if (post != null) ...[
            if (post.numRaters > 0)
              Padding(
                padding: const EdgeInsets.only(top: HyfaeTokens.space2),
                child: Text(
                  l10n.circlesRatingsSummary(
                    post.numRaters,
                    post.avgQuality.toStringAsFixed(2),
                    post.avgAgreement.toStringAsFixed(2),
                  ),
                  style: HyfaeText.caption,
                ),
              ),
            Container(
              padding: const EdgeInsets.only(top: 4),
              decoration: const BoxDecoration(
                border: Border(
                  top: BorderSide(color: HyfaeTokens.outline, width: 0.5),
                ),
              ),
              child: Wrap(
                spacing: 12,
                runSpacing: 2,
                children: [
                  if (widget.canRate)
                    ActionButton(
                      icon: Icons.tune,
                      label: l10n.circlesRate,
                      onPressed: _rating ? null : _rate,
                    ),
                  if (widget.onReply != null)
                    ActionButton(
                      icon: Icons.chat_bubble_outline,
                      label: l10n.circlesReply,
                      onPressed: () => widget.onReply!(post),
                    ),
                  if (widget.onBoost != null)
                    ActionButton(
                      icon: Icons.repeat,
                      label: l10n.circlesBoost,
                      onPressed: () => widget.onBoost!(post),
                    ),
                  if (widget.onQuote != null)
                    ActionButton(
                      icon: Icons.format_quote,
                      label: l10n.circlesQuote,
                      onPressed: () => widget.onQuote!(post),
                    ),
                  if (widget.onShare != null)
                    ActionButton(
                      icon: Icons.share_outlined,
                      label: l10n.circlesShareToCircle,
                      onPressed: () => widget.onShare!(post),
                    ),
                ],
              ),
            ),
          ],
          for (final reply in widget.replies)
            Padding(
              padding: const EdgeInsets.only(left: HyfaeTokens.space4),
              child: CirclePostCard.fromPost(
                reply,
                header: l10n.circlesCommentTitle,
                onReply: widget.onReply,
                onBoost: widget.onBoost,
                onQuote: widget.onQuote,
                onShare: widget.onShare,
                canRate: widget.canRate,
                isPublic: widget.isPublic,
              ),
            ),
        ],
      ),
    );
  }
}
