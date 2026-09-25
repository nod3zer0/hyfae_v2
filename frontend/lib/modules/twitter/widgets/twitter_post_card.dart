import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../shared/models/context_note.dart';
import '../../../shared/models/post.dart';
import '../../../shared/models/profile.dart';
import '../../../shared/providers/media_provider.dart';
import '../../../shared/providers/post_labels_provider.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../shared/utils/datetime_utils.dart';
import '../../../shared/widgets/action_button.dart';
import '../../../shared/widgets/add_context_sheet.dart';
import 'moderation_sheet.dart';
import 'tag_repair_sheet.dart';
import '../../../shared/widgets/aggregated_context_box.dart';
import '../../../shared/widgets/avatar_widget.dart';
import '../../../shared/widgets/compass_grid.dart';
import '../../../shared/widgets/content_rating_mixin.dart';
import '../../../shared/widgets/context_list_widget.dart';
import '../../../shared/widgets/feed_video_player.dart';
import '../../../shared/widgets/tag_chip.dart';
import '../../../shared/widgets/wot_score_badge.dart';
import '../../profile/profile_screen.dart';
import '../../wiki/models/wiki_block.dart';
import '../media_viewer_screen.dart';
import '../post_debug_screen.dart';
import '../post_wiki_context_provider.dart';

class TwitterPostCard extends ConsumerStatefulWidget {
  const TwitterPostCard({
    super.key,
    required this.post,
    this.onOpen,
    this.onStartThread,
    this.aggregatedContext,
    this.onTapAuthor,
    this.onTapTag,
    this.onRated,
  });

  final Post post;
  final VoidCallback? onOpen;
  /// Overrides where "Thread" navigates to — defaults to pushing a full-screen
  /// thread view (see [ContentRatingMixin.navigateToThread]). Used when this card
  /// renders as a reply inside an already-open thread, so tapping "Thread" retargets
  /// the existing compose bar instead of pushing another screen.
  final VoidCallback? onStartThread;
  final void Function(Profile author)? onTapAuthor;
  final void Function(String tag)? onTapTag;
  /// Fired after the compass's own rating on this card succeeded (the
  /// card's copy of the post is final — the host owns refreshing whatever
  /// feed/provider the card came from, so the badge re-renders from the
  /// post's new aggregate instead of the stale one; lvp-finishing
  /// ticket 03's symptom A).
  final VoidCallback? onRated;
  final AggregatedContext? aggregatedContext;

  @override
  ConsumerState<TwitterPostCard> createState() => _TwitterPostCardState();
}

