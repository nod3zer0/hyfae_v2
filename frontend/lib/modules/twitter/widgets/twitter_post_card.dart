import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../shared/models/context_note.dart';
import '../../../shared/models/post.dart';
import '../../../shared/models/profile.dart';
import '../../../shared/theme/app_theme.dart';
import '../../../shared/utils/datetime_utils.dart';
import '../../../shared/widgets/action_button.dart';
import '../../../shared/widgets/add_context_sheet.dart';
import 'tag_repair_sheet.dart';
import '../../../shared/widgets/aggregated_context_box.dart';
import '../../../shared/widgets/avatar_widget.dart';
import '../../../shared/widgets/compass_grid.dart';
import '../../../shared/widgets/feed_video_player.dart';
import '../../../shared/widgets/tag_chip.dart';
import '../../../shared/widgets/wot_score_badge.dart';
import '../../profile/profile_screen.dart';
import '../../trust/trust_service.dart';
import '../media_viewer_screen.dart';
import '../post_debug_screen.dart';
import '../../../src/core/contracts/backend_contracts.dart';
import '../../../src/core/contracts/backend_endpoints.dart';
import '../../../shared/engine_provider.dart';

class TwitterPostCard extends ConsumerStatefulWidget {
  const TwitterPostCard({
    super.key,
    required this.post,
    this.onOpen,
    this.aggregatedContext,
    this.onTapAuthor,
    this.onTapTag,
  });

  final Post post;
  final VoidCallback? onOpen;
  final void Function(Profile author)? onTapAuthor;
  final void Function(String tag)? onTapTag;
  final AggregatedContext? aggregatedContext;

  @override
  ConsumerState<TwitterPostCard> createState() => _TwitterPostCardState();
}

class _TwitterPostCardState extends ConsumerState<TwitterPostCard> {
  bool _showSlider = false;
  double _sliderValue = 0.5;