class _TwitterPostCardState extends ConsumerState<TwitterPostCard>
    with ContentRatingMixin<TwitterPostCard> {
  @override
  Post get ratingSubject => widget.post;

  @override
  VoidCallback? get onRatedSelf => widget.onRated;

  @override
  void navigateToThread() {
    if (widget.onStartThread != null) {
      widget.onStartThread!();
    } else {
      super.navigateToThread();
    }
  }

  @override
  Widget build(BuildContext context) {
    final String initials = (widget.post.author.nickname ?? 'AN').length >= 2
        ? (widget.post.author.nickname ?? 'AN').substring(0, 2).toUpperCase()
        : (widget.post.author.nickname ?? 'AN').toUpperCase();

    final AggregatedContext? effectiveContext = widget.post.aggregatedContext ?? widget.aggregatedContext;

    return InkWell(
      onTap: () {
        if (showCompass) {
          setState(() => showCompass = false);
        } else {
          widget.onOpen?.call();
        }
      },
      child: Container(
        margin: const EdgeInsets.symmetric(
            horizontal: HyfaeTokens.space2, vertical: HyfaeTokens.space1),
        padding: const EdgeInsets.all(HyfaeTokens.space3),
        decoration: BoxDecoration(
          color: HyfaeTokens.surfaceHigh,
          borderRadius: BorderRadius.circular(HyfaeTokens.radiusMd),
          border: Border.all(
            color: showCompass ? HyfaeTokens.accent : HyfaeTokens.outline,
            width: showCompass ? 1.0 : 0.5,
          ),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            // Header
            Row(
              children: <Widget>[
                InkWell(
                  onTap: () {
                    if (widget.onTapAuthor != null) {
                      widget.onTapAuthor!(widget.post.author);
                    }
                  },
                  child: AvatarWidget(
                    url: widget.post.author.avatarUrl,
                    radius: 14,
                    initials: initials,
                  ),
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: InkWell(
                    onTap: () {
                      if (widget.onTapAuthor != null) {
                        widget.onTapAuthor!(widget.post.author);
                      } else {
                        _showAuthorTrustSheet();
                      }
                    },
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: <Widget>[
                        Text(
                          widget.post.author.nickname ?? 'anon',
                          style: HyfaeText.heading.copyWith(height: 1.2),
                        ),
                        Text(
                          DateTimeUtils.timeAgo(widget.post.timestamp),
                          style: HyfaeText.caption,
                        ),
                      ],
                    ),
                  ),
                ),
                if (widget.post.wotScore != null && !showCompass)
                  WotScoreBadge(score: widget.post.wotScore!),
                IconButton(
                  padding: EdgeInsets.zero,
                  constraints: const BoxConstraints(),
                  iconSize: 16,
                  color: HyfaeColors.textMuted,
                  icon: const Icon(Icons.more_vert),
                  onPressed: _showPostOptionsSheet,
                ),
              ],
            ),
            const SizedBox(height: 7),

            // Post text
            Text(widget.post.content, style: HyfaeText.body),

            // Trusted labels on this post (moderation, passive render):
            // a compact badge row, warnings amber, positives green.
            if (!showCompass)
              Consumer(builder: (context, ref, _) {
                final AsyncValue<List<PostLabelView>> labels =
                    ref.watch(postLabelsProvider(widget.post.id));
                return labels.maybeWhen(
                  data: (rows) => rows.isEmpty
                      ? const SizedBox.shrink()
                      : Padding(
                          padding:
                              const EdgeInsets.only(top: HyfaeTokens.space2),
                          child: Wrap(
                            spacing: HyfaeTokens.space1,
                            runSpacing: HyfaeTokens.space1,
                            children: <Widget>[
                              for (final PostLabelView label in rows)
                                _TrustedLabelBadge(label: label),
                            ],
                          ),
                        ),
                  orElse: () => const SizedBox.shrink(),
                );
              }),

            if (widget.post.media.isNotEmpty) ...<Widget>[
              const SizedBox(height: 8),
              if (widget.post.media.length == 1)
                ClipRRect(
                  borderRadius: BorderRadius.circular(8),
                  child: ConstrainedBox(
                    constraints: const BoxConstraints(maxHeight: 300),
                    child: _buildMediaTile(widget.post.media.first, 0),
                  ),
                )
              else
                SizedBox(
                  height: 160,
                  child: ListView.separated(
                    scrollDirection: Axis.horizontal,
                    itemCount: widget.post.media.length,
                    separatorBuilder: (_, __) =>
                        const SizedBox(width: HyfaeTokens.space2),
                    itemBuilder: (_, i) => ClipRRect(
                      borderRadius:
                          BorderRadius.circular(HyfaeTokens.radiusSm),
                      child: _buildMediaTile(
                        widget.post.media[i],
                        i,
                        width: 160,
                        height: 160,
                      ),
                    ),
                  ),
                ),
              if (widget.post.media.any((m) => m.sha256 != null && m.sha256!.isNotEmpty))
                const Padding(
                  padding: EdgeInsets.only(top: 4),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Icon(Icons.hub, size: 10, color: HyfaeColors.textMuted),
                      SizedBox(width: 3),
                      Text(
                        'P2P addressable',
                        style: TextStyle(
                          color: HyfaeColors.textMuted,
                          fontSize: 9,
                        ),
                      ),
                    ],
                  ),
                ),
            ],

            if (widget.post.isBoostedByNetwork) ...<Widget>[
              const SizedBox(height: 6),
              const Text(
                '↑ ranked by your network',
                style: TextStyle(color: HyfaeColors.accent, fontSize: 10),
              ),
            ],

            if (widget.post.tags.isNotEmpty) ...<Widget>[
              const SizedBox(height: 6),
              Wrap(
                spacing: 4,
                runSpacing: 4,
                children: widget.post.tags
                    .map((tag) => TagChip(
                          tag: tag,
                          onTap: widget.onTapTag != null
                              ? () => widget.onTapTag!(tag)
                              : null,
                        ))
                    .toList(),
              ),
            ],

            // Inline rating compass
            if (showCompass) ...<Widget>[
              const SizedBox(height: 12),
              Center(
                child: CompassGrid(
                  x: compassX,
                  y: compassY,
                  size: 180,
                  onPositionChanged: updateCompassPosition,
                  onDragEnd: () {
                    final double x = compassX;
                    final double y = compassY;
                    setState(() => showCompass = false);
                    submitCompassRating(x, y);
                  },
                ),
              ),
            ],

            // Aggregated context (quote posts as fact-check boxes)
            if (!showCompass && effectiveContext != null)
              AggregatedContextBox(
                aggregatedContext: effectiveContext,
                onHelpful: () {},
              ),

            // Attached wiki article(s), if this post has been escalated to wiki
            if (!showCompass)
              Consumer(builder: (context, ref, _) {
                final AsyncValue<List<WikiBlock>> ctx =
                    ref.watch(postWikiContextProvider(widget.post.id));
                return ctx.maybeWhen(
                  data: (blocks) => ContextListWidget(blocks: blocks),
                  orElse: () => const SizedBox.shrink(),
                );
              }),

            // Actions row
            const SizedBox(height: 4),
            Container(
              padding: const EdgeInsets.only(top: 4),
              decoration: const BoxDecoration(
                border: Border(
                  top: BorderSide(color: HyfaeTokens.outline, width: 0.5),
                ),
              ),
              child: SingleChildScrollView(
                scrollDirection: Axis.horizontal,
                child: Row(
                  children: <Widget>[
                    // Rate button (opens the compass)
                    ActionButton(
                      icon: Icons.tune,
                      label: 'Rate',
                      onPressed: toggleRatingPanel,
                    ),
                    const SizedBox(width: 12),
                    // Thread (was "Reply") — always visible, opens/retargets the thread
                    ActionButton(
                      icon: Icons.chat_bubble_outline,
                      label: 'Thread (${widget.post.replyCount})',
                      onPressed: navigateToThread,
                    ),
                    const SizedBox(width: 12),
                    // Improve — always visible, jumps straight into the wiki editor
                    ActionButton(
                      icon: Icons.auto_fix_high_outlined,
                      label: 'Improve',
                      onPressed: openWikiEscalation,
                    ),
                    const SizedBox(width: 12),
                    // Quote/Repost
                    ActionButton(
                      icon: Icons.repeat,
                      label: '${widget.post.repostCount}',
                      onPressed: showQuoteDialog,
                    ),
                    const SizedBox(width: 12),
                    // Add Context
                    ActionButton(
                      icon: Icons.add_comment_outlined,
                      label: 'Context',
                      onPressed: () => AddContextSheet.show(
                        context,
                        postId: widget.post.id,
                        targetNickname: widget.post.author.nickname ?? 'anon',
                        targetContent: widget.post.content,
                      ),
                    ),
                    const SizedBox(width: 12),
                    // Tag Repair
                    ActionButton(
                      icon: Icons.label_outline,
                      label: 'Tags',
                      onPressed: () => TagRepairSheet.show(
                        context,
                        postId: widget.post.id,
                        currentTags: widget.post.tags,
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  void _openMediaViewer(int index) {
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => MediaViewerScreen(media: widget.post.media, initialIndex: index),
      ),
    );
  }

  // Wraps the raw media widget with the "make it bigger" affordance.
  // Images: tapping anywhere opens the fullscreen viewer, since they have no
  // other interaction. Videos: the tile's own tap already means play/pause,
  // so an explicit corner icon opens the viewer instead of overloading that
  // gesture. Applies equally to url-served and plane-resolved (cid-only)
  // attachments — the viewer resolves those itself.
  Widget _buildMediaTile(MediaAttachment media, int index, {double? width, double? height}) {
    final content = _buildMediaImage(media, width: width, height: height);

    if (media.isVideo) {
      return Stack(
        children: [
          content,
          Positioned(
            top: 4,
            right: 4,
            child: GestureDetector(
              onTap: () => _openMediaViewer(index),
              child: Container(
                padding: const EdgeInsets.all(4),
                decoration: BoxDecoration(
                  color: Colors.black.withValues(alpha: 0.45),
                  shape: BoxShape.circle,
                ),
                child: const Icon(Icons.fullscreen, color: Colors.white, size: 16),
              ),
            ),
          ),
        ],
      );
    }

    return GestureDetector(
      onTap: () => _openMediaViewer(index),
      child: content,
    );
  }

  Widget _buildMediaImage(MediaAttachment media, {double? width, double? height}) {
    // An attachment can have neither a usable url nor a fallbackUrl —
    // still valid (see MediaAttachment.cid), and the media plane may be
    // able to resolve it (local store, P2P, then HTTP, all
    // sha256-verified). Fall back to a placeholder only when the plane
    // can't supply it either.
    final primaryUrl = media.url ?? media.fallbackUrl;
    if (primaryUrl == null) {
      return _PlaneResolvedMedia(media: media, width: width, height: height);
    }
    if (media.isVideo) {
      return FeedVideoPlayer(
        url: primaryUrl,
        width: width,
        height: height ?? 300,
      );
    }
    return Image.network(
      primaryUrl,
      fit: BoxFit.cover,
      width: width ?? double.infinity,
      height: height,
      errorBuilder: (_, __, ___) {
        final fallback = media.fallbackUrl;
        if (fallback != null && fallback != primaryUrl) {
          return Image.network(
            fallback,
            fit: BoxFit.cover,
            width: width ?? double.infinity,
            height: height,
            errorBuilder: (_, __, ___) => const SizedBox.shrink(),
          );
        }
        return const SizedBox.shrink();
      },
    );
  }

  void _showPostOptionsSheet() {
    showModalBottomSheet<void>(
      context: context,
      backgroundColor: HyfaeColors.card,
      builder: (sheetContext) => SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: <Widget>[
            ListTile(
              leading: const Icon(Icons.flag_outlined, color: HyfaeColors.textMuted),
              title: const Text('Report', style: TextStyle(color: HyfaeColors.text, fontSize: 13)),
              onTap: () {
                Navigator.of(sheetContext).pop();
                ModerationSheet.show(
                  context,
                  postId: widget.post.id,
                  authorNickname: widget.post.author.nickname ?? 'anon',
                );
              },
            ),
            ListTile(
              leading: const Icon(Icons.data_object, color: HyfaeColors.textMuted),
              title: const Text('View raw event', style: TextStyle(color: HyfaeColors.text, fontSize: 13)),
              onTap: () {
                Navigator.of(sheetContext).pop();
                Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    builder: (_) => PostDebugScreen(postId: widget.post.id),
                  ),
                );
              },
            ),
          ],
        ),
      ),
    );
  }

  void _showAuthorTrustSheet() {
    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      builder: (context) => _AuthorTrustSheet(author: widget.post.author),
    );
  }
}

/// One trusted label rendered as a compact badge on a post card: the
/// namespace severity picks the color (warning amber, neutral outline,
/// positive green), the open-vocabulary value is the text. Passively
/// informational — the label never hides or collapses the post itself;
/// what a viewer does with flags is their WoT's business, not this
/// badge's (ADR 0022: the module never hides anything on its own).
class _TrustedLabelBadge extends StatelessWidget {
  const _TrustedLabelBadge({required this.label});

  final PostLabelView label;

  @override
  Widget build(BuildContext context) {
    final Color fg;
    final Color bg;
    if (label.isWarning) {
      fg = HyfaeTokens.amber;
      bg = HyfaeTokens.amberDim;
    } else if (label.isPositive) {
      fg = HyfaeTokens.accent;
      bg = HyfaeTokens.accentGlow;
    } else {
      fg = HyfaeTokens.textSecondary;
      bg = HyfaeTokens.surface;
    }
    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: HyfaeTokens.space2,
        vertical: 2,
      ),
      decoration: BoxDecoration(
        color: bg,
        borderRadius: BorderRadius.circular(HyfaeTokens.radiusFull),
        border: Border.all(color: fg.withValues(alpha: 0.3), width: 0.5),
      ),
      child: Text(
        label.value,
        style: HyfaeText.label.copyWith(color: fg, fontSize: 10),
      ),
    );
  }
}