  Future<void> _sendTrustEvaluation(double weight) async {
    final List<String> tags = widget.post.tags.isNotEmpty
        ? widget.post.tags
        : ['general'];

    try {
      await TrustService.evaluateTrust(
        engine: ref.read(engineProvider),
        subjectPub: widget.post.author.pubkey,
        tags: tags,
        weight: weight,
      );

      if (mounted) {
        final String tagsList = tags.map((t) => '#$t').join(' ');
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text('Evaluated $tagsList'),
            duration: const Duration(seconds: 1),
          ),
        );
      }
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text('Failed: $e'),
            backgroundColor: HyfaeColors.red,
          ),
        );
      }
    }
  }

  Future<void> _sendRepostWithContent(String? content, {double? intentX, double? intentY}) async {
    try {
      await ref.read(engineProvider).send(
        EngineRequest(
          requestId: DateTime.now().millisecondsSinceEpoch,
          module: 'twitter',
          operation: BackendEndpoints.twitterPostRepost,
          type: EngineOperationType.command,
          payload: <String, Object?>{
            'postId': widget.post.id,
            if (content != null && content.isNotEmpty) 'content': content,
            if (intentX != null && intentY != null) 'intentX': intentX,
            if (intentX != null && intentY != null) 'intentY': intentY,
          },
        ),
      );
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text('Failed to repost: $e'),
            backgroundColor: HyfaeColors.red,
          ),
        );
      }
    }
  }

  void _showQuoteDialog() {
    final textController = TextEditingController();
    bool showIntent = false;
    double intentX = 0.0;
    double intentY = 0.0;

    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setSheetState) => Padding(
          padding: EdgeInsets.only(
            left: 16, right: 16, top: 16,
            bottom: MediaQuery.of(ctx).viewInsets.bottom + 16,
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              const Text(
                'Quote Post',
                style: TextStyle(
                  fontSize: 14,
                  fontWeight: FontWeight.w600,
                  color: HyfaeColors.text,
                ),
              ),
              const SizedBox(height: 8),
              Container(
                padding: const EdgeInsets.all(8),
                decoration: BoxDecoration(
                  color: HyfaeColors.spore,
                  borderRadius: BorderRadius.circular(6),
                  border: Border.all(color: HyfaeColors.border, width: 0.5),
                ),
                child: Text(
                  widget.post.content.length > 100
                      ? '${widget.post.content.substring(0, 100)}...'
                      : widget.post.content,
                  style: const TextStyle(
                    fontSize: 11,
                    color: HyfaeColors.textDim,
                  ),
                ),
              ),
              const SizedBox(height: 8),
              TextField(
                controller: textController,
                maxLines: 3,
                autofocus: true,
                style: const TextStyle(color: HyfaeColors.text, fontSize: 13),
                decoration: const InputDecoration(
                  hintText: 'Add your commentary (optional)',
                  hintStyle: TextStyle(color: HyfaeColors.textMuted),
                  border: OutlineInputBorder(),
                ),
              ),
              const SizedBox(height: 8),
              // Intent toggle
              GestureDetector(
                onTap: () => setSheetState(() => showIntent = !showIntent),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Icon(
                      showIntent ? Icons.compass_calibration : Icons.compass_calibration_outlined,
                      size: 16,
                      color: showIntent ? HyfaeColors.accent : HyfaeColors.textMuted,
                    ),
                    const SizedBox(width: 6),
                    Text(
                      showIntent ? 'Intent set' : 'Add intent',
                      style: TextStyle(
                        fontSize: 11,
                        color: showIntent ? HyfaeColors.accent : HyfaeColors.textMuted,
                      ),
                    ),
                  ],
                ),
              ),
              if (showIntent) ...[
                const SizedBox(height: 8),
                CompassGrid(
                  x: intentX,
                  y: intentY,
                  size: 160,
                  onPositionChanged: (x, y) => setSheetState(() {
                    intentX = x;
                    intentY = y;
                  }),
                ),
              ],
              const SizedBox(height: 12),
              Row(
                children: [
                  Expanded(
                    child: OutlinedButton(
                      onPressed: () {
                        Navigator.pop(ctx);
                        _sendRepostWithContent(null);
                      },
                      child: const Text('Boost'),
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: FilledButton(
                      onPressed: () {
                        Navigator.pop(ctx);
                        final text = textController.text.trim();
                        _sendRepostWithContent(
                          text.isEmpty ? null : text,
                          intentX: showIntent ? intentX : null,
                          intentY: showIntent ? intentY : null,
                        );
                      },
                      child: const Text('Quote'),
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

  @override
  Widget build(BuildContext context) {
    final String initials = (widget.post.author.nickname ?? 'AN').length >= 2
        ? (widget.post.author.nickname ?? 'AN').substring(0, 2).toUpperCase()
        : (widget.post.author.nickname ?? 'AN').toUpperCase();

    final AggregatedContext? effectiveContext = widget.post.aggregatedContext ?? widget.aggregatedContext;

    return InkWell(
      onTap: () {
        if (_showSlider) {
          setState(() => _showSlider = false);
        } else {
          widget.onOpen?.call();
        }
      },
      child: Container(
        margin: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
        padding: const EdgeInsets.all(10),
        decoration: BoxDecoration(
          color: HyfaeColors.card,
          borderRadius: BorderRadius.circular(10),
          border: Border.all(
            color: _showSlider ? HyfaeColors.accent : HyfaeColors.border,
            width: _showSlider ? 1.0 : 0.5,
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
                          style: const TextStyle(
                            color: HyfaeColors.text,
                            fontSize: 12,
                            fontWeight: FontWeight.w500,
                            height: 1.2,
                          ),
                        ),
                        Text(
                          DateTimeUtils.timeAgo(widget.post.timestamp),
                          style: const TextStyle(
                            color: HyfaeColors.textMuted,
                            fontSize: 10,
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
                if (widget.post.wotScore != null && !_showSlider)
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
            Text(
              widget.post.content,
              style: const TextStyle(
                color: HyfaeColors.text,
                fontSize: 12,
                height: 1.5,
              ),
            ),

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
                    separatorBuilder: (_, __) => const SizedBox(width: 6),
                    itemBuilder: (_, i) => ClipRRect(
                      borderRadius: BorderRadius.circular(8),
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

            // Inline evaluation slider
            if (_showSlider) ...<Widget>[
              const SizedBox(height: 12),
              Row(
                children: [
                  const Text('👎', style: TextStyle(fontSize: 14)),
                  Expanded(
                    child: Slider(
                      value: _sliderValue,
                      onChanged: (v) => setState(() => _sliderValue = v),
                      activeColor: Color.lerp(HyfaeColors.red, HyfaeColors.accent, _sliderValue),
                    ),
                  ),
                  const Text('⭐', style: TextStyle(fontSize: 14)),
                  const SizedBox(width: 8),
                  SizedBox(
                    height: 28,
                    child: FilledButton(
                      style: FilledButton.styleFrom(
                        padding: const EdgeInsets.symmetric(horizontal: 12),
                        textStyle: const TextStyle(fontSize: 11),
                      ),
                      onPressed: () {
                        setState(() => _showSlider = false);
                        _sendTrustEvaluation(_sliderValue);
                      },
                      child: const Text('Send'),
                    ),
                  ),
                ],
              ),
            ],

            // Aggregated context (quote posts as fact-check boxes)
            if (!_showSlider && effectiveContext != null)
              AggregatedContextBox(
                aggregatedContext: effectiveContext,
                onHelpful: () {},
              ),

            // Actions row
            const SizedBox(height: 4),
            Container(
              padding: const EdgeInsets.only(top: 4),
              decoration: const BoxDecoration(
                border: Border(
                  top: BorderSide(color: HyfaeColors.border, width: 0.5),
                ),
              ),
              child: Row(
                children: <Widget>[
                  // Evaluate button (opens slider)
                  ActionButton(
                    icon: Icons.tune,
                    label: 'Evaluate',
                    onPressed: () {
                      setState(() {
                        _showSlider = !_showSlider;
                        _sliderValue = widget.post.wotScore != null
                            ? (widget.post.wotScore! / 5.0).clamp(0.0, 1.0)
                            : 0.5;
                      });
                    },
                  ),
                  const SizedBox(width: 12),
                  // Reply
                  ActionButton(
                    icon: Icons.chat_bubble_outline,
                    label: '${widget.post.replyCount}',
                    onPressed: () => widget.onOpen?.call(),
                  ),
                  const SizedBox(width: 12),
                  // Quote/Repost
                  ActionButton(
                    icon: Icons.repeat,
                    label: '${widget.post.repostCount}',
                    onPressed: _showQuoteDialog,
                  ),
                  const SizedBox(width: 12),
                  // Add Context
                  ActionButton(
                    icon: Icons.add_comment_outlined,
                    label: 'Context',
                    onPressed: () => AddContextSheet.show(
                      context,
                      targetId: widget.post.id,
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
  // gesture.
  Widget _buildMediaTile(MediaAttachment media, int index, {double? width, double? height}) {
    final hasUrl = (media.url ?? media.fallbackUrl) != null;
    final content = _buildMediaImage(media, width: width, height: height);

    if (!hasUrl) return content;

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
    // With Blossom disabled and no P2P source resolved yet, a media
    // attachment can have neither a usable url nor a fallbackUrl — still
    // valid (see MediaAttachment.cid), just nothing to display yet.
    final primaryUrl = media.url ?? media.fallbackUrl;
    if (primaryUrl == null) {
      return Container(
        width: width ?? double.infinity,
        height: height ?? 160,
        color: HyfaeColors.card,
        alignment: Alignment.center,
        child: const Icon(Icons.cloud_off_outlined, color: HyfaeColors.textMuted),
      );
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
    showModalBottomSheet(
      context: context,
      backgroundColor: HyfaeColors.card,
      builder: (sheetContext) => SafeArea(
        child: ListTile(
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