/// An attachment with no url/fallbackUrl: ask the media plane to resolve it
/// by cid/sha256 (its fixed-priority source walk — local store, P2P sources,
/// HTTP hints — with every fetched byte sha256-verified). While resolving or
/// unresolved it shows an honest placeholder, not a spinner pretending the
/// bytes are on their way.
class _PlaneResolvedMedia extends ConsumerStatefulWidget {
  const _PlaneResolvedMedia({
    required this.media,
    this.width,
    this.height,
  });

  final MediaAttachment media;
  final double? width;
  final double? height;

  @override
  ConsumerState<_PlaneResolvedMedia> createState() => _PlaneResolvedMediaState();
}

class _PlaneResolvedMediaState extends ConsumerState<_PlaneResolvedMedia> {
  String? _resolvedPath;
  bool _resolved = false;

  @override
  void initState() {
    super.initState();
    _resolve();
  }

  @override
  void didUpdateWidget(covariant _PlaneResolvedMedia oldWidget) {
    super.didUpdateWidget(oldWidget);
    // The feed's list builds without keys, so a recycled State can be
    // handed a different post's attachment — re-resolve rather than
    // showing the previous image.
    final String oldKey =
        oldWidget.media.cid ?? oldWidget.media.sha256 ?? '';
    final String newKey =
        widget.media.cid ?? widget.media.sha256 ?? '';
    if (oldKey != newKey) {
      _resolve();
    }
  }

  Future<void> _resolve() async {
    setState(() {
      _resolved = false;
      _resolvedPath = null;
    });
    final String? path =
        await ref.read(mediaPlaneProvider).resolve(widget.media);
    if (mounted) {
      setState(() {
        _resolvedPath = path;
        _resolved = true;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    if (_resolvedPath != null) {
      if (widget.media.isVideo) {
        // The video player takes a url; a local resolved file plays from
        // its file:// url.
        return FeedVideoPlayer(
          url: 'file://$_resolvedPath',
          width: widget.width,
          height: widget.height ?? 300,
        );
      }
      return Image.file(
        File(_resolvedPath!),
        fit: BoxFit.cover,
        width: widget.width ?? double.infinity,
        height: widget.height,
        errorBuilder: (_, __, ___) => _placeholder(),
      );
    }
    return _placeholder(resolving: !_resolved);
  }

  Widget _placeholder({bool resolving = false}) {
    return Container(
      width: widget.width ?? double.infinity,
      height: widget.height ?? 160,
      color: HyfaeColors.card,
      alignment: Alignment.center,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          Icon(
            resolving ? Icons.downloading : Icons.cloud_off_outlined,
            color: HyfaeColors.textMuted,
          ),
          const SizedBox(height: 4),
          Text(
            resolving ? 'resolving…' : 'unavailable',
            style: const TextStyle(
              color: HyfaeColors.textMuted,
              fontSize: 9,
            ),
          ),
        ],
      ),
    );
  }
}

class _AuthorTrustSheet extends StatelessWidget {
  const _AuthorTrustSheet({required this.author});

  final Profile author;

  @override
  Widget build(BuildContext context) {
    return SafeArea(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                CircleAvatar(
                  radius: 24,
                  backgroundColor: HyfaeColors.accentGlow,
                  child: Text(
                    (author.nickname ?? 'A').substring(0, 1).toUpperCase(),
                    style: const TextStyle(color: HyfaeColors.accent),
                  ),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        author.nickname ?? 'Anonymous',
                        style: const TextStyle(
                          fontSize: 16,
                          fontWeight: FontWeight.bold,
                          color: HyfaeColors.text,
                        ),
                      ),
                      Text(
                        author.pubkey.length > 20
                            ? '${author.pubkey.substring(0, 10)}...${author.pubkey.substring(author.pubkey.length - 8)}'
                            : author.pubkey,
                        style: const TextStyle(
                          fontSize: 10,
                          color: HyfaeColors.textMuted,
                          fontFamily: 'monospace',
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
            const SizedBox(height: 16),
            const Text(
              'Overall Trust Score',
              style: TextStyle(
                fontSize: 12,
                fontWeight: FontWeight.w600,
                color: HyfaeColors.textDim,
              ),
            ),
            const SizedBox(height: 8),
            Container(
              padding: const EdgeInsets.all(12),
              decoration: BoxDecoration(
                color: HyfaeColors.spore,
                borderRadius: BorderRadius.circular(8),
                border: Border.all(color: HyfaeColors.border, width: 0.5),
              ),
              child: Row(
                children: [
                  const Icon(Icons.star, color: HyfaeColors.accent, size: 24),
                  const SizedBox(width: 8),
                  Text(
                    author.wotScore != null
                        ? '${author.wotScore!.toStringAsFixed(1)} / 5.0'
                        : 'No trust data yet',
                    style: const TextStyle(
                      fontSize: 18,
                      fontWeight: FontWeight.bold,
                      color: HyfaeColors.text,
                    ),
                  ),
                ],
              ),
            ),
            const SizedBox(height: 16),
            FilledButton.icon(
              onPressed: () {
                Navigator.pop(context);
                Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    builder: (_) => ProfileScreen(authorPubkey: author.pubkey),
                  ),
                );
              },
              icon: const Icon(Icons.person_outline, size: 18),
              label: const Text('View Profile'),
            ),
          ],
        ),
      ),
    );
  }
}
